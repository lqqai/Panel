package api

// handlers_cost_report.go — 服务器资产与成本报表接口。
//
// 纯计算见 cost_report_calc.go / cost_report_waste.go / cost_report_ics.go。
// 路由：
//   GET /api/v1/fleet/cost/summary
//   GET /api/v1/fleet/cost/trend?range=12m&ahead=0
//   GET /api/v1/fleet/cost/breakdown?by=vendor|group
//   GET /api/v1/fleet/cost/renewals?month=YYYY-MM
//   GET /api/v1/fleet/cost/renewals.ics?alarm=7,1&months=12&lang=zh
//   GET /api/v1/fleet/cost/traffic
//   GET /api/v1/fleet/cost/waste
//   GET|PUT /api/v1/fleet/cost/rules
//   GET /api/v1/public/calendar/renewals.ics?token=pnl_live_...（需 calendar:read 范围的 API Token）

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/nodehub"
	"panel/internal/vault"
)

const (
	costRulesSettingKey = "cost_report_rules"
	// CostCalendarScope 是订阅链接专用的只读 API Token 范围，仅可用于 /public/calendar/renewals.ics。
	CostCalendarScope = "calendar:read"
)

func (s *Server) registerCostReportRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/fleet/cost/summary", s.handleCostSummary)
	reg("GET /api/v1/fleet/cost/trend", s.handleCostTrend)
	reg("GET /api/v1/fleet/cost/breakdown", s.handleCostBreakdown)
	reg("GET /api/v1/fleet/cost/renewals", s.handleCostRenewals)
	reg("GET /api/v1/fleet/cost/renewals.ics", s.handleCostRenewalsICS)
	reg("GET /api/v1/fleet/cost/traffic", s.handleCostTraffic)
	reg("GET /api/v1/fleet/cost/waste", s.handleCostWaste)
	reg("GET /api/v1/fleet/cost/rules", s.handleCostGetRules)
	reg("PUT /api/v1/fleet/cost/rules", s.handleCostPutRules)
}

// registerCostReportPublicRoutes 注册无需会话（用 token 查询参数鉴权）的只读订阅端点。
func (s *Server) registerCostReportPublicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/public/calendar/renewals.ics", s.authSvc.RateLimit(true, s.handleCostRenewalsICSPublic))
}

// ---- 数据收集 --------------------------------------------------------------

func (s *Server) costReportAssets(p *auth.Principal) []crAsset {
	nodes, err := s.hub.ListNodes()
	if err != nil {
		return nil
	}
	created := map[string]int64{}
	if rows, err := s.st.DB.Query(`SELECT id, created_at FROM nodes`); err == nil {
		for rows.Next() {
			var id string
			var ca int64
			if rows.Scan(&id, &ca) == nil {
				created[id] = ca
			}
		}
		rows.Close()
	}
	statsMap := map[string]nodehub.NodeMetricSnapshot{}
	for _, st := range s.hub.NodeStats() {
		statsMap[st.NodeID] = st
	}
	out := make([]crAsset, 0, len(nodes))
	for _, n := range nodes {
		if p != nil && !p.AllowsNode(n.ID) {
			continue
		}
		a := crAsset{
			ID: n.ID, Name: n.Name, Vendor: strings.TrimSpace(n.Provider), Group: strings.TrimSpace(n.NodeGroup),
			Price: n.RenewPrice, Currency: n.Currency, Cycle: n.BillingCycle,
			ExpireAt: n.ExpireAt, CreatedAt: created[n.ID],
			IsLocal: n.IsLocal, Online: n.IsLocal || n.Status == "online", LastSeenAt: n.LastSeenAt,
			TrafficResetDay: n.TrafficResetDay,
		}
		if n.IsLocal {
			if s.mc != nil {
				ov := s.mc.Overview()
				a.HasMetrics = true
				a.CPUPct, a.MemPct, a.Load1 = ov.Latest.CPUPct, ov.Latest.MemPct, ov.Latest.Load1
			}
			if s.trf != nil {
				ts := s.trf.Summary()
				a.TrafficUsed, a.TrafficLimit = ts.CountedBytes, ts.LimitBytes
				a.TrafficCycleStart, a.TrafficCycleEnd = ts.CycleStart, ts.CycleEnd
			}
			if n.TrafficLimitGB > 0 {
				it := NodeOverviewItem{NodeInfo: n, TrafficUsedBytes: a.TrafficUsed, TrafficLimitBytes: a.TrafficLimit}
				applyAssetTrafficQuota(&it)
				a.TrafficLimit = it.TrafficLimitBytes
			}
		} else {
			st, hasStat := statsMap[n.ID]
			a.TrafficUsed, a.TrafficLimit, _ = resolveRemoteNodeTrafficQuota(n, st, hasStat)
			if hasStat {
				a.TrafficCycleStart, a.TrafficCycleEnd = st.TrafficCycleStart, st.TrafficCycleEnd
				if a.Online {
					a.HasMetrics = true
					a.CPUPct, a.MemPct, a.Load1 = st.CPUPct, st.MemPct, st.Load1
				}
			}
		}
		out = append(out, a)
	}
	return out
}

func (s *Server) costReportRules() crRules {
	raw := strings.TrimSpace(s.st.GetSetting(costRulesSettingKey))
	var in crRules
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &in)
	}
	return crSanitizeRules(in)
}

func crLocation(r *http.Request) *time.Location {
	if tz := strings.TrimSpace(r.URL.Query().Get("tz")); tz != "" && len(tz) <= 64 {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	return time.Local
}

func crBadRequest(w http.ResponseWriter, msg string) {
	auth.WriteJSON(w, http.StatusBadRequest, 40001, nil, msg)
}

// ---- 概览 / 趋势 / 分摊 ----------------------------------------------------

func (s *Server) handleCostSummary(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	loc, now := crLocation(r), time.Now()
	rates := s.effectiveFXRates()
	assets := s.costReportAssets(p)
	rules := s.costReportRules()
	sum := crBuildSummary(assets, rates, loc, now, rules.ExpiringDays)
	auth.WriteJSON(w, 200, 0, map[string]any{"summary": sum, "fx_rates": rates, "generated_at": now.Unix()}, "ok")
}

var reCostRange = regexp.MustCompile(`^(\d{1,2})([my])$`)

func (s *Server) handleCostTrend(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back := 12
	if raw := strings.ToLower(strings.TrimSpace(q.Get("range"))); raw != "" {
		m := reCostRange.FindStringSubmatch(raw)
		if m == nil {
			crBadRequest(w, "range must look like 12m or 2y")
			return
		}
		n, _ := strconv.Atoi(m[1])
		if m[2] == "y" {
			n *= 12
		}
		if n < 1 || n > 60 {
			crBadRequest(w, "range must be between 1 and 60 months")
			return
		}
		back = n
	}
	ahead := 0
	if raw := strings.TrimSpace(q.Get("ahead")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 24 {
			crBadRequest(w, "ahead must be between 0 and 24")
			return
		}
		ahead = n
	}
	p, _ := auth.GetPrincipal(r)
	loc, now := crLocation(r), time.Now()
	rates := s.effectiveFXRates()
	assets := s.costReportAssets(p)
	pts, miss := crBuildTrend(assets, rates, loc, now, back, ahead)
	curYear := now.In(loc).Year()
	ypts, _ := crBuildTrendRange(assets, rates, loc, now,
		time.Date(curYear-2, 1, 1, 0, 0, 0, 0, loc), time.Date(curYear, 12, 1, 0, 0, 0, 0, loc))
	auth.WriteJSON(w, 200, 0, map[string]any{
		"range_months": back, "ahead": ahead, "points": pts, "years": crAggregateYears(ypts), "fx_missing": miss,
		"basis": "retro", // 按当前配置回溯推算，非历史快照
	}, "ok")
}

func (s *Server) handleCostBreakdown(w http.ResponseWriter, r *http.Request) {
	by := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("by")))
	if by == "" {
		by = "vendor"
	}
	if by != "vendor" && by != "group" {
		crBadRequest(w, "by must be vendor or group")
		return
	}
	p, _ := auth.GetPrincipal(r)
	items, total, excl := crBreakdown(s.costReportAssets(p), s.effectiveFXRates(), by, time.Now())
	auth.WriteJSON(w, 200, 0, map[string]any{
		"by": by, "total_monthly_cny": total, "total_annual_cny": crRound2(total * 12),
		"items": items, "excluded_expired": excl,
	}, "ok")
}

// ---- 续费日历 --------------------------------------------------------------

func (s *Server) handleCostRenewals(w http.ResponseWriter, r *http.Request) {
	loc, now := crLocation(r), time.Now()
	nowL := now.In(loc)
	month := crMonthStart(nowL)
	if raw := strings.TrimSpace(r.URL.Query().Get("month")); raw != "" {
		m, err := time.ParseInLocation("2006-01", raw, loc)
		if err != nil || m.Year() < 2000 || m.Year() > 2100 {
			crBadRequest(w, "month must be YYYY-MM")
			return
		}
		month = m
	}
	p, _ := auth.GetPrincipal(r)
	rates := s.effectiveFXRates()
	assets := s.costReportAssets(p)
	items := crRenewalsInRange(assets, rates, loc, now, month, crAddMonths(month, 1), nil)
	day0 := crDateOnly(nowL)
	upcoming := crRenewalsInRange(assets, rates, loc, now, day0, day0.AddDate(0, 0, 60),
		map[string]bool{crKindDue: true, crKindForecast: true})
	expired := crRenewalsInRange(assets, rates, loc, now, time.Unix(0, 0).In(loc), now, map[string]bool{crKindExpired: true})
	auth.WriteJSON(w, 200, 0, map[string]any{
		"month": month.Format("2006-01"), "today": day0.Format("2006-01-02"),
		"items": items, "totals": crTotalRenewals(items),
		"upcoming": upcoming, "expired": expired,
	}, "ok")
}

func crParseAlarmDays(raw string) ([]int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []int{7, 1}, true
	}
	if raw == "none" {
		return nil, true
	}
	var out []int
	seen := map[int]bool{}
	for _, part := range strings.Split(raw, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n < 0 || n > 60 {
			return nil, false
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) > 4 {
		return nil, false
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out, true
}

// crRenewalEvents 把续费事件转成 iCal 全天事件（UID 稳定：节点 ID + 日期）。
func crRenewalEvents(items []crRenewal, lang string, loc *time.Location) []crICSEvent {
	en := strings.HasPrefix(strings.ToLower(lang), "en")
	out := make([]crICSEvent, 0, len(items))
	for _, it := range items {
		d, err := time.ParseInLocation("2006-01-02", it.Date, loc)
		if err != nil {
			continue
		}
		amt := fmt.Sprintf("%.2f %s", it.Amount, it.Currency)
		var summary string
		switch {
		case it.Kind == crKindExpired && en:
			summary = "Expired: " + it.NodeName
		case it.Kind == crKindExpired:
			summary = "已过期未续费：" + it.NodeName
		case it.Kind == crKindExpiry && en:
			summary = "Expiry: " + it.NodeName
		case it.Kind == crKindExpiry:
			summary = "到期：" + it.NodeName
		case en:
			summary = "Renewal: " + it.NodeName
			if it.Amount > 0 {
				summary += " · " + amt
			}
		default:
			summary = "续费：" + it.NodeName
			if it.Amount > 0 {
				summary += " · " + amt
			}
		}
		var desc []string
		if en {
			desc = append(desc, "Node: "+it.NodeName)
			if it.Vendor != "" {
				desc = append(desc, "Vendor: "+it.Vendor)
			}
			if it.Group != "" {
				desc = append(desc, "Group: "+it.Group)
			}
			if it.Amount > 0 {
				desc = append(desc, fmt.Sprintf("Amount: %s (≈ %.2f CNY), cycle: %s", amt, it.AmountCNY, it.Cycle))
			}
			if it.Kind == crKindForecast {
				desc = append(desc, "Projected renewal based on the current billing cycle.")
			}
		} else {
			desc = append(desc, "节点："+it.NodeName)
			if it.Vendor != "" {
				desc = append(desc, "商家："+it.Vendor)
			}
			if it.Group != "" {
				desc = append(desc, "分组："+it.Group)
			}
			if it.Amount > 0 {
				desc = append(desc, fmt.Sprintf("金额：%s（约 %.2f CNY），周期：%s", amt, it.AmountCNY, it.Cycle))
			}
			if it.Kind == crKindForecast {
				desc = append(desc, "按当前计费周期推算的预计续费。")
			}
		}
		cat := "Renewal"
		if !en {
			cat = "续费"
		}
		out = append(out, crICSEvent{
			UID: crICSUID(it.NodeID, d), Summary: summary, Description: strings.Join(desc, "\n"),
			Date: d, Categories: []string{cat},
		})
	}
	return out
}

func (s *Server) renderRenewalICS(assets []crAsset, r *http.Request) (string, bool) {
	q := r.URL.Query()
	alarms, ok := crParseAlarmDays(q.Get("alarm"))
	if !ok {
		return "", false
	}
	monthsAhead := 12
	if raw := strings.TrimSpace(q.Get("months")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 36 {
			return "", false
		}
		monthsAhead = n
	}
	lang := q.Get("lang")
	loc, now := crLocation(r), time.Now()
	day0 := crDateOnly(now.In(loc))
	items := crRenewalsInRange(assets, s.effectiveFXRates(), loc, now, day0.AddDate(0, 0, -90), crAddMonths(day0, monthsAhead),
		map[string]bool{crKindDue: true, crKindForecast: true, crKindExpired: true, crKindExpiry: true})
	name := "Panel 节点续费日历"
	if strings.HasPrefix(strings.ToLower(lang), "en") {
		name = "Panel Node Renewals"
	}
	return crBuildICS(name, crRenewalEvents(items, lang, loc), now, alarms), true
}

func writeICS(w http.ResponseWriter, body string, download bool) {
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=300")
	if download {
		w.Header().Set("Content-Disposition", `attachment; filename="panel-renewals.ics"`)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func (s *Server) handleCostRenewalsICS(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	body, ok := s.renderRenewalICS(s.costReportAssets(p), r)
	if !ok {
		crBadRequest(w, "invalid alarm (0-60 days, at most 4 comma separated values) or months (1-36)")
		return
	}
	writeICS(w, body, true)
}

func crIPAllowed(ip, rawJSON string) bool {
	rawJSON = strings.TrimSpace(rawJSON)
	if rawJSON == "" || rawJSON == "[]" {
		return true
	}
	var entries []string
	if json.Unmarshal([]byte(rawJSON), &entries) != nil {
		return false
	}
	if len(entries) == 0 {
		return true
	}
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return false
	}
	for _, e := range entries {
		e = strings.TrimSpace(e)
		if strings.Contains(e, "/") {
			if _, cidr, err := net.ParseCIDR(e); err == nil && cidr.Contains(parsed) {
				return true
			}
		} else if x := net.ParseIP(e); x != nil && x.Equal(parsed) {
			return true
		}
	}
	return false
}

// crScopeAllowsCalendar：订阅链接只接受显式的 calendar / calendar:read 范围，拒绝 "*"、"read" 等宽泛范围，
// 避免把高权限 Token 暴露在 URL 中。
func crScopeAllowsCalendar(scopesJSON string) bool {
	var scopes []string
	if json.Unmarshal([]byte(scopesJSON), &scopes) != nil {
		return false
	}
	for _, sc := range scopes {
		switch strings.ToLower(strings.TrimSpace(sc)) {
		case CostCalendarScope, "calendar":
			return true
		}
	}
	return false
}

func (s *Server) handleCostRenewalsICSPublic(w http.ResponseWriter, r *http.Request) {
	if banned, _ := s.authSvc.CheckIPBlacklist(r); banned {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !s.authSvc.CheckIPWhitelist(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	tok := strings.TrimSpace(r.URL.Query().Get("token"))
	if !strings.HasPrefix(tok, "pnl_live_") || len(tok) > 128 {
		http.NotFound(w, r)
		return
	}
	var tid, uid, scopes, allowedIPs, role, grants, perms string
	var expiresAt int64
	err := s.st.DB.QueryRow(`SELECT t.id, t.user_id, t.scopes_json, t.allowed_ips_json, t.expires_at,
		COALESCE(NULLIF(u.role,''),'admin'), COALESCE(u.node_grants_json,'["*"]'), COALESCE(ro.permissions_json,'')
		FROM api_tokens t JOIN users u ON u.id=t.user_id LEFT JOIN roles ro ON ro.name=u.role WHERE t.token_hash=?`,
		vault.SHA256Hex(tok)).Scan(&tid, &uid, &scopes, &allowedIPs, &expiresAt, &role, &grants, &perms)
	now := time.Now()
	if err != nil || (expiresAt > 0 && expiresAt < now.Unix()) || !crScopeAllowsCalendar(scopes) ||
		!crIPAllowed(s.authSvc.ClientIP(r), allowedIPs) {
		http.NotFound(w, r)
		return
	}
	pr := &auth.Principal{UserID: uid, Role: auth.NormalizeRoleKey(role), Permissions: map[string][]string{}}
	_ = json.Unmarshal([]byte(grants), &pr.NodeGrants)
	if strings.TrimSpace(perms) != "" {
		_ = json.Unmarshal([]byte(perms), &pr.Permissions)
	}
	if !pr.HasPerm("nodes", "read") {
		http.NotFound(w, r)
		return
	}
	_, _ = s.st.DB.Exec(`UPDATE api_tokens SET last_used_at=? WHERE id=?`, now.Unix(), tid)
	body, ok := s.renderRenewalICS(s.costReportAssets(pr), r)
	if !ok {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	writeICS(w, body, false)
}

// ---- 流量对比 / 浪费提示 / 规则 -------------------------------------------

func (s *Server) handleCostTraffic(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	loc, now := crLocation(r), time.Now()
	rows := crTrafficRows(s.costReportAssets(p), s.effectiveFXRates(), loc, now)
	auth.WriteJSON(w, 200, 0, map[string]any{"items": rows}, "ok")
}

func (s *Server) handleCostWaste(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	loc, now := crLocation(r), time.Now()
	rules := s.costReportRules()
	findings, saving, median := crEvaluateWaste(s.costReportAssets(p), s.effectiveFXRates(), rules, loc, now)
	if findings == nil {
		findings = []crFinding{}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"items": findings, "total_saving_cny": saving, "median_cny_per_tb": median, "rules": rules,
	}, "ok")
}

func (s *Server) handleCostGetRules(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, map[string]any{
		"rules": s.costReportRules(), "defaults": crDefaultRules(), "all_rules": crAllRules,
	}, "ok")
}

func (s *Server) handleCostPutRules(w http.ResponseWriter, r *http.Request) {
	var in crRules
	if err := decodeBody(r, &in); err != nil {
		crBadRequest(w, err.Error())
		return
	}
	clean := crSanitizeRules(in)
	b, _ := json.Marshal(clean)
	if err := s.st.SetSetting(costRulesSettingKey, string(b), false); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"rules": clean}, "ok")
}
