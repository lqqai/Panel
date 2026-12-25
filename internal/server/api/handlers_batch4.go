package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/dbclient"
	"panel/internal/agentcore/disk"
	"panel/internal/agentcore/hostsys"
	"panel/internal/auth"
	"panel/internal/server/nodehub"
	"panel/internal/vault"
)

// ==================== PUBLIC STATUS PAGES ====================

var reStatusSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}$`)

type StatusPageItem struct {
	ID          string   `json:"id"`
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	MonitorIDs  []string `json:"monitor_ids"`
	NodeIDs     []string `json:"node_ids"`
	Enabled     bool     `json:"enabled"`
	ShowTargets bool     `json:"show_targets"`
	ShowNodes   bool     `json:"show_nodes"`
	ShowLatency bool     `json:"show_latency"`
	CreatedAt   int64    `json:"created_at"`
	UpdatedAt   int64    `json:"updated_at"`
}

// PublicLatencyTarget holds sanitized latency history for one probe target on a node.
type PublicLatencyTarget struct {
	Name       string    `json:"name"`
	LatestMs   float64   `json:"latest_ms"`
	AvgMs      float64   `json:"avg_ms"`
	LossPct    float64   `json:"loss_pct"`
	Points     []float64 `json:"points"`
	SVGPath    string    `json:"-"`
	ColorClass string    `json:"-"`
}

type PublicCheckTick struct {
	Status    string `json:"status"`
	LatencyMs int    `json:"latency_ms"`
	CheckedAt int64  `json:"checked_at"`
}

type PublicMonitorView struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	MonitorType   string            `json:"monitor_type"`
	Target        string            `json:"target,omitempty"`
	LastStatus    string            `json:"last_status"`
	LastLatencyMs int               `json:"last_latency_ms"`
	UptimePct     float64           `json:"uptime_pct"`
	LastCheckedAt int64             `json:"last_checked_at"`
	RecentChecks  []PublicCheckTick `json:"recent_checks,omitempty"`
}

// PublicNodeView exposes sanitized non-sensitive node probe telemetry.
// Never add PublicIP, billing price, expiration, SSH info, or secrets here.
type PublicNodeView struct {
	ID                string                `json:"id"`
	Name              string                `json:"name"`
	NodeGroup         string                `json:"node_group,omitempty"`
	Status            string                `json:"status"`
	CountryCode       string                `json:"country_code,omitempty"`
	CountryName       string                `json:"country_name,omitempty"`
	OS                string                `json:"os,omitempty"`
	Arch              string                `json:"arch,omitempty"`
	CPUPct            float64               `json:"cpu_pct"`
	MemPct            float64               `json:"mem_pct"`
	DiskPct           float64               `json:"disk_pct"`
	Load1             float64               `json:"load1"`
	NetRxBps          int64                 `json:"net_rx_bps"`
	NetTxBps          int64                 `json:"net_tx_bps"`
	TrafficUsedBytes  int64                 `json:"traffic_used_bytes"`
	TrafficLimitBytes int64                 `json:"traffic_limit_bytes"`
	TrafficUsedPct    float64               `json:"traffic_used_pct"`
	UptimeText        string                `json:"uptime_text,omitempty"`
	LatencyTargets    []PublicLatencyTarget `json:"latency_targets,omitempty"`
	NetRxText         string                `json:"-"`
	NetTxText         string                `json:"-"`
	TrafficText       string                `json:"-"`
}

type PublicStatusPayload struct {
	Slug          string              `json:"slug"`
	Title         string              `json:"title"`
	Description   string              `json:"description"`
	OverallStatus string              `json:"overall_status"` // operational | degraded | outage
	UpdatedAt     int64               `json:"updated_at"`
	ShowNodes     bool                `json:"show_nodes"`
	ShowLatency   bool                `json:"show_latency"`
	OnlineNodes   int                 `json:"online_nodes"`
	TotalNodes    int                 `json:"total_nodes"`
	TotalRxText   string              `json:"total_rx_text,omitempty"`
	TotalTxText   string              `json:"total_tx_text,omitempty"`
	UpMonitors    int                 `json:"up_monitors"`
	TotalMonitors int                 `json:"total_monitors"`
	Nodes         []PublicNodeView    `json:"nodes"`
	Monitors      []PublicMonitorView `json:"monitors"`
	Dark          bool                `json:"-"`
	ThemeQuery    string              `json:"-"`
	Lang          string              `json:"-"` // zh | en (public page language)
	GeneratedText string              `json:"-"`
}

func buildSVGSparklinePoints(pts []float64, w, h float64) string {
	if len(pts) < 2 {
		return ""
	}
	maxVal := 20.0
	for _, v := range pts {
		if v > maxVal {
			maxVal = v
		}
	}
	var sb strings.Builder
	for i, v := range pts {
		if v < 0 {
			v = 0
		}
		x := (float64(i) / float64(len(pts)-1)) * w
		y := h - (v/maxVal)*(h-4) - 2
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%.1f,%.1f", x, y)
	}
	return sb.String()
}

func (s *Server) recentNodeLatencyTargets(nodeID string) []PublicLatencyTarget {
	rows, err := s.st.DB.Query(`SELECT target_name, latency_ms, loss_pct FROM node_ping_points WHERE node_id=? ORDER BY id DESC LIMIT 120`, nodeID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	type rec struct {
		lat, loss float64
	}
	order := make([]string, 0, 4)
	grouped := make(map[string][]rec)
	for rows.Next() {
		var nm string
		var lat, loss float64
		if rows.Scan(&nm, &lat, &loss) == nil && nm != "" {
			if _, exists := grouped[nm]; !exists {
				order = append(order, nm)
			}
			if len(grouped[nm]) < 20 {
				grouped[nm] = append(grouped[nm], rec{lat: lat, loss: loss})
			}
		}
	}
	out := make([]PublicLatencyTarget, 0, len(order))
	for _, nm := range order {
		raw := grouped[nm]
		if len(raw) == 0 {
			continue
		}
		pts := make([]float64, len(raw))
		var sumLat, sumLoss float64
		var okCnt int
		for i := range raw {
			r := raw[len(raw)-1-i]
			pts[i] = math.Round(r.lat*10) / 10
			if r.lat > 0 {
				sumLat += r.lat
				okCnt++
			}
			sumLoss += r.loss
		}
		avg := 0.0
		if okCnt > 0 {
			avg = math.Round((sumLat/float64(okCnt))*10) / 10
		}
		latest := pts[len(pts)-1]
		lossAvg := math.Round((sumLoss/float64(len(raw)))*10) / 10
		cc := "lat-ok"
		if lossAvg >= 10 || latest >= 220 {
			cc = "lat-bad"
		} else if lossAvg >= 2 || latest >= 120 {
			cc = "lat-warn"
		}
		out = append(out, PublicLatencyTarget{
			Name:       nm,
			LatestMs:   latest,
			AvgMs:      avg,
			LossPct:    lossAvg,
			Points:     pts,
			SVGPath:    buildSVGSparklinePoints(pts, 110, 22),
			ColorClass: cc,
		})
	}
	return out
}

func fmtPublicBps(bps int64) string {
	if bps < 0 {
		bps = 0
	}
	v := float64(bps)
	switch {
	case v >= 1024*1024*1024:
		return fmt.Sprintf("%.1f GB/s", v/(1024*1024*1024))
	case v >= 1024*1024:
		return fmt.Sprintf("%.1f MB/s", v/(1024*1024))
	case v >= 1024:
		return fmt.Sprintf("%.1f KB/s", v/1024)
	default:
		return fmt.Sprintf("%d B/s", bps)
	}
}

func fmtPublicBytes(b int64) string {
	if b < 0 {
		b = 0
	}
	v := float64(b)
	switch {
	case v >= 1024*1024*1024*1024:
		return fmt.Sprintf("%.2f TiB", v/(1024*1024*1024*1024))
	case v >= 1024*1024*1024:
		return fmt.Sprintf("%.1f GiB", v/(1024*1024*1024))
	case v >= 1024*1024:
		return fmt.Sprintf("%.1f MiB", v/(1024*1024))
	case v >= 1024:
		return fmt.Sprintf("%.0f KiB", v/1024)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func (s *Server) handleListStatusPages(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, slug, title, description, monitor_ids_json, COALESCE(node_ids_json,'[]'), enabled, show_targets, COALESCE(show_nodes,1), COALESCE(show_latency,1), created_at, updated_at FROM status_pages ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]StatusPageItem, 0)
	for rows.Next() {
		var sp StatusPageItem
		var idsJSON, nidsJSON string
		var en, st, sn, sl int
		if rows.Scan(&sp.ID, &sp.Slug, &sp.Title, &sp.Description, &idsJSON, &nidsJSON, &en, &st, &sn, &sl, &sp.CreatedAt, &sp.UpdatedAt) != nil {
			continue
		}
		_ = json.Unmarshal([]byte(idsJSON), &sp.MonitorIDs)
		if sp.MonitorIDs == nil {
			sp.MonitorIDs = []string{}
		}
		_ = json.Unmarshal([]byte(nidsJSON), &sp.NodeIDs)
		if sp.NodeIDs == nil {
			sp.NodeIDs = []string{}
		}
		sp.Enabled = en != 0
		sp.ShowTargets = st != 0
		sp.ShowNodes = sn != 0
		sp.ShowLatency = sl != 0
		out = append(out, sp)
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveStatusPage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          string   `json:"id"`
		Slug        string   `json:"slug"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		MonitorIDs  []string `json:"monitor_ids"`
		NodeIDs     []string `json:"node_ids"`
		Enabled     bool     `json:"enabled"`
		ShowTargets bool     `json:"show_targets"`
		ShowNodes   *bool    `json:"show_nodes"`
		ShowLatency *bool    `json:"show_latency"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	req.Slug = strings.ToLower(strings.TrimSpace(req.Slug))
	req.Title = strings.TrimSpace(req.Title)
	if !reStatusSlug.MatchString(req.Slug) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid slug (lowercase alphanumeric and hyphens, 2-49 chars)")
		return
	}
	if req.Title == "" {
		auth.WriteJSON(w, 400, 40001, nil, "title is required")
		return
	}
	if req.MonitorIDs == nil {
		req.MonitorIDs = []string{}
	}
	if req.NodeIDs == nil {
		req.NodeIDs = []string{}
	}
	showNodes := true
	if req.ShowNodes != nil {
		showNodes = *req.ShowNodes
	}
	showLatency := true
	if req.ShowLatency != nil {
		showLatency = *req.ShowLatency
	}
	idsB, _ := json.Marshal(req.MonitorIDs)
	nidsB, _ := json.Marshal(req.NodeIDs)
	en, st, sn, sl := 0, 0, 0, 0
	if req.Enabled {
		en = 1
	}
	if req.ShowTargets {
		st = 1
	}
	if showNodes {
		sn = 1
	}
	if showLatency {
		sl = 1
	}
	now := time.Now().Unix()

	out := StatusPageItem{
		ID:          req.ID,
		Slug:        req.Slug,
		Title:       req.Title,
		Description: req.Description,
		MonitorIDs:  req.MonitorIDs,
		NodeIDs:     req.NodeIDs,
		Enabled:     req.Enabled,
		ShowTargets: req.ShowTargets,
		ShowNodes:   showNodes,
		ShowLatency: showLatency,
		UpdatedAt:   now,
	}
	if out.ID == "" {
		out.ID = "sp_" + vault.RandomHex(6)
		out.CreatedAt = now
		_, err := s.st.DB.Exec(
			`INSERT INTO status_pages(id, slug, title, description, monitor_ids_json, node_ids_json, enabled, show_targets, show_nodes, show_latency, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			out.ID, out.Slug, out.Title, out.Description, string(idsB), string(nidsB), en, st, sn, sl, now, now,
		)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, out, "ok")
		return
	}

	res, err := s.st.DB.Exec(
		`UPDATE status_pages SET slug=?, title=?, description=?, monitor_ids_json=?, node_ids_json=?, enabled=?, show_targets=?, show_nodes=?, show_latency=?, updated_at=? WHERE id=?`,
		out.Slug, out.Title, out.Description, string(idsB), string(nidsB), en, st, sn, sl, now, out.ID,
	)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		auth.WriteJSON(w, 404, 40404, nil, "status page not found")
		return
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleDeleteStatusPage(w http.ResponseWriter, r *http.Request) {
	if _, err := s.st.DB.Exec(`DELETE FROM status_pages WHERE id=?`, r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) recentMonitorTicks(monitorID string, limit int) []PublicCheckTick {
	if limit <= 0 {
		limit = 24
	}
	rows, err := s.st.DB.Query(
		`SELECT status, latency_ms, checked_at FROM monitor_checks WHERE monitor_id=? ORDER BY id DESC LIMIT ?`,
		monitorID, limit,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	rev := make([]PublicCheckTick, 0, limit)
	for rows.Next() {
		var tk PublicCheckTick
		if rows.Scan(&tk.Status, &tk.LatencyMs, &tk.CheckedAt) == nil {
			rev = append(rev, tk)
		}
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func (s *Server) buildPublicStatusPayload(slug string) (PublicStatusPayload, bool) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	var sp StatusPageItem
	var idsJSON, nidsJSON string
	var en, st, sn, sl int
	err := s.st.DB.QueryRow(
		`SELECT id, slug, title, description, monitor_ids_json, COALESCE(node_ids_json,'[]'), enabled, show_targets, COALESCE(show_nodes,1), COALESCE(show_latency,1), created_at, updated_at FROM status_pages WHERE slug=? AND enabled=1`,
		slug,
	).Scan(&sp.ID, &sp.Slug, &sp.Title, &sp.Description, &idsJSON, &nidsJSON, &en, &st, &sn, &sl, &sp.CreatedAt, &sp.UpdatedAt)
	if err != nil {
		return PublicStatusPayload{}, false
	}
	_ = json.Unmarshal([]byte(idsJSON), &sp.MonitorIDs)
	_ = json.Unmarshal([]byte(nidsJSON), &sp.NodeIDs)
	showTargets := st != 0
	showNodes := sn != 0
	showLatency := sl != 0

	allMons, _ := s.monSvc.ListMonitors()
	monMap := make(map[string]int, len(allMons))
	for i, m := range allMons {
		monMap[m.ID] = i
	}

	selected := make([]PublicMonitorView, 0)
	upCount, downCount := 0, 0
	var maxChecked int64
	for _, mid := range sp.MonitorIDs {
		idx, ok := monMap[mid]
		if !ok {
			continue
		}
		m := allMons[idx]
		pct := 100.0
		if m.TotalChecks > 0 {
			pct = float64(m.SuccessChecks) * 100 / float64(m.TotalChecks)
		}
		v := PublicMonitorView{
			ID:            m.ID,
			Name:          m.Name,
			MonitorType:   m.MonitorType,
			LastStatus:    m.LastStatus,
			LastLatencyMs: m.LastLatencyMs,
			UptimePct:     float64(int(pct*10+0.5)) / 10,
			LastCheckedAt: m.LastCheckedAt,
			RecentChecks:  s.recentMonitorTicks(m.ID, 24),
		}
		if showTargets {
			v.Target = m.Target
		}
		if m.LastStatus == "down" {
			downCount++
		} else if m.LastStatus == "up" {
			upCount++
		}
		if m.LastCheckedAt > maxChecked {
			maxChecked = m.LastCheckedAt
		}
		selected = append(selected, v)
	}

	publicNodes := make([]PublicNodeView, 0)
	onlineNodes, offlineNodes := 0, 0
	var totalRxBps, totalTxBps int64
	if showNodes && s.hub != nil {
		allNodes, _ := s.hub.ListNodes()
		statsMap := make(map[string]nodehub.NodeMetricSnapshot)
		for _, nst := range s.hub.NodeStats() {
			statsMap[nst.NodeID] = nst
		}
		allowNode := make(map[string]bool, len(sp.NodeIDs))
		for _, nid := range sp.NodeIDs {
			if nid = strings.TrimSpace(nid); nid != "" {
				allowNode[nid] = true
			}
		}
		localOv := s.mc.Overview()
		for _, n := range allNodes {
			if len(allowNode) > 0 && !allowNode[n.ID] {
				continue
			}
			cc, cn := s.lookupNodeGeo(n.PublicIP)
			status := n.Status
			if n.IsLocal {
				status = "online"
			} else if status == "" {
				status = "offline"
			}
			pv := PublicNodeView{
				ID:          n.ID,
				Name:        n.Name,
				NodeGroup:   n.NodeGroup,
				Status:      status,
				CountryCode: cc,
				CountryName: cn,
				OS:          n.OS,
				Arch:        n.Arch,
			}
			if n.IsLocal {
				pv.OS = localOv.OS
				pv.Arch = localOv.Arch
				pv.CPUPct = math.Round(localOv.Latest.CPUPct*10) / 10
				pv.MemPct = math.Round(localOv.Latest.MemPct*10) / 10
				pv.DiskPct = math.Round(localOv.DiskPct*10) / 10
				pv.Load1 = math.Round(localOv.Latest.Load1*100) / 100
				pv.NetRxBps = int64(localOv.Latest.NetRxBps)
				pv.NetTxBps = int64(localOv.Latest.NetTxBps)
				pv.UptimeText = localOv.UptimeText
				if s.trf != nil {
					ts := s.trf.Summary()
					pv.TrafficUsedBytes = ts.CountedBytes
					pv.TrafficLimitBytes = ts.LimitBytes
					pv.TrafficUsedPct = math.Round(ts.UsedPct*10) / 10
				}
			} else {
				nst, hasStat := statsMap[n.ID]
				if hasStat {
					pv.CPUPct = math.Round(nst.CPUPct*10) / 10
					pv.MemPct = math.Round(nst.MemPct*10) / 10
					pv.DiskPct = math.Round(nst.DiskPct*10) / 10
					pv.Load1 = math.Round(nst.Load1*100) / 100
					pv.NetRxBps = nst.NetRxBps
					pv.NetTxBps = nst.NetTxBps
				}
				pv.TrafficUsedBytes, pv.TrafficLimitBytes, pv.TrafficUsedPct = resolveRemoteNodeTrafficQuota(n, nst, hasStat)
			}
			if n.IsLocal && pv.TrafficLimitBytes <= 0 && n.TrafficLimitGB > 0 {
				pv.TrafficLimitBytes = int64(math.Round(n.TrafficLimitGB * 1024 * 1024 * 1024))
			}
			if n.IsLocal && pv.TrafficLimitBytes > 0 && pv.TrafficUsedPct <= 0 {
				pv.TrafficUsedPct = math.Round((float64(pv.TrafficUsedBytes)/float64(pv.TrafficLimitBytes))*1000) / 10
			}
			pv.NetRxText = fmtPublicBps(pv.NetRxBps)
			pv.NetTxText = fmtPublicBps(pv.NetTxBps)
			if pv.TrafficLimitBytes > 0 {
				pv.TrafficText = fmt.Sprintf("%s / %s", fmtPublicBytes(pv.TrafficUsedBytes), fmtPublicBytes(pv.TrafficLimitBytes))
			} else if pv.TrafficUsedBytes > 0 {
				pv.TrafficText = fmt.Sprintf("%s / ∞", fmtPublicBytes(pv.TrafficUsedBytes))
			}
			if status == "online" {
				onlineNodes++
				totalRxBps += pv.NetRxBps
				totalTxBps += pv.NetTxBps
			} else {
				offlineNodes++
			}
			if showLatency {
				pv.LatencyTargets = s.recentNodeLatencyTargets(n.ID)
			}
			publicNodes = append(publicNodes, pv)
		}
	}

	overall := "operational"
	totalItems := len(selected) + len(publicNodes)
	badItems := downCount + offlineNodes
	if totalItems > 0 && badItems == totalItems {
		overall = "outage"
	} else if badItems > 0 {
		overall = "degraded"
	}
	if maxChecked == 0 {
		maxChecked = time.Now().Unix()
	}
	return PublicStatusPayload{
		Slug:          sp.Slug,
		Title:         sp.Title,
		Description:   sp.Description,
		OverallStatus: overall,
		UpdatedAt:     maxChecked,
		ShowNodes:     showNodes,
		ShowLatency:   showLatency,
		OnlineNodes:   onlineNodes,
		TotalNodes:    len(publicNodes),
		TotalRxText:   fmtPublicBps(totalRxBps),
		TotalTxText:   fmtPublicBps(totalTxBps),
		UpMonitors:    upCount,
		TotalMonitors: len(selected),
		Nodes:         publicNodes,
		Monitors:      selected,
		GeneratedText: time.Unix(maxChecked, 0).UTC().Format("2006-01-02 15:04:05 UTC"),
	}, true
}

func (s *Server) handlePublicStatusJSON(w http.ResponseWriter, r *http.Request) {
	payload, ok := s.buildPublicStatusPayload(r.PathValue("slug"))
	if !ok {
		auth.WriteJSON(w, 404, 40404, nil, "status page not found")
		return
	}
	auth.WriteJSON(w, 200, 0, payload, "ok")
}

func barColorClass(pct float64) string {
	switch {
	case pct >= 90:
		return "fill-bad"
	case pct >= 75:
		return "fill-warn"
	default:
		return "fill-ok"
	}
}

func clampBarPct(pct float64) float64 {
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

var publicStatusHTMLTmpl = template.Must(template.New("status").Funcs(template.FuncMap{
	"barClass":       barColorClass,
	"clampPct":       clampBarPct,
	"upper":          strings.ToUpper,
	"t":              statusT,
	"otherLangLabel": statusOtherLangLabel,
}).Parse(`<!doctype html>
<html lang="{{if eq .Lang "zh"}}zh-CN{{else}}en{{end}}"{{if .ThemeQuery}} data-theme="{{.ThemeQuery}}"{{end}}>
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <meta http-equiv="refresh" content="30" />
  <title>{{.Title}} - {{t .Lang "Status"}}</title>
  <style>
    :root {
      --bg: #f5f5f7;
      --card: #ffffff;
      --card-2: #f1f1f4;
      --border: rgba(15, 23, 42, 0.08);
      --text: #0b0b0c;
      --muted: #52525b;
      --subtle: #71717a;
      --track: rgba(15, 23, 42, 0.08);
      --ok: #10b981;
      --ok-soft: rgba(16, 185, 129, 0.12);
      --warn: #f59e0b;
      --warn-soft: rgba(245, 158, 11, 0.12);
      --bad: #ef4444;
      --bad-soft: rgba(239, 68, 68, 0.12);
    }
    @media (prefers-color-scheme: dark) {
      :root {
        --bg: #0c0c0d;
        --card: #151517;
        --card-2: #1f1f22;
        --border: rgba(255, 255, 255, 0.07);
        --text: #f4f4f5;
        --muted: #a1a1aa;
        --subtle: #71717a;
        --track: rgba(255, 255, 255, 0.09);
      }
    }
    html[data-theme="dark"] {
      --bg: #0c0c0d;
      --card: #151517;
      --card-2: #1f1f22;
      --border: rgba(255, 255, 255, 0.07);
      --text: #f4f4f5;
      --muted: #a1a1aa;
      --subtle: #71717a;
      --track: rgba(255, 255, 255, 0.09);
    }
    html[data-theme="light"] {
      --bg: #f5f5f7;
      --card: #ffffff;
      --card-2: #f1f1f4;
      --border: rgba(15, 23, 42, 0.08);
      --text: #0b0b0c;
      --muted: #52525b;
      --subtle: #71717a;
      --track: rgba(15, 23, 42, 0.08);
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: "Inter", "MiSans", "PingFang SC", "HarmonyOS Sans SC", "Noto Sans SC", system-ui, -apple-system, sans-serif;
      background: var(--bg);
      color: var(--text);
      padding: 28px 16px 40px;
      line-height: 1.45;
      -webkit-font-smoothing: antialiased;
    }
    .wrap { max-width: 1120px; margin: 0 auto; }
    .mono { font-family: ui-monospace, SFMono-Regular, "JetBrains Mono", Menlo, monospace; font-variant-numeric: tabular-nums; }
    .hero {
      border: 1px solid var(--border);
      background: var(--card);
      border-radius: 18px;
      padding: 20px 24px;
      margin-bottom: 16px;
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 16px;
      flex-wrap: wrap;
    }
    .title-row { display: flex; align-items: center; gap: 10px; }
    h1 { margin: 0; font-size: 20px; font-weight: 600; letter-spacing: -0.02em; }
    .desc { margin: 4px 0 0; font-size: 13px; color: var(--muted); }
    .hero-right { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
    .kpi-strip {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
      gap: 12px;
      margin-bottom: 20px;
    }
    .kpi-card {
      border: 1px solid var(--border);
      background: var(--card);
      border-radius: 14px;
      padding: 14px 16px;
    }
    .kpi-label { font-size: 11.5px; color: var(--subtle); margin-bottom: 4px; }
    .kpi-val { font-size: 20px; font-weight: 600; font-variant-numeric: tabular-nums; letter-spacing: -0.02em; }
    .lat-box {
      border-top: 1px solid var(--border);
      padding-top: 8px;
      display: flex;
      flex-direction: column;
      gap: 6px;
    }
    .lat-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 11px; }
    .lat-name { color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 72px; }
    .lat-svg { width: 110px; height: 22px; flex-shrink: 0; }
    .lat-ok polyline { stroke: var(--ok); }
    .lat-warn polyline { stroke: var(--warn); }
    .lat-bad polyline { stroke: var(--bad); }
    .lat-ms { font-variant-numeric: tabular-nums; color: var(--text); text-align: right; min-width: 52px; }
    .kpis { display: flex; gap: 8px; flex-wrap: wrap; }
    .kpi {
      font-family: ui-monospace, SFMono-Regular, monospace;
      font-size: 11px;
      color: var(--muted);
      background: var(--card-2);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 5px 10px;
    }
    .kpi b { color: var(--text); font-weight: 600; }
    .badge {
      display: inline-flex;
      align-items: center;
      gap: 7px;
      font-family: ui-monospace, SFMono-Regular, monospace;
      font-size: 11px;
      font-weight: 600;
      padding: 5px 11px;
      border-radius: 999px;
      text-transform: uppercase;
      border: 1px solid transparent;
    }
    .badge.operational { color: var(--ok); background: var(--ok-soft); border-color: rgba(16,185,129,0.28); }
    .badge.degraded { color: var(--warn); background: var(--warn-soft); border-color: rgba(245,158,11,0.28); }
    .badge.outage { color: var(--bad); background: var(--bad-soft); border-color: rgba(239,68,68,0.28); }
    .dot { width: 8px; height: 8px; border-radius: 999px; display: inline-block; flex-shrink: 0; }
    .dot.ok { background: var(--ok); box-shadow: 0 0 0 3px var(--ok-soft); }
    .dot.warn { background: var(--warn); box-shadow: 0 0 0 3px var(--warn-soft); }
    .dot.bad { background: var(--bad); box-shadow: 0 0 0 3px var(--bad-soft); }
    .dot.muted { background: var(--muted); }
    .theme-btn {
      border: 1px solid var(--border);
      background: var(--card-2);
      color: var(--text);
      border-radius: 10px;
      padding: 5px 10px;
      font-size: 11px;
      cursor: pointer;
      font-family: ui-monospace, SFMono-Regular, monospace;
      text-decoration: none;
    }
    .theme-btn:hover { border-color: var(--muted); }
    .sec-title {
      font-size: 12px;
      font-weight: 600;
      color: var(--muted);
      text-transform: uppercase;
      letter-spacing: 0.04em;
      margin: 18px 2px 10px;
      display: flex;
      justify-content: space-between;
      align-items: center;
    }
    .grid {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(290px, 1fr));
      gap: 12px;
    }
    .node-card {
      border: 1px solid var(--border);
      background: var(--card);
      border-radius: 14px;
      padding: 15px 16px;
      display: flex;
      flex-direction: column;
      gap: 10px;
    }
    .node-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 8px; }
    .node-name { display: flex; align-items: center; gap: 8px; font-size: 14px; font-weight: 600; min-width: 0; }
    .node-name span.nm { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .chip {
      font-family: ui-monospace, SFMono-Regular, monospace;
      font-size: 10px;
      padding: 2px 7px;
      border-radius: 6px;
      background: var(--card-2);
      border: 1px solid var(--border);
      color: var(--muted);
      white-space: nowrap;
    }
    .node-meta {
      display: flex;
      justify-content: space-between;
      gap: 8px;
      font-size: 11px;
      color: var(--muted);
      font-family: ui-monospace, SFMono-Regular, monospace;
      flex-wrap: wrap;
    }
    .bars { display: flex; flex-direction: column; gap: 7px; }
    .bar-row { display: grid; grid-template-columns: 38px 1fr 44px; align-items: center; gap: 8px; font-size: 11px; font-family: ui-monospace, SFMono-Regular, monospace; }
    .bar-row .lbl { color: var(--muted); }
    .bar-row .val { text-align: right; color: var(--text); }
    .track { height: 6px; background: var(--track); border-radius: 999px; overflow: hidden; }
    .fill { height: 100%; border-radius: 999px; transition: width 0.25s ease; }
    .fill-ok { background: var(--ok); }
    .fill-warn { background: var(--warn); }
    .fill-bad { background: var(--bad); }
    .traffic-box {
      border-top: 1px solid var(--border);
      padding-top: 8px;
      display: flex;
      flex-direction: column;
      gap: 5px;
      font-family: ui-monospace, SFMono-Regular, monospace;
      font-size: 11px;
    }
    .traffic-meta { display: flex; justify-content: space-between; color: var(--muted); }
    .list { border: 1px solid var(--border); background: var(--card); border-radius: 14px; overflow: hidden; }
    .row {
      padding: 14px 18px;
      border-bottom: 1px solid var(--border);
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 14px;
      font-size: 13px;
      flex-wrap: wrap;
    }
    .row:last-child { border-bottom: none; }
    .mon-left { display: flex; align-items: center; gap: 10px; min-width: 180px; flex: 1; }
    .mon-right { display: flex; align-items: center; gap: 16px; flex-wrap: wrap; }
    .ticks { display: flex; align-items: flex-end; gap: 2px; height: 22px; }
    .tick { width: 5px; height: 18px; border-radius: 2px; background: var(--track); }
    .tick.up { background: var(--ok); }
    .tick.down { background: var(--bad); height: 22px; }
    .mono { font-family: ui-monospace, SFMono-Regular, monospace; }
    .muted { color: var(--muted); font-size: 11px; }
    .foot { margin-top: 18px; font-size: 11px; color: var(--muted); display: flex; justify-content: space-between; flex-wrap: wrap; gap: 8px; }
    @media (max-width: 640px) {
      body { padding: 18px 12px 28px; }
      .hero { padding: 16px; }
      .mon-right { width: 100%; justify-content: space-between; }
    }
  </style>
</head>
<body>
  <div class="wrap">
    <div class="hero">
      <div>
        <div class="title-row">
          <span class="dot {{if eq .OverallStatus "operational"}}ok{{else if eq .OverallStatus "degraded"}}warn{{else}}bad{{end}}"></span>
          <h1>{{.Title}}</h1>
        </div>
        {{if .Description}}<p class="desc">{{.Description}}</p>{{end}}
      </div>
      <div class="hero-right">
        <div class="kpis">
          {{if .ShowNodes}}<span class="kpi">{{t .Lang "Nodes"}} <b>{{.OnlineNodes}}/{{.TotalNodes}}</b></span>{{end}}
          <span class="kpi">{{t .Lang "Monitors"}} <b>{{.UpMonitors}}/{{.TotalMonitors}}</b></span>
        </div>
        <div class="badge {{.OverallStatus}}">{{t .Lang .OverallStatus}}</div>
        <a class="theme-btn" href="?theme={{if .Dark}}light{{else}}dark{{end}}&lang={{.Lang}}">{{if .Dark}}{{t .Lang "Light"}}{{else}}{{t .Lang "Dark"}}{{end}}</a>
        <a class="theme-btn" href="?lang={{if eq .Lang "zh"}}en{{else}}zh{{end}}{{if .ThemeQuery}}&theme={{.ThemeQuery}}{{end}}">{{otherLangLabel .Lang}}</a>
      </div>
    </div>

    {{if and .ShowNodes (gt (len .Nodes) 0)}}
    <div class="kpi-strip">
      <div class="kpi-card">
        <div class="kpi-label">{{t .Lang "Nodes Online"}}</div>
        <div class="kpi-val mono">{{.OnlineNodes}} / {{.TotalNodes}}</div>
      </div>
      <div class="kpi-card">
        <div class="kpi-label">{{t .Lang "Cluster Bandwidth (RX)"}}</div>
        <div class="kpi-val mono">{{.TotalRxText}}</div>
      </div>
      <div class="kpi-card">
        <div class="kpi-label">{{t .Lang "Cluster Bandwidth (TX)"}}</div>
        <div class="kpi-val mono">{{.TotalTxText}}</div>
      </div>
      <div class="kpi-card">
        <div class="kpi-label">{{t .Lang "Service Monitors"}}</div>
        <div class="kpi-val mono">{{.UpMonitors}} / {{.TotalMonitors}}</div>
      </div>
    </div>
    <div class="sec-title">
      <span>{{t .Lang "Node Probes"}}</span>
      <span class="mono">{{.OnlineNodes}} / {{.TotalNodes}} {{t .Lang "Online"}}</span>
    </div>
    <div class="grid">
      {{range .Nodes}}
      <div class="node-card">
        <div class="node-head">
          <div class="node-name">
            <span class="dot {{if eq .Status "online"}}ok{{else}}bad{{end}}"></span>
            <span class="nm">{{.Name}}</span>
          </div>
          <div style="display:flex;gap:4px;align-items:center">
            {{if .CountryCode}}<span class="chip">{{upper .CountryCode}}</span>{{end}}
            {{if .NodeGroup}}<span class="chip">{{.NodeGroup}}</span>{{end}}
          </div>
        </div>
        <div class="node-meta">
          <span>{{if .OS}}{{.OS}}{{else}}linux{{end}}{{if .Arch}} · {{.Arch}}{{end}}</span>
          <span>{{if .UptimeText}}{{t $.Lang "up"}} {{.UptimeText}}{{else}}{{t $.Lang "load"}} {{printf "%.2f" .Load1}}{{end}}</span>
        </div>
        <div class="bars">
          <div class="bar-row">
            <span class="lbl">CPU</span>
            <div class="track"><div class="fill {{barClass .CPUPct}}" style="width:{{printf "%.1f" (clampPct .CPUPct)}}%"></div></div>
            <span class="val">{{printf "%.1f" .CPUPct}}%</span>
          </div>
          <div class="bar-row">
            <span class="lbl">RAM</span>
            <div class="track"><div class="fill {{barClass .MemPct}}" style="width:{{printf "%.1f" (clampPct .MemPct)}}%"></div></div>
            <span class="val">{{printf "%.1f" .MemPct}}%</span>
          </div>
          <div class="bar-row">
            <span class="lbl">DISK</span>
            <div class="track"><div class="fill {{barClass .DiskPct}}" style="width:{{printf "%.1f" (clampPct .DiskPct)}}%"></div></div>
            <span class="val">{{printf "%.1f" .DiskPct}}%</span>
          </div>
        </div>
        <div class="node-meta">
          <span>↓ {{.NetRxText}}</span>
          <span>↑ {{.NetTxText}}</span>
        </div>
        {{if or (gt .TrafficLimitBytes 0) (gt .TrafficUsedBytes 0)}}
        <div class="traffic-box">
          <div class="traffic-meta">
            <span>{{t $.Lang "Monthly Traffic"}}</span>
            <span>{{.TrafficText}}{{if gt .TrafficLimitBytes 0}} ({{printf "%.1f" .TrafficUsedPct}}%){{end}}</span>
          </div>
          {{if gt .TrafficLimitBytes 0}}<div class="track"><div class="fill {{barClass .TrafficUsedPct}}" style="width:{{printf "%.1f" (clampPct .TrafficUsedPct)}}%"></div></div>{{end}}
        </div>
        {{end}}
        {{if gt (len .LatencyTargets) 0}}
        <div class="lat-box">
          {{range .LatencyTargets}}
          <div class="lat-row">
            <span class="lat-name">{{.Name}}</span>
            {{if .SVGPath}}
            <svg class="lat-svg {{.ColorClass}}" viewBox="0 0 110 22" preserveAspectRatio="none">
              <polyline fill="none" stroke-width="1.5" stroke-linejoin="round" stroke-linecap="round" points="{{.SVGPath}}" />
            </svg>
            {{end}}
            <span class="lat-ms mono">{{printf "%.0f" .LatestMs}}ms</span>
          </div>
          {{end}}
        </div>
        {{end}}
      </div>
      {{end}}
    </div>
    {{end}}

    <div class="sec-title">
      <span>{{t .Lang "Service Monitors"}}</span>
      <span class="mono">{{.UpMonitors}} / {{.TotalMonitors}} {{t .Lang "Up"}}</span>
    </div>
    <div class="list">
      {{range .Monitors}}
      <div class="row">
        <div class="mon-left">
          <span class="dot {{if eq .LastStatus "up"}}ok{{else if eq .LastStatus "down"}}bad{{else}}muted{{end}}"></span>
          <div>
            <div style="font-weight:600">{{.Name}}</div>
            <div class="muted mono">{{upper .MonitorType}}{{if .Target}} · {{.Target}}{{end}}</div>
          </div>
        </div>
        <div class="mon-right">
          {{if gt (len .RecentChecks) 0}}
          <div class="ticks" aria-label="{{t $.Lang "Recent checks"}}">
            {{range .RecentChecks}}
            <span class="tick {{if eq .Status "up"}}up{{else if eq .Status "down"}}down{{end}}" title="{{.Status}} · {{.LatencyMs}}ms"></span>
            {{end}}
          </div>
          {{end}}
          <div class="mono" style="text-align:right;min-width:98px">
            <div>{{upper .LastStatus}} · {{.LastLatencyMs}}ms</div>
            <div class="muted">{{printf "%.1f" .UptimePct}}% {{t $.Lang "uptime"}}</div>
          </div>
        </div>
      </div>
      {{else}}
      <div class="row muted">{{t $.Lang "No monitors configured"}}</div>
      {{end}}
    </div>

    <div class="foot mono">
      <span>{{t .Lang "Powered by Panel"}} · {{t .Lang "Auto-refresh 30s"}}</span>
      <span>{{t .Lang "Updated"}} {{.GeneratedText}}</span>
    </div>
  </div>
</body>
</html>`))

func (s *Server) handlePublicStatusHTML(w http.ResponseWriter, r *http.Request) {
	payload, ok := s.buildPublicStatusPayload(r.PathValue("slug"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	tq := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("theme")))
	if tq == "dark" || tq == "light" {
		payload.ThemeQuery = tq
		payload.Dark = tq == "dark"
	}
	payload.Lang = resolveStatusLang(w, r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Language", map[string]string{"zh": "zh-CN", "en": "en"}[payload.Lang])
	w.Header().Add("Vary", "Accept-Language, Cookie")
	w.WriteHeader(http.StatusOK)
	_ = publicStatusHTMLTmpl.Execute(w, payload)
}

// ==================== NETWORK TABLES (ROUTES / NEIGHBORS / CONNS) ====================

func (s *Server) handleNetworkTables(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res := hostsys.NetworkTables(q.Get("proto"), q.Get("state"), q.Get("q"))
	auth.WriteJSON(w, 200, 0, res, "ok")
}

// ==================== DISK FSTAB ====================

func (s *Server) handleDiskListFstab(w http.ResponseWriter, r *http.Request) {
	ov, err := disk.ListFstab(s.st)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, ov, "ok")
}

func (s *Server) handleDiskAddFstab(w http.ResponseWriter, r *http.Request) {
	var entry disk.FstabEntry
	if err := decodeBody(r, &entry); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, actorName := s.actor(r)
	if err := disk.AddFstabEntry(s.st, entry, actorName); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDiskDeleteFstab(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	lineNo, err := strconv.Atoi(r.PathValue("lineNo"))
	if err != nil || lineNo <= 0 {
		auth.WriteJSON(w, 400, 40001, nil, "invalid line number")
		return
	}
	_, actorName := s.actor(r)
	if err := disk.DeleteFstabEntry(s.st, lineNo, actorName); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDiskVerifyFstab(w http.ResponseWriter, r *http.Request) {
	out, err := disk.VerifyFstab(s.st)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleDiskMountAllFstab(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	out, err := disk.MountAll(s.st)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

// ==================== DATABASE SQL CONSOLE & SQLITE ====================

func stripSQLCommentsAndStrings(q string) (string, bool) {
	var b strings.Builder
	b.Grow(len(q))
	n := len(q)
	for i := 0; i < n; {
		c := q[i]
		if c == '-' && i+1 < n && q[i+1] == '-' {
			i += 2
			for i < n && q[i] != '\n' {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		if c == '#' {
			i++
			for i < n && q[i] != '\n' {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		if c == '/' && i+1 < n && q[i+1] == '*' {
			i += 2
			closed := false
			for i+1 < n {
				if q[i] == '*' && q[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			if !closed {
				return "", false
			}
			b.WriteByte(' ')
			continue
		}
		if c == '\'' || c == '"' || c == '`' {
			quote := c
			i++
			closed := false
			for i < n {
				if q[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if q[i] == quote {
					if i+1 < n && q[i+1] == quote {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return "", false
			}
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(c)
		i++
	}
	return strings.TrimSpace(b.String()), true
}

func isReadOnlySQL(q string) bool {
	clean, ok := stripSQLCommentsAndStrings(q)
	if !ok {
		return false
	}
	clean = strings.TrimSpace(strings.TrimSuffix(clean, ";"))
	if clean == "" {
		return true
	}
	// Reject stacked/multi-statement queries such as `SELECT 1; DROP TABLE users`
	if strings.ContainsRune(clean, ';') {
		return false
	}
	fields := strings.Fields(strings.ToUpper(clean))
	if len(fields) == 0 {
		return true
	}
	switch fields[0] {
	case "SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "PRAGMA":
		return true
	case "WITH":
		for _, tok := range fields[1:] {
			switch strings.Trim(tok, "(),") {
			case "INSERT", "UPDATE", "DELETE", "DROP", "ALTER", "CREATE", "TRUNCATE", "GRANT", "REVOKE", "COPY", "CALL", "DO", "REPLACE", "MERGE":
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (s *Server) handleDBExecSQL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Database string `json:"database"`
		Query    string `json:"query"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if !isReadOnlySQL(req.Query) {
		if !auth.RequireConfirm(w, r) {
			return
		}
	}
	out, dur, err := s.dbm.ExecSQL(r.PathValue("id"), req.Database, req.Query)
	if err != nil && out == "" {
		status := 400
		if err == sql.ErrNoRows {
			status = 404
		}
		auth.WriteJSON(w, status, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"output":      out,
		"duration_ms": dur,
		"error":       errorString(err),
	}, "ok")
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *Server) handleSQLiteInspect(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
	res, err := s.dbm.SQLiteInspect(q.Get("path"), q.Get("table"), limit)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleSQLiteQuery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path     string `json:"path"`
		Query    string `json:"query"`
		ReadOnly bool   `json:"read_only"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if !req.ReadOnly {
		if !auth.RequireConfirm(w, r) {
			return
		}
	}
	res, err := s.dbm.SQLiteQuery(req.Path, req.Query, req.ReadOnly)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleDBGetConfig(w http.ResponseWriter, r *http.Request) {
	res, err := s.dbm.GetServerConfig(r.PathValue("id"))
	if err != nil {
		status := 400
		if err == sql.ErrNoRows {
			status = 404
		}
		auth.WriteJSON(w, status, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleDBUpdateConfig(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req dbclient.DBConfigUpdateReq
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	res, err := s.dbm.UpdateServerConfig(r.PathValue("id"), req)
	if err != nil {
		status := 400
		if err == sql.ErrNoRows {
			status = 404
		}
		auth.WriteJSON(w, status, 40001, nil, err.Error())
		return
	}
	if req.AutoFirewall && res.Server.Port > 0 {
		if _, fwOn, rules, ferr := s.prov.FirewallStatus(); ferr == nil && fwOn {
			note := "panel-db-" + res.Server.Engine
			portStr := strconv.Itoa(res.Server.Port)
			if res.Config.BindAddr == "0.0.0.0" {
				_ = s.prov.FirewallAddRule("ACCEPT", "TCP", portStr, "0.0.0.0/0", note)
			} else if res.Config.BindAddr == "127.0.0.1" {
				for _, rl := range rules {
					if rl.Port == portStr && rl.Note == note {
						_ = s.prov.FirewallDeleteRule(rl.ID)
					}
				}
			}
		}
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleDBEnv(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, dbclient.DetectHostOS(), "ok")
}
