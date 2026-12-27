package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"panel/internal/agentcore/docker"
	"panel/internal/auth"
	"panel/internal/server/nodehub"
)

func (s *Server) registerFleetRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/nodes/assets/summary", s.handleAssetsSummary)
	reg("GET /api/v1/fleet/containers", s.handleFleetContainers)
	reg("GET /api/v1/fleet/websites", s.handleFleetWebsites)
	reg("GET /api/v1/fleet/certs", s.handleFleetCerts)
	reg("GET /api/v1/fleet/alerts", s.handleFleetAlerts)
	reg("POST /api/v1/fleet/compose-deploy", s.handleFleetComposeDeploy)
}

// Approx CNY conversion rates used strictly for dashboard cost aggregation estimates.
var approxCNYRates = map[string]float64{
	"CNY": 1.0,
	"USD": 7.25,
	"EUR": 7.85,
	"GBP": 9.20,
	"HKD": 0.93,
	"JPY": 0.048,
}

func monthlyCostCNY(price float64, currency, cycle string) float64 {
	if price <= 0 {
		return 0
	}
	rate := approxCNYRates[strings.ToUpper(strings.TrimSpace(currency))]
	if rate == 0 {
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

func daysUntil(expireAt, nowUnix int64) int {
	return int(math.Floor(float64(expireAt-nowUnix) / 86400.0))
}

func applyAssetTrafficQuota(item *NodeOverviewItem) {
	if item.TrafficLimitBytes <= 0 && item.TrafficLimitGB > 0 {
		item.TrafficLimitBytes = int64(math.Round(item.TrafficLimitGB * 1024 * 1024 * 1024))
	}
	if item.TrafficLimitBytes > 0 {
		item.TrafficUsedPct = math.Round((float64(item.TrafficUsedBytes)/float64(item.TrafficLimitBytes))*1000) / 10
	}
}

// resolveRemoteNodeTrafficQuota determines effective traffic usage/limit for a remote node.
// Priority:
// 1) Explicit Master node asset traffic_limit_gb > 0
// 2) Remote agent heartbeat with TrafficQuotaEnabled == true and TrafficLimitBytes > 0
// 3) Otherwise unlimited (limit = 0, usedPct = 0), ignoring legacy agents' default 1000 GiB when quota is disabled.
func resolveRemoteNodeTrafficQuota(n nodehub.NodeInfo, st nodehub.NodeMetricSnapshot, hasStat bool) (usedBytes, limitBytes int64, usedPct float64) {
	if hasStat {
		usedBytes = st.TrafficUsedBytes
	}
	if n.TrafficLimitGB > 0 {
		limitBytes = int64(math.Round(n.TrafficLimitGB * 1024 * 1024 * 1024))
	} else if hasStat && st.TrafficQuotaEnabled && st.TrafficLimitBytes > 0 {
		limitBytes = st.TrafficLimitBytes
	}
	if limitBytes > 0 {
		usedPct = math.Round((float64(usedBytes)/float64(limitBytes))*1000) / 10
	}
	return usedBytes, limitBytes, usedPct
}

// resolveTargetNodeIDs merges explicit node IDs with optional group and tag filters.
func (s *Server) resolveTargetNodeIDs(explicit []string, group, tag string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0)
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range explicit {
		add(id)
	}
	grp := strings.TrimSpace(group)
	tg := strings.TrimSpace(tag)
	if grp != "" || tg != "" {
		if nodes, err := s.hub.ListNodes(); err == nil {
			for _, n := range nodes {
				if grp != "" && strings.EqualFold(strings.TrimSpace(n.NodeGroup), grp) {
					add(n.ID)
				}
				if tg != "" {
					for _, t := range n.Tags {
						if strings.EqualFold(strings.TrimSpace(t), tg) {
							add(n.ID)
							break
						}
					}
				}
			}
		}
	}
	return out
}

func (s *Server) handleAssetsSummary(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.hub.ListNodes()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	statsMap := make(map[string]nodehub.NodeMetricSnapshot)
	for _, st := range s.hub.NodeStats() {
		statsMap[st.NodeID] = st
	}
	localUsed, localLimit := int64(0), int64(0)
	if s.trf != nil {
		ts := s.trf.Summary()
		localUsed, localLimit = ts.CountedBytes, ts.LimitBytes
	}
	warnDays := 30
	if raw := strings.TrimSpace(s.st.GetSetting("alert_node_expire_days")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n*2 > warnDays {
			warnDays = n * 2
		}
	}
	nowUnix := time.Now().Unix()

	type expiringItem struct {
		ID           string  `json:"id"`
		Name         string  `json:"name"`
		Provider     string  `json:"provider"`
		NodeGroup    string  `json:"node_group"`
		ExpireAt     int64   `json:"expire_at"`
		DaysLeft     int     `json:"days_left"`
		RenewPrice   float64 `json:"renew_price"`
		Currency     string  `json:"currency"`
		BillingCycle string  `json:"billing_cycle"`
	}
	byGroup := map[string]int{}
	byProvider := map[string]int{}
	monthlyByCurrency := map[string]float64{}
	expiring := make([]expiringItem, 0)
	online := 0
	totalMonthlyCNY := 0.0
	var totalUsed, totalLimit int64
	hasUnlimited := false
	expiredCount := 0

	for _, n := range nodes {
		if n.IsLocal || n.Status == "online" {
			online++
		}
		g := strings.TrimSpace(n.NodeGroup)
		if g == "" {
			g = "未分组"
		}
		byGroup[g]++
		pv := strings.TrimSpace(n.Provider)
		if pv != "" {
			byProvider[pv]++
		}
		if n.RenewPrice > 0 {
			c := strings.ToUpper(strings.TrimSpace(n.Currency))
			if c == "" {
				c = "CNY"
			}
			m := n.RenewPrice
			switch strings.ToLower(n.BillingCycle) {
			case "quarterly":
				m /= 3.0
			case "semiannual":
				m /= 6.0
			case "annual":
				m /= 12.0
			case "onetime":
				m = 0
			}
			monthlyByCurrency[c] = math.Round((monthlyByCurrency[c]+m)*100) / 100
			totalMonthlyCNY += s.monthlyCostCNYDynamic(n.RenewPrice, c, n.BillingCycle)
		}
		used, limit := int64(0), int64(0)
		if n.IsLocal {
			used, limit = localUsed, localLimit
			if limit <= 0 && n.TrafficLimitGB > 0 {
				limit = int64(math.Round(n.TrafficLimitGB * 1024 * 1024 * 1024))
			}
		} else {
			st, hasStat := statsMap[n.ID]
			used, limit, _ = resolveRemoteNodeTrafficQuota(n, st, hasStat)
		}
		if limit <= 0 {
			hasUnlimited = true
		}
		totalUsed += used
		totalLimit += limit

		if n.ExpireAt > 0 {
			dl := daysUntil(n.ExpireAt, nowUnix)
			if dl < 0 {
				expiredCount++
			}
			if dl <= warnDays {
				expiring = append(expiring, expiringItem{
					ID: n.ID, Name: n.Name, Provider: n.Provider, NodeGroup: n.NodeGroup,
					ExpireAt: n.ExpireAt, DaysLeft: dl, RenewPrice: n.RenewPrice,
					Currency: n.Currency, BillingCycle: n.BillingCycle,
				})
			}
		}
	}
	sort.Slice(expiring, func(i, j int) bool { return expiring[i].DaysLeft < expiring[j].DaysLeft })
	totalMonthlyCNY = math.Round(totalMonthlyCNY*100) / 100
	trafficPct := 0.0
	if hasUnlimited {
		totalLimit = 0
	} else if totalLimit > 0 {
		trafficPct = math.Round((float64(totalUsed)/float64(totalLimit))*1000) / 10
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"total_nodes":           len(nodes),
		"online_nodes":          online,
		"total_monthly_cny":     totalMonthlyCNY,
		"total_annual_cny":      math.Round(totalMonthlyCNY*12*100) / 100,
		"monthly_by_currency":   monthlyByCurrency,
		"total_traffic_used":    totalUsed,
		"total_traffic_limit":   totalLimit,
		"total_traffic_pct":     trafficPct,
		"has_unlimited_traffic": hasUnlimited,
		"expiring_count":        len(expiring),
		"expired_count":         expiredCount,
		"expiring_nodes":        expiring,
		"by_group":              byGroup,
		"by_provider":           byProvider,
	}, "ok")
}

func (s *Server) fleetOnlineNodesFor(r *http.Request) []nodehub.NodeInfo {
	var p *auth.Principal
	if r != nil {
		p, _ = auth.GetPrincipal(r)
	}
	all, err := s.hub.ListNodes()
	if err != nil {
		return nil
	}
	out := make([]nodehub.NodeInfo, 0, len(all))
	for _, n := range all {
		if (n.IsLocal || n.Status == "online") && (p == nil || p.AllowsNode(n.ID)) {
			out = append(out, n)
		}
	}
	return out
}

func (s *Server) handleFleetContainers(w http.ResponseWriter, r *http.Request) {
	type fleetContainer struct {
		NodeID    string `json:"node_id"`
		NodeName  string `json:"node_name"`
		NodeGroup string `json:"node_group"`
		ID        string `json:"id"`
		Name      string `json:"name"`
		Image     string `json:"image"`
		State     string `json:"state"`
		Status    string `json:"status"`
		Ports     string `json:"ports"`
	}
	nodes := s.fleetOnlineNodesFor(r)
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		out  = make([]fleetContainer, 0)
		errs = make([]map[string]string, 0)
	)
	for _, n := range nodes {
		wg.Add(1)
		go func(node nodehub.NodeInfo) {
			defer wg.Done()
			var list []docker.ContainerSummary
			if node.IsLocal {
				if !s.dm.Available() {
					return
				}
				var err error
				list, err = s.dm.ListContainers()
				if err != nil {
					mu.Lock()
					errs = append(errs, map[string]string{"node_id": node.ID, "node_name": node.Name, "error": err.Error()})
					mu.Unlock()
					return
				}
			} else {
				ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
				defer cancel()
				resp, err := s.hub.ForwardWithOptions(ctx, node.ID, http.MethodGet, "/api/v1/docker/containers", nil, nil, 8*time.Second)
				if err != nil || resp.Status >= 400 {
					msg := "unreachable"
					if err != nil {
						msg = err.Error()
					}
					mu.Lock()
					errs = append(errs, map[string]string{"node_id": node.ID, "node_name": node.Name, "error": msg})
					mu.Unlock()
					return
				}
				var env struct {
					Data struct {
						Installed bool                      `json:"installed"`
						Items     []docker.ContainerSummary `json:"items"`
					} `json:"data"`
				}
				if json.Unmarshal(resp.Body, &env) != nil || !env.Data.Installed {
					return
				}
				list = env.Data.Items
			}
			mu.Lock()
			for _, c := range list {
				out = append(out, fleetContainer{
					NodeID: node.ID, NodeName: node.Name, NodeGroup: node.NodeGroup,
					ID: c.ID, Name: c.Name, Image: c.Image, State: c.State, Status: c.Status, Ports: c.Ports,
				})
			}
			mu.Unlock()
		}(n)
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool {
		if out[i].NodeName != out[j].NodeName {
			return out[i].NodeName < out[j].NodeName
		}
		return out[i].Name < out[j].Name
	})
	auth.WriteJSON(w, 200, 0, map[string]any{"items": out, "errors": errs}, "ok")
}

func (s *Server) handleFleetWebsites(w http.ResponseWriter, r *http.Request) {
	type fleetSite struct {
		NodeID       string   `json:"node_id"`
		NodeName     string   `json:"node_name"`
		ID           string   `json:"id"`
		Name         string   `json:"name"`
		Domains      []string `json:"domains"`
		SiteType     string   `json:"site_type"`
		ProxyTarget  string   `json:"proxy_target"`
		HTTPSEnabled bool     `json:"https_enabled"`
		Enabled      bool     `json:"enabled"`
		Status       string   `json:"status"`
	}
	nodes := s.fleetOnlineNodesFor(r)
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		out  = make([]fleetSite, 0)
		errs = make([]map[string]string, 0)
	)
	for _, n := range nodes {
		wg.Add(1)
		go func(node nodehub.NodeInfo) {
			defer wg.Done()
			var rawItems []map[string]any
			if node.IsLocal {
				sites, err := s.wm.List()
				if err != nil {
					mu.Lock()
					errs = append(errs, map[string]string{"node_id": node.ID, "node_name": node.Name, "error": err.Error()})
					mu.Unlock()
					return
				}
				b, _ := json.Marshal(sites)
				_ = json.Unmarshal(b, &rawItems)
			} else {
				ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
				defer cancel()
				resp, err := s.hub.ForwardWithOptions(ctx, node.ID, http.MethodGet, "/api/v1/websites", nil, nil, 8*time.Second)
				if err != nil || resp.Status >= 400 {
					msg := "unreachable"
					if err != nil {
						msg = err.Error()
					}
					mu.Lock()
					errs = append(errs, map[string]string{"node_id": node.ID, "node_name": node.Name, "error": msg})
					mu.Unlock()
					return
				}
				var env struct {
					Data struct {
						Items []map[string]any `json:"items"`
					} `json:"data"`
				}
				if json.Unmarshal(resp.Body, &env) != nil {
					return
				}
				rawItems = env.Data.Items
			}
			mu.Lock()
			for _, it := range rawItems {
				fs := fleetSite{
					NodeID: node.ID, NodeName: node.Name,
					ID:          fmt.Sprint(it["id"]),
					Name:        fmt.Sprint(it["name"]),
					SiteType:    fmt.Sprint(it["site_type"]),
					ProxyTarget: fmt.Sprint(it["proxy_target"]),
					Status:      fmt.Sprint(it["status"]),
				}
				if fs.ProxyTarget == "<nil>" {
					fs.ProxyTarget = ""
				}
				if ds, ok := it["domains"].([]any); ok {
					for _, d := range ds {
						fs.Domains = append(fs.Domains, fmt.Sprint(d))
					}
				}
				if b, ok := it["https_enabled"].(bool); ok {
					fs.HTTPSEnabled = b
				}
				if b, ok := it["enabled"].(bool); ok {
					fs.Enabled = b
				}
				out = append(out, fs)
			}
			mu.Unlock()
		}(n)
	}
	wg.Wait()
	auth.WriteJSON(w, 200, 0, map[string]any{"items": out, "errors": errs}, "ok")
}

func (s *Server) handleFleetCerts(w http.ResponseWriter, r *http.Request) {
	names := map[string]string{"local": "local"}
	if nodes, err := s.hub.ListNodes(); err == nil {
		for _, n := range nodes {
			names[n.ID] = n.Name
		}
	}
	rows, err := s.st.DB.Query(`SELECT id, primary_domain, domains_json, source, COALESCE(NULLIF(issue_node_id,''),'local'), issuer, not_after, auto_renew, renew_status FROM certificates ORDER BY not_after ASC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	nowUnix := time.Now().Unix()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, dom, djson, src, nid, issuer, rstat string
		var na int64
		var ar int
		if rows.Scan(&id, &dom, &djson, &src, &nid, &issuer, &na, &ar, &rstat) == nil {
			var domains []string
			_ = json.Unmarshal([]byte(djson), &domains)
			nm := names[nid]
			if nm == "" {
				nm = nid
			}
			days := 0
			if na > 0 {
				days = daysUntil(na, nowUnix)
			}
			out = append(out, map[string]any{
				"id": id, "primary_domain": dom, "domains": domains, "source": src,
				"node_id": nid, "node_name": nm, "issuer": issuer, "not_after": na,
				"days_left": days, "auto_renew": ar == 1, "renew_status": rstat,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"items": out}, "ok")
}

func (s *Server) handleFleetAlerts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	names := map[string]string{"local": "local"}
	if nodes, err := s.hub.ListNodes(); err == nil {
		for _, n := range nodes {
			names[n.ID] = n.Name
		}
	}
	var conds []string
	var args []any
	if nid := strings.TrimSpace(q.Get("node_id")); nid != "" {
		conds = append(conds, "node_id = ?")
		args = append(args, nid)
	}
	if lvl := strings.TrimSpace(q.Get("level")); lvl != "" {
		conds = append(conds, "level = ?")
		args = append(args, lvl)
	}
	if cat := strings.TrimSpace(q.Get("category")); cat != "" {
		conds = append(conds, "category = ?")
		args = append(args, cat)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	rows, err := s.st.DB.Query(`SELECT id, node_id, category, level, title, message, COALESCE(ai_analysis,''), created_at FROM alert_events `+where+` ORDER BY id DESC LIMIT ?`, args...)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, ca int64
		var nid, cat, lvl, title, msg, aiText string
		if rows.Scan(&id, &nid, &cat, &lvl, &title, &msg, &aiText, &ca) == nil {
			nm := names[nid]
			if nm == "" {
				nm = nid
			}
			out = append(out, map[string]any{
				"id": id, "node_id": nid, "node_name": nm, "category": cat,
				"level": lvl, "title": title, "message": msg, "ai_analysis": aiText, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"items": out}, "ok")
}

func (s *Server) handleFleetComposeDeploy(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		NodeIDs      []string `json:"node_ids"`
		Group        string   `json:"group"`
		Tag          string   `json:"tag"`
		Name         string   `json:"name"`
		TemplateSlug string   `json:"template_slug"`
		ComposeYAML  string   `json:"compose_yaml"`
		Env          string   `json:"env"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	targets := s.resolveTargetNodeIDs(req.NodeIDs, req.Group, req.Tag)
	if len(targets) == 0 {
		auth.WriteJSON(w, 400, 40001, nil, "no target nodes matched")
		return
	}
	yml := strings.TrimSpace(req.ComposeYAML)
	if yml == "" && strings.TrimSpace(req.TemplateSlug) != "" {
		if err := s.st.DB.QueryRow(`SELECT compose_yaml FROM app_templates WHERE slug=?`, strings.TrimSpace(req.TemplateSlug)).Scan(&yml); err != nil {
			auth.WriteJSON(w, 404, 40404, nil, "template not found")
			return
		}
	}
	stackName := strings.TrimSpace(req.Name)
	if stackName == "" || yml == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name and compose_yaml (or template_slug) are required")
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"name":         stackName,
		"compose_yaml": yml,
		"env":          req.Env,
		"action":       "up",
	})
	tsk := s.taskMgr.StartAsyncStreamContext("local", "fleet_deploy", fmt.Sprintf("批量下发 Compose %s (%d 节点)", stackName, len(targets)), func(ctx context.Context, appendLog func(string)) error {
		failed := 0
		for _, nid := range targets {
			if err := ctx.Err(); err != nil {
				return err
			}
			appendLog(fmt.Sprintf("=== 节点 %s ===\n", nid))
			if nid == "local" {
				if err := s.dm.SaveAndRunStackStreamWithOptions(stackName, yml, req.Env, "up", false, appendLog); err != nil {
					appendLog(fmt.Sprintf("[ERROR] %s: %v\n", nid, err))
					failed++
				} else {
					appendLog(fmt.Sprintf("[OK] %s\n", nid))
				}
				continue
			}
			resp, err := s.hub.ForwardWithOptions(ctx, nid, http.MethodPost, "/api/v1/docker/stacks", map[string]string{"Content-Type": "application/json"}, payload, 180*time.Second)
			if err != nil {
				appendLog(fmt.Sprintf("[ERROR] %s: %v\n", nid, err))
				failed++
			} else if resp.Status >= 400 || resp.Error != "" {
				appendLog(fmt.Sprintf("[ERROR] %s: HTTP %d %s %s\n", nid, resp.Status, resp.Error, string(resp.Body)))
				failed++
			} else {
				appendLog(fmt.Sprintf("[OK] %s\n", nid))
			}
		}
		if failed > 0 {
			return fmt.Errorf("%d/%d nodes failed", failed, len(targets))
		}
		return nil
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}
