package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"runtime"
	"strings"
	"time"
	"github.com/gorilla/websocket"
	"panel/internal/auth"
	"panel/internal/server/nodehub"
	"panel/internal/version"
)

// ==================== METRICS ====================

func (s *Server) handleMetricsOverview(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, s.mc.Overview(), "ok")
}

func (s *Server) handleMetricsHistory(w http.ResponseWriter, r *http.Request) {
	list, err := s.mc.History(r.URL.Query().Get("range"))
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleMetricsWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgradeWS(w, r)
	if err != nil {
		return
	}
	defer conn.Close()
	nodeID := strings.TrimSpace(r.URL.Query().Get("node_id"))
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		for {
			if _, _, rerr := conn.ReadMessage(); rerr != nil {
				return
			}
		}
	}()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()

	sendOnce := func() bool {
		if nodeID != "" && nodeID != "local" {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			resp, ferr := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodGet, "/api/v1/metrics/overview", nil, nil, 5*time.Second)
			cancel()
			if ferr != nil || resp.Status >= 400 {
				return true
			}
			var env struct {
				Data struct {
					Latest json.RawMessage `json:"latest"`
				} `json:"data"`
			}
			if json.Unmarshal(resp.Body, &env) == nil && len(env.Data.Latest) > 0 {
				_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				return conn.WriteMessage(websocket.TextMessage, env.Data.Latest) == nil
			}
			return true
		}
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return conn.WriteJSON(s.mc.Latest()) == nil
	}

	if !sendOnce() {
		return
	}
	for {
		select {
		case <-closed:
			return
		case <-r.Context().Done():
			return
		case <-t.C:
			if !sendOnce() {
				return
			}
		}
	}
}

func promEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s)
}

func (s *Server) handlePrometheusMetrics(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	fmt.Fprintf(&b, "# HELP panel_build_info Panel server build metadata.\n# TYPE panel_build_info gauge\npanel_build_info{version=%q,os=%q,arch=%q} 1\n", version.Version, runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "# HELP panel_bg_panics_total Total recovered background goroutine panics.\n# TYPE panel_bg_panics_total counter\npanel_bg_panics_total %d\n", s.BgPanics())

	localOv := s.mc.Overview()
	nodes, _ := s.hub.ListNodes()
	statsMap := make(map[string]nodehub.NodeMetricSnapshot)
	for _, st := range s.hub.NodeStats() {
		statsMap[st.NodeID] = st
	}

	b.WriteString("# HELP panel_node_up Whether a node is online (1=online, 0=offline).\n# TYPE panel_node_up gauge\n")
	b.WriteString("# HELP panel_node_cpu_usage_percent Node CPU usage percent.\n# TYPE panel_node_cpu_usage_percent gauge\n")
	b.WriteString("# HELP panel_node_memory_usage_percent Node memory usage percent.\n# TYPE panel_node_memory_usage_percent gauge\n")
	b.WriteString("# HELP panel_node_disk_usage_percent Node root disk usage percent.\n# TYPE panel_node_disk_usage_percent gauge\n")
	b.WriteString("# HELP panel_node_load1 Node 1-minute load average.\n# TYPE panel_node_load1 gauge\n")
	b.WriteString("# HELP panel_node_network_rx_bytes_per_sec Node network receive bytes/sec.\n# TYPE panel_node_network_rx_bytes_per_sec gauge\n")
	b.WriteString("# HELP panel_node_network_tx_bytes_per_sec Node network transmit bytes/sec.\n# TYPE panel_node_network_tx_bytes_per_sec gauge\n")
	b.WriteString("# HELP panel_node_latency_ms Node heartbeat round-trip latency in ms.\n# TYPE panel_node_latency_ms gauge\n")

	for _, n := range nodes {
		labels := fmt.Sprintf(`node_id="%s",node_name="%s"`, promEscape(n.ID), promEscape(n.Name))
		up := 0
		if n.IsLocal || n.Status == "online" {
			up = 1
		}
		fmt.Fprintf(&b, "panel_node_up{%s} %d\n", labels, up)
		if n.IsLocal {
			fmt.Fprintf(&b, "panel_node_cpu_usage_percent{%s} %.2f\n", labels, localOv.Latest.CPUPct)
			fmt.Fprintf(&b, "panel_node_memory_usage_percent{%s} %.2f\n", labels, localOv.Latest.MemPct)
			fmt.Fprintf(&b, "panel_node_disk_usage_percent{%s} %.2f\n", labels, localOv.DiskPct)
			fmt.Fprintf(&b, "panel_node_load1{%s} %.2f\n", labels, localOv.Latest.Load1)
			fmt.Fprintf(&b, "panel_node_network_rx_bytes_per_sec{%s} %d\n", labels, localOv.Latest.NetRxBps)
			fmt.Fprintf(&b, "panel_node_network_tx_bytes_per_sec{%s} %d\n", labels, localOv.Latest.NetTxBps)
			fmt.Fprintf(&b, "panel_node_latency_ms{%s} 0\n", labels)
		} else if st, ok := statsMap[n.ID]; ok {
			fmt.Fprintf(&b, "panel_node_cpu_usage_percent{%s} %.2f\n", labels, st.CPUPct)
			fmt.Fprintf(&b, "panel_node_memory_usage_percent{%s} %.2f\n", labels, st.MemPct)
			fmt.Fprintf(&b, "panel_node_disk_usage_percent{%s} %.2f\n", labels, st.DiskPct)
			fmt.Fprintf(&b, "panel_node_load1{%s} %.2f\n", labels, st.Load1)
			fmt.Fprintf(&b, "panel_node_network_rx_bytes_per_sec{%s} %d\n", labels, st.NetRxBps)
			fmt.Fprintf(&b, "panel_node_network_tx_bytes_per_sec{%s} %d\n", labels, st.NetTxBps)
			fmt.Fprintf(&b, "panel_node_latency_ms{%s} %d\n", labels, n.LatencyMs)
		}
	}

	if mons, err := s.monSvc.ListMonitors(); err == nil && len(mons) > 0 {
		b.WriteString("# HELP panel_uptime_monitor_up Whether an uptime monitor is up (1=up, 0=down/unknown).\n# TYPE panel_uptime_monitor_up gauge\n")
		b.WriteString("# HELP panel_uptime_monitor_latency_ms Last probe latency in milliseconds.\n# TYPE panel_uptime_monitor_latency_ms gauge\n")
		b.WriteString("# HELP panel_uptime_monitor_cert_days_left Days until TLS certificate expiry.\n# TYPE panel_uptime_monitor_cert_days_left gauge\n")
		for _, m := range mons {
			labels := fmt.Sprintf(`monitor_id="%s",name="%s",type="%s",probe_node="%s"`, promEscape(m.ID), promEscape(m.Name), promEscape(m.MonitorType), promEscape(m.ProbeNodeID))
			up := 0
			if m.LastStatus == "up" {
				up = 1
			}
			fmt.Fprintf(&b, "panel_uptime_monitor_up{%s} %d\n", labels, up)
			fmt.Fprintf(&b, "panel_uptime_monitor_latency_ms{%s} %d\n", labels, m.LastLatencyMs)
			if m.CertDaysLeft != nil {
				fmt.Fprintf(&b, "panel_uptime_monitor_cert_days_left{%s} %d\n", labels, *m.CertDaysLeft)
			}
		}
	}

	nowUnix := time.Now().Unix()
	if rows, err := s.st.DB.Query(`SELECT id, primary_domain, not_after FROM certificates WHERE not_after > 0`); err == nil {
		type certItem struct {
			id, dom string
			na      int64
		}
		var certs []certItem
		for rows.Next() {
			var c certItem
			if rows.Scan(&c.id, &c.dom, &c.na) == nil {
				certs = append(certs, c)
			}
		}
		_ = rows.Close()
		if len(certs) > 0 {
			b.WriteString("# HELP panel_certificate_days_left Days remaining until managed certificate expiry.\n# TYPE panel_certificate_days_left gauge\n")
			for _, c := range certs {
				days := math.Floor(float64(c.na-nowUnix) / 86400.0)
				fmt.Fprintf(&b, "panel_certificate_days_left{cert_id=\"%s\",domain=\"%s\"} %.0f\n", promEscape(c.id), promEscape(c.dom), days)
			}
		}
	}

	sum := s.trf.Summary()
	b.WriteString("# HELP panel_traffic_monthly_counted_bytes Monthly counted network traffic bytes on local node.\n# TYPE panel_traffic_monthly_counted_bytes gauge\n")
	fmt.Fprintf(&b, "panel_traffic_monthly_counted_bytes{node_id=\"local\"} %d\n", sum.CountedBytes)
	b.WriteString("# HELP panel_traffic_monthly_limit_bytes Configured monthly traffic quota limit bytes on local node.\n# TYPE panel_traffic_monthly_limit_bytes gauge\n")
	fmt.Fprintf(&b, "panel_traffic_monthly_limit_bytes{node_id=\"local\"} %d\n", sum.LimitBytes)

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

