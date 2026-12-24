package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	toolsmgr "panel/internal/agentcore/tools"
	"panel/internal/agentcore/traffic"
	"panel/internal/auth"
	"panel/internal/server/nodehub"
	"panel/internal/server/proxyhttp"
)

type PingTarget struct {
	Name string `json:"name"`
	Host string `json:"host"`
}

func (s *Server) registerFleetExtraRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/fleet/latency", s.handleFleetLatency)
	reg("POST /api/v1/fleet/latency/probe", s.handleFleetLatencyProbe)
	reg("GET /api/v1/fleet/ping-targets", s.handleGetPingTargets)
	reg("PUT /api/v1/fleet/ping-targets", s.handlePutPingTargets)
	reg("GET /api/v1/nodes/assets/fx-rates", s.handleGetFXRates)
	reg("PUT /api/v1/nodes/assets/fx-rates", s.handlePutFXRates)
	reg("POST /api/v1/nodes/assets/fx-rates/sync", s.handleSyncFXRates)
	reg("GET /api/v1/nodes/assets/export.csv", s.handleExportAssetsCSV)
}

func (s *Server) effectiveFXRates() map[string]float64 {
	out := map[string]float64{}
	for k, v := range approxCNYRates {
		out[k] = v
	}
	if raw := strings.TrimSpace(s.st.GetSetting("asset_fx_rates")); raw != "" {
		var saved map[string]float64
		if json.Unmarshal([]byte(raw), &saved) == nil {
			for k, v := range saved {
				if v > 0 {
					out[strings.ToUpper(strings.TrimSpace(k))] = v
				}
			}
		}
	}
	out["CNY"] = 1.0
	return out
}

func (s *Server) monthlyCostCNYDynamic(price float64, currency, cycle string) float64 {
	if price <= 0 {
		return 0
	}
	rates := s.effectiveFXRates()
	rate := rates[strings.ToUpper(strings.TrimSpace(currency))]
	if rate <= 0 {
		rate = 1.0
	}
	monthly := price
	switch strings.ToLower(strings.TrimSpace(cycle)) {
	case "quarterly":
		monthly = price / 3.0
	case "semiannual":
		monthly = price / 6.0
	case "annual":
		monthly = price / 12.0
	case "onetime":
		return 0
	}
	return math.Round(monthly*rate*100) / 100
}

func (s *Server) handleGetFXRates(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, map[string]any{"rates": s.effectiveFXRates()}, "ok")
}

func (s *Server) handlePutFXRates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Rates map[string]float64 `json:"rates"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	clean := map[string]float64{"CNY": 1.0}
	for k, v := range req.Rates {
		cc := strings.ToUpper(strings.TrimSpace(k))
		if cc != "" && v > 0 && v < 10000 {
			clean[cc] = math.Round(v*10000) / 10000
		}
	}
	b, _ := json.Marshal(clean)
	_ = s.st.SetSetting("asset_fx_rates", string(b), false)
	auth.WriteJSON(w, 200, 0, map[string]any{"rates": clean}, "ok")
}

func (s *Server) handleSyncFXRates(w http.ResponseWriter, r *http.Request) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://open.er-api.com/v6/latest/CNY", nil)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	resp, err := proxyhttp.SafeClient(s.st, 12*time.Second).Do(req)
	if err != nil {
		auth.WriteJSON(w, 502, 50201, nil, "fetch fx rates failed: "+err.Error())
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	var parsed struct {
		Result string             `json:"result"`
		Rates  map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.Result != "success" {
		auth.WriteJSON(w, 502, 50201, nil, "invalid fx response")
		return
	}
	clean := map[string]float64{"CNY": 1.0}
	for _, cc := range []string{"USD", "EUR", "GBP", "HKD", "JPY"} {
		if inv := parsed.Rates[cc]; inv > 0 {
			clean[cc] = math.Round((1.0/inv)*10000) / 10000
		}
	}
	b, _ := json.Marshal(clean)
	_ = s.st.SetSetting("asset_fx_rates", string(b), false)
	auth.WriteJSON(w, 200, 0, map[string]any{"rates": clean}, "ok")
}

func (s *Server) handleExportAssetsCSV(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.hub.ListNodes()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	p, _ := auth.GetPrincipal(r)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="panel-nodes-assets.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"ID", "Name", "Status", "IP", "Provider", "Group", "BillingCycle", "RenewPrice", "Currency", "MonthlyCNY", "ExpireDate", "TrafficLimitGB", "ResetDay", "Notes"})
	for _, n := range nodes {
		if p != nil && !p.AllowsNode(n.ID) {
			continue
		}
		exp := ""
		if n.ExpireAt > 0 {
			exp = time.Unix(n.ExpireAt, 0).Format("2006-01-02")
		}
		_ = cw.Write([]string{
			n.ID, n.Name, n.Status, n.PublicIP, n.Provider, n.NodeGroup, n.BillingCycle,
			fmt.Sprintf("%.2f", n.RenewPrice), n.Currency,
			fmt.Sprintf("%.2f", s.monthlyCostCNYDynamic(n.RenewPrice, n.Currency, n.BillingCycle)),
			exp, fmt.Sprintf("%.2f", n.TrafficLimitGB), strconv.Itoa(n.TrafficResetDay), n.AssetNotes,
		})
	}
	cw.Flush()
}

// syncNodeTrafficQuota pushes node asset traffic limits to the target node's traffic module.
func (s *Server) syncNodeTrafficQuota(node nodehub.NodeInfo) {
	if node.TrafficLimitGB <= 0 && node.TrafficResetDay <= 0 && node.TrafficMode == "" {
		return
	}
	cfg := traffic.Config{
		Enabled:  node.TrafficLimitGB > 0,
		ResetDay: node.TrafficResetDay,
		LimitGB:  node.TrafficLimitGB,
		Mode:     node.TrafficMode,
		Warn80:   true,
	}
	if cfg.ResetDay < 1 || cfg.ResetDay > 31 {
		cfg.ResetDay = 1
	}
	if cfg.Mode == "" {
		cfg.Mode = "both"
	}
	if node.IsLocal {
		if s.trf != nil {
			_, _ = s.trf.SaveConfig(cfg)
		}
		return
	}
	if node.Status != "online" {
		return
	}
	payload, _ := json.Marshal(cfg)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = s.hub.ForwardWithOptions(ctx, node.ID, http.MethodPut, "/api/v1/network/traffic/config", map[string]string{"Content-Type": "application/json"}, payload, 10*time.Second)
	}()
}

func (s *Server) pingTargets() []PingTarget {
	def := []PingTarget{
		{Name: "Cloudflare", Host: "1.1.1.1"},
		{Name: "Google DNS", Host: "8.8.8.8"},
		{Name: "阿里 DNS", Host: "223.5.5.5"},
	}
	raw := strings.TrimSpace(s.st.GetSetting("fleet_ping_targets"))
	if raw == "" {
		return def
	}
	var list []PingTarget
	if json.Unmarshal([]byte(raw), &list) != nil || len(list) == 0 {
		return def
	}
	return list
}

func (s *Server) handleGetPingTargets(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, map[string]any{"targets": s.pingTargets()}, "ok")
}

func (s *Server) handlePutPingTargets(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Targets []PingTarget `json:"targets"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	cleaned := make([]PingTarget, 0, len(req.Targets))
	for _, t := range req.Targets {
		rawHost := strings.TrimSpace(t.Host)
		var cleanHost string
		if h, pStr, serr := net.SplitHostPort(rawHost); serr == nil {
			vh, err := toolsmgr.ValidateDiagTarget(h)
			if err != nil {
				auth.WriteJSON(w, 400, 40001, nil, err.Error())
				return
			}
			port, perr := strconv.Atoi(pStr)
			if perr != nil || port < 1 || port > 65535 {
				auth.WriteJSON(w, 400, 40001, nil, fmt.Sprintf("invalid port in target: %q", rawHost))
				return
			}
			cleanHost = net.JoinHostPort(vh, strconv.Itoa(port))
		} else {
			vh, err := toolsmgr.ValidateDiagTarget(rawHost)
			if err != nil {
				auth.WriteJSON(w, 400, 40001, nil, err.Error())
				return
			}
			cleanHost = vh
		}
		nm := strings.TrimSpace(t.Name)
		if nm == "" {
			nm = cleanHost
		}
		cleaned = append(cleaned, PingTarget{Name: nm, Host: cleanHost})
	}
	b, _ := json.Marshal(cleaned)
	_ = s.st.SetSetting("fleet_ping_targets", string(b), false)
	auth.WriteJSON(w, 200, 0, map[string]any{"targets": cleaned}, "ok")
}

var (
	reLossPct   = regexp.MustCompile(`(?:(\d+(?:\.\d+)?)%\s*(?:packet\s+)?loss|loss\s+(\d+(?:\.\d+)?)%)`)
	reAvgRTT    = regexp.MustCompile(`(?:rtt|round-trip)[^=]*=\s*[\d.]+/([\d.]+)/`)
	reWinAvgRTT = regexp.MustCompile(`Average\s*=\s*(\d+)\s*ms`)
)

func parsePingStats(output string) (avgMs, lossPct float64) {
	if m := reLossPct.FindStringSubmatch(output); len(m) == 3 {
		if m[1] != "" {
			lossPct, _ = strconv.ParseFloat(m[1], 64)
		} else if m[2] != "" {
			lossPct, _ = strconv.ParseFloat(m[2], 64)
		}
	}
	if m := reAvgRTT.FindStringSubmatch(output); len(m) == 2 {
		avgMs, _ = strconv.ParseFloat(m[1], 64)
	} else if m := reWinAvgRTT.FindStringSubmatch(output); len(m) == 2 {
		avgMs, _ = strconv.ParseFloat(m[1], 64)
	}
	return avgMs, lossPct
}

func (s *Server) runFleetPingRound(ctx context.Context) int {
	targets := s.pingTargets()
	nodes := s.fleetOnlineNodesFor(nil)
	if len(targets) == 0 || len(nodes) == 0 {
		return 0
	}
	now := time.Now().Unix()
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		recorded int
	)
	for _, n := range nodes {
		for _, tgt := range targets {
			wg.Add(1)
			go func(node nodehub.NodeInfo, target PingTarget) {
				defer wg.Done()
				var out string
				var ok bool
				var dur int64
				diagReq := toolsmgr.DiagRequest{Type: "ping", Target: target.Host, Count: 3, TimeoutSec: 5}
				if h, pStr, serr := net.SplitHostPort(target.Host); serr == nil {
					if port, perr := strconv.Atoi(pStr); perr == nil && port >= 1 && port <= 65535 {
						diagReq = toolsmgr.DiagRequest{Type: "tcping", Target: h, Port: port, Count: 3, TimeoutSec: 5}
					}
				}
				if node.IsLocal {
					res := toolsmgr.RunDiag(ctx, diagReq)
					out, ok, dur = res.Output+"\n"+res.Summary, res.OK, res.DurationMs
				} else {
					payload, _ := json.Marshal(diagReq)
					resp, err := s.hub.ForwardWithOptions(ctx, node.ID, http.MethodPost, "/api/v1/tools/diag", map[string]string{"Content-Type": "application/json"}, payload, 15*time.Second)
					if err != nil || resp.Status >= 400 {
						return
					}
					var env struct {
						Data toolsmgr.DiagResult `json:"data"`
					}
					if json.Unmarshal(resp.Body, &env) != nil {
						return
					}
					out, ok, dur = env.Data.Output+"\n"+env.Data.Summary, env.Data.OK, env.Data.DurationMs
				}
				avgMs, lossPct := parsePingStats(out)
				if !ok && lossPct == 0 {
					lossPct = 100
				}
				if avgMs <= 0 && ok && dur > 0 {
					avgMs = float64(dur) / 3.0
				}
				_, err := s.st.DB.Exec(`INSERT INTO node_ping_points(node_id, target_name, target_host, latency_ms, loss_pct, ts) VALUES (?, ?, ?, ?, ?, ?)`,
					node.ID, target.Name, target.Host, math.Round(avgMs*100)/100, math.Round(lossPct*10)/10, now)
				if err == nil {
					mu.Lock()
					recorded++
					mu.Unlock()
				}
			}(n, tgt)
		}
	}
	wg.Wait()
	return recorded
}

func (s *Server) startFleetLatencyScheduler() {
	go func() {
		t := time.NewTicker(3 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-s.pruneStop:
				return
			case <-t.C:
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				s.runFleetPingRound(ctx)
				cancel()
			}
		}
	}()
}

func (s *Server) handleFleetLatencyProbe(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	n := s.runFleetPingRound(ctx)
	auth.WriteJSON(w, 200, 0, map[string]any{"recorded": n}, "ok")
}

func (s *Server) handleFleetLatency(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	hours, _ := strconv.Atoi(q.Get("hours"))
	if hours <= 0 || hours > 168 {
		hours = 24
	}
	target := strings.TrimSpace(q.Get("target"))
	since := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	names := map[string]string{"local": "local"}
	if nodes, err := s.hub.ListNodes(); err == nil {
		for _, n := range nodes {
			names[n.ID] = n.Name
		}
	}
	p, _ := auth.GetPrincipal(r)
	query := `SELECT node_id, target_name, target_host, latency_ms, loss_pct, ts FROM node_ping_points WHERE ts >= ?`
	args := []any{since}
	if target != "" {
		query += ` AND target_name = ?`
		args = append(args, target)
	}
	query += ` ORDER BY ts ASC LIMIT 3000`
	rows, err := s.st.DB.Query(query, args...)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	points := make([]map[string]any, 0)
	for rows.Next() {
		var nid, tname, thost string
		var lat, loss float64
		var ts int64
		if rows.Scan(&nid, &tname, &thost, &lat, &loss, &ts) == nil {
			if p != nil && !p.AllowsNode(nid) {
				continue
			}
			nm := names[nid]
			if nm == "" {
				nm = nid
			}
			points = append(points, map[string]any{
				"node_id": nid, "node_name": nm, "target_name": tname,
				"target_host": thost, "latency_ms": lat, "loss_pct": loss, "ts": ts,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"targets": s.pingTargets(), "points": points}, "ok")
}
