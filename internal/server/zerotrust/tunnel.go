package zerotrust

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// TunnelFrame is a multiplexed frame carried over the zero-trust WSS reverse tunnel.
type TunnelFrame struct {
	Type    string `json:"type"` // open | data | close
	ConnID  string `json:"conn_id"`
	DataB64 string `json:"data_b64,omitempty"`
}

// TunnelHub manages rootless user-space WSS reverse tunnels terminating on 127.0.0.1:<localPort>.
type TunnelHub struct {
	mu      sync.RWMutex
	active  map[string]*activeTunnel
	connSeq atomic.Int64
}

type activeTunnel struct {
	id       string
	conn     *websocket.Conn
	writeMu  sync.Mutex
	listener net.Listener
	conns    map[string]net.Conn
	connsMu  sync.Mutex
	cancel   context.CancelFunc
}

func NewTunnelHub() *TunnelHub {
	return &TunnelHub{active: make(map[string]*activeTunnel)}
}

func (h *TunnelHub) send(t *activeTunnel, f TunnelFrame) error {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	_ = t.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return t.conn.WriteJSON(f)
}

// IsOnline reports whether tunnelID has an active WSS connection.
func (h *TunnelHub) IsOnline(tunnelID string) bool {
	h.mu.RLock()
	_, ok := h.active[tunnelID]
	h.mu.RUnlock()
	return ok
}

// ServeTunnel binds 127.0.0.1:localPort and bridges TCP traffic over wsConn until closed.
func (h *TunnelHub) ServeTunnel(tunnelID string, localPort int, wsConn *websocket.Conn) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", localPort))
	if err != nil {
		return fmt.Errorf("bind 127.0.0.1:%d: %w", localPort, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	at := &activeTunnel{
		id:       tunnelID,
		conn:     wsConn,
		listener: ln,
		conns:    make(map[string]net.Conn),
		cancel:   cancel,
	}

	h.mu.Lock()
	if prev, ok := h.active[tunnelID]; ok {
		prev.cancel()
		_ = prev.listener.Close()
		_ = prev.conn.Close()
	}
	h.active[tunnelID] = at
	h.mu.Unlock()

	defer func() {
		cancel()
		_ = ln.Close()
		_ = wsConn.Close()
		at.connsMu.Lock()
		for id, c := range at.conns {
			_ = c.Close()
			delete(at.conns, id)
		}
		at.connsMu.Unlock()
		h.mu.Lock()
		if h.active[tunnelID] == at {
			delete(h.active, tunnelID)
		}
		h.mu.Unlock()
	}()

	// Accept local TCP connections and forward them across the WSS tunnel.
	go func() {
		for {
			tc, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			cid := fmt.Sprintf("c%d", h.connSeq.Add(1))
			at.connsMu.Lock()
			at.conns[cid] = tc
			at.connsMu.Unlock()
			if err := h.send(at, TunnelFrame{Type: "open", ConnID: cid}); err != nil {
				_ = tc.Close()
				continue
			}
			go func(id string, c net.Conn) {
				buf := make([]byte, 16*1024)
				defer func() {
					_ = c.Close()
					at.connsMu.Lock()
					delete(at.conns, id)
					at.connsMu.Unlock()
					_ = h.send(at, TunnelFrame{Type: "close", ConnID: id})
				}()
				for ctx.Err() == nil {
					n, rerr := c.Read(buf)
					if n > 0 {
						if h.send(at, TunnelFrame{
							Type:    "data",
							ConnID:  id,
							DataB64: base64.StdEncoding.EncodeToString(buf[:n]),
						}) != nil {
							return
						}
					}
					if rerr != nil {
						return
					}
				}
			}(cid, tc)
		}
	}()

	// Read frames from remote rootless client.
	for {
		_, raw, rerr := wsConn.ReadMessage()
		if rerr != nil {
			return rerr
		}
		var f TunnelFrame
		if json.Unmarshal(raw, &f) != nil {
			continue
		}
		switch f.Type {
		case "data":
			at.connsMu.Lock()
			tc := at.conns[f.ConnID]
			at.connsMu.Unlock()
			if tc != nil && f.DataB64 != "" {
				if payload, derr := base64.StdEncoding.DecodeString(f.DataB64); derr == nil {
					_, _ = tc.Write(payload)
				}
			}
		case "close":
			at.connsMu.Lock()
			if tc := at.conns[f.ConnID]; tc != nil {
				_ = tc.Close()
				delete(at.conns, f.ConnID)
			}
			at.connsMu.Unlock()
		}
	}
}

// Close stops all active tunnels.
func (h *TunnelHub) Close() {
	h.mu.Lock()
	for id, t := range h.active {
		t.cancel()
		_ = t.listener.Close()
		_ = t.conn.Close()
		delete(h.active, id)
	}
	h.mu.Unlock()
}

// DialClient runs on the origin (no root needed), dialing wss://hub/ws/v1/zerotrust/tunnel?token=...
func DialClient(ctx context.Context, wsURL, targetAddr string) error {
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()
	var wmu sync.Mutex
	send := func(f TunnelFrame) error {
		wmu.Lock()
		defer wmu.Unlock()
		return conn.WriteJSON(f)
	}
	var cmu sync.Mutex
	conns := make(map[string]net.Conn)
	defer func() {
		cmu.Lock()
		for _, c := range conns {
			_ = c.Close()
		}
		cmu.Unlock()
	}()
	for ctx.Err() == nil {
		_, raw, rerr := conn.ReadMessage()
		if rerr != nil {
			return rerr
		}
		var f TunnelFrame
		if json.Unmarshal(raw, &f) != nil {
			continue
		}
		switch f.Type {
		case "open":
			go func(cid string) {
				tc, derr := net.DialTimeout("tcp", targetAddr, 8*time.Second)
				if derr != nil {
					_ = send(TunnelFrame{Type: "close", ConnID: cid})
					return
				}
				cmu.Lock()
				conns[cid] = tc
				cmu.Unlock()
				defer func() {
					_ = tc.Close()
					cmu.Lock()
					delete(conns, cid)
					cmu.Unlock()
					_ = send(TunnelFrame{Type: "close", ConnID: cid})
				}()
				buf := make([]byte, 16*1024)
				for ctx.Err() == nil {
					n, err := tc.Read(buf)
					if n > 0 {
						if send(TunnelFrame{Type: "data", ConnID: cid, DataB64: base64.StdEncoding.EncodeToString(buf[:n])}) != nil {
							return
						}
					}
					if err == io.EOF || err != nil {
						return
					}
				}
			}(f.ConnID)
		case "data":
			cmu.Lock()
			tc := conns[f.ConnID]
			cmu.Unlock()
			if tc != nil && f.DataB64 != "" {
				if payload, derr := base64.StdEncoding.DecodeString(f.DataB64); derr == nil {
					_, _ = tc.Write(payload)
				}
			}
		case "close":
			cmu.Lock()
			if tc := conns[f.ConnID]; tc != nil {
				_ = tc.Close()
				delete(conns, f.ConnID)
			}
			cmu.Unlock()
		}
	}
	return ctx.Err()
}
