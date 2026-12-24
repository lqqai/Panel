package api

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestZstaticBundledCatalog(t *testing.T) {
	cat, err := parseZstaticRaw(bundledZstaticNodes, "bundled")
	if err != nil {
		t.Fatalf("parseZstaticRaw bundled failed: %v", err)
	}
	if len(cat.ProvinceNodes) != 31 {
		t.Fatalf("expected 31 provinces, got %d", len(cat.ProvinceNodes))
	}
	if len(cat.CityNodes) != 231 {
		t.Fatalf("expected 231 city nodes, got %d", len(cat.CityNodes))
	}
	for _, pn := range cat.ProvinceNodes {
		for car, ep := range pn.Carriers {
			if !isValidZstaticCarrier(car) {
				t.Fatalf("invalid province carrier %q in %s", car, pn.Province)
			}
			h, pStr, err := net.SplitHostPort(ep)
			if err != nil || h == "" {
				t.Fatalf("invalid province endpoint %q (%s): %v", ep, pn.Province, err)
			}
			port, perr := strconv.Atoi(pStr)
			if perr != nil || port < 1 || port > 65535 {
				t.Fatalf("invalid port in province endpoint %q", ep)
			}
		}
	}
	for _, cn := range cat.CityNodes {
		if !isValidZstaticCarrier(cn.Carrier) {
			t.Fatalf("invalid city carrier %q in %s/%s", cn.Carrier, cn.Province, cn.City)
		}
		h, pStr, err := net.SplitHostPort(cn.Endpoint)
		if err != nil || h == "" {
			t.Fatalf("invalid city endpoint %q (%s/%s): %v", cn.Endpoint, cn.Province, cn.City, err)
		}
		port, perr := strconv.Atoi(pStr)
		if perr != nil || port < 1 || port > 65535 {
			t.Fatalf("invalid port in city endpoint %q", cn.Endpoint)
		}
	}
}

func TestParsePingStats(t *testing.T) {
	icmpOut := "3 packets transmitted, 3 received, 0% packet loss, time 2003ms\nrtt min/avg/max/mdev = 10.1/12.5/15.2/1.1 ms"
	avg, loss := parsePingStats(icmpOut)
	if avg != 12.5 || loss != 0 {
		t.Fatalf("unexpected icmp stats: avg=%v loss=%v", avg, loss)
	}

	tcpingOK := "127.0.0.1:80: 3/3 open (loss 0%), rtt min/avg/max = 11.20/14.80/18.40 ms"
	avg, loss = parsePingStats(tcpingOK)
	if avg != 14.8 || loss != 0 {
		t.Fatalf("unexpected tcping ok stats: avg=%v loss=%v", avg, loss)
	}

	tcpingFail := "127.0.0.1:80: 0/3 open (100% loss)"
	avg, loss = parsePingStats(tcpingFail)
	if avg != 0 || loss != 100 {
		t.Fatalf("unexpected tcping fail stats: avg=%v loss=%v", avg, loss)
	}
}

func TestFleetPingTargetsTCPPort(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	t.Setenv("PANEL_DEMO_MODE", "0")
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	loginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "AdminPass123!"})
	lr := httptest.NewRecorder()
	lreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	lreq.Header.Set("Content-Type", "application/json")
	lreq.AddCookie(&http.Cookie{Name: auth.EntranceCookieName, Value: "panel"})
	h.ServeHTTP(lr, lreq)
	var adminCookie *http.Cookie
	for _, c := range lr.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			adminCookie = c
		}
	}

	doPut := func(body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/fleet/ping-targets", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: auth.EntranceCookieName, Value: "panel"})
		if adminCookie != nil {
			req.AddCookie(adminCookie)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	okRR := doPut(map[string]any{
		"targets": []map[string]string{
			{"name": "江苏苏州移动", "host": "js-suzhou-cm-v4.ip.zstaticcdn.com:443"},
		},
	})
	if okRR.Code != http.StatusOK {
		t.Fatalf("expected valid host:port accepted, got %d: %s", okRR.Code, okRR.Body.String())
	}

	badRR := doPut(map[string]any{
		"targets": []map[string]string{
			{"name": "bad", "host": "bad.host:99999"},
		},
	})
	if badRR.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid port rejected, got %d: %s", badRR.Code, badRR.Body.String())
	}
}
