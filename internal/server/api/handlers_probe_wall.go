package api

import (
	"encoding/json"
	"html/template"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/nodehub"
)

const probeWallSettingKey = "probe_wall_config_json"

// ProbeWallConfig controls the standalone login-free multi-VPS public probe wall (/probe).
type ProbeWallConfig struct {
	Enabled      bool     `json:"enabled"`
	AllowEmbed   bool     `json:"allow_embed"`
	Title        string   `json:"title"`
	Subtitle     string   `json:"subtitle"`
	Announcement string   `json:"announcement"`
	Theme        string   `json:"theme"` // auto | light | dark
	HideOffline  bool     `json:"hide_offline"`
	ShowLatency  bool     `json:"show_latency"`
	ShowTraffic  bool     `json:"show_traffic"`
	ShowSpecs    bool     `json:"show_specs"`
	NodeIDs      []string `json:"node_ids"`
	RefreshSec   int      `json:"refresh_sec"`
	Footer       string   `json:"footer"`
}

func defaultProbeWallConfig() ProbeWallConfig {
	return ProbeWallConfig{
		Enabled:     true,
		AllowEmbed:  true,
		Title:       "Panel Probe",
		Subtitle:    "Real-time Multi-VPS Telemetry",
		Theme:       "auto",
		ShowLatency: true,
		ShowTraffic: true,
		ShowSpecs:   true,
		RefreshSec:  5,
		Footer:      "Powered by Panel",
	}
}

func (s *Server) loadProbeWallConfig() ProbeWallConfig {
	cfg := defaultProbeWallConfig()
	if s == nil || s.st == nil {
		return cfg
	}
	raw := strings.TrimSpace(s.st.GetSetting(probeWallSettingKey))
	if raw == "" {
		return cfg
	}
	_ = json.Unmarshal([]byte(raw), &cfg)
	if strings.TrimSpace(cfg.Title) == "" {
		cfg.Title = "Panel Probe"
	}
	if cfg.RefreshSec < 3 {
		cfg.RefreshSec = 5
	}
	if cfg.RefreshSec > 60 {
		cfg.RefreshSec = 60
	}
	if cfg.Theme != "light" && cfg.Theme != "dark" && cfg.Theme != "auto" {
		cfg.Theme = "auto"
	}
	return cfg
}

func (s *Server) handleGetProbeWallConfig(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, s.loadProbeWallConfig(), "ok")
}

func (s *Server) handlePutProbeWallConfig(w http.ResponseWriter, r *http.Request) {
	var cfg ProbeWallConfig
	if err := decodeBody(r, &cfg); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if strings.TrimSpace(cfg.Title) == "" {
		cfg.Title = "Panel Probe"
	}
	if cfg.RefreshSec < 3 {
		cfg.RefreshSec = 5
	}
	if cfg.RefreshSec > 60 {
		cfg.RefreshSec = 60
	}
	if cfg.Theme != "light" && cfg.Theme != "dark" && cfg.Theme != "auto" {
		cfg.Theme = "auto"
	}
	b, _ := json.Marshal(cfg)
	if err := s.st.SetSetting(probeWallSettingKey, string(b), false); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "probe_wall", "update_config", cfg.Title, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, cfg, "ok")
}

type probeWallPayload struct {
	Title        string           `json:"title"`
	Subtitle     string           `json:"subtitle"`
	Announcement string           `json:"announcement,omitempty"`
	Theme        string           `json:"theme"`
	ShowLatency  bool             `json:"show_latency"`
	ShowTraffic  bool             `json:"show_traffic"`
	ShowSpecs    bool             `json:"show_specs"`
	RefreshSec   int              `json:"refresh_sec"`
	Footer       string           `json:"footer,omitempty"`
	UpdatedAt    int64            `json:"updated_at"`
	OnlineNodes  int              `json:"online_nodes"`
	OfflineNodes int              `json:"offline_nodes"`
	TotalNodes   int              `json:"total_nodes"`
	TotalRxBps   int64            `json:"total_rx_bps"`
	TotalTxBps   int64            `json:"total_tx_bps"`
	TotalRxText  string           `json:"total_rx_text"`
	TotalTxText  string           `json:"total_tx_text"`
	AvgLoad1     float64          `json:"avg_load1"`
	Groups       []string         `json:"groups"`
	Nodes        []PublicNodeView `json:"nodes"`
}

func (s *Server) buildProbeWallPayload(r *http.Request, groupFilter string) (probeWallPayload, bool) {
	cfg := s.loadProbeWallConfig()
	if !cfg.Enabled {
		return probeWallPayload{}, false
	}
	allowSet := map[string]bool{}
	for _, id := range cfg.NodeIDs {
		if t := strings.TrimSpace(id); t != "" {
			allowSet[t] = true
		}
	}
	groupSet := map[string]bool{}
	nodes := make([]PublicNodeView, 0)
	var online, offline int
	var sumRx, sumTx int64
	var sumLoad float64

	if s.hub != nil {
		allNodes, _ := s.hub.ListNodes()
		statsMap := make(map[string]nodehub.NodeMetricSnapshot)
		for _, nst := range s.hub.NodeStats() {
			statsMap[nst.NodeID] = nst
		}
		localOv := s.mc.Overview()
		for _, n := range allNodes {
			if len(allowSet) > 0 && !allowSet[n.ID] {
				continue
			}
			if n.NodeGroup != "" {
				groupSet[n.NodeGroup] = true
			}
			if groupFilter != "" && !strings.EqualFold(n.NodeGroup, groupFilter) {
				continue
			}
			isOnline := n.IsLocal || strings.EqualFold(n.Status, "online")
			if cfg.HideOffline && !isOnline {
				continue
			}
			fillLocalNodeIP(r, &n)
			cc, cn := s.lookupNodeGeo(n.PublicIP)
			pv := PublicNodeView{
				ID:          n.ID,
				Name:        n.Name,
				NodeGroup:   n.NodeGroup,
				Status:      "offline",
				CountryCode: cc,
				CountryName: cn,
			}
			if isOnline {
				pv.Status = "online"
			}
			if n.IsLocal {
				if cfg.ShowSpecs {
					pv.OS = localOv.OS
					pv.Arch = localOv.Arch
				}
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
				if cfg.ShowSpecs {
					pv.OS = n.OS
					pv.Arch = n.Arch
				}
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
			if cfg.ShowLatency {
				pv.LatencyTargets = s.recentNodeLatencyTargets(n.ID)
			}
			if isOnline {
				online++
				sumRx += pv.NetRxBps
				sumTx += pv.NetTxBps
				sumLoad += pv.Load1
			} else {
				offline++
			}
			nodes = append(nodes, pv)
		}
	}

	groups := make([]string, 0, len(groupSet))
	for g := range groupSet {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	avgLoad := 0.0
	if online > 0 {
		avgLoad = sumLoad / float64(online)
	}
	return probeWallPayload{
		Title:        cfg.Title,
		Subtitle:     cfg.Subtitle,
		Announcement: cfg.Announcement,
		Theme:        cfg.Theme,
		ShowLatency:  cfg.ShowLatency,
		ShowTraffic:  cfg.ShowTraffic,
		ShowSpecs:    cfg.ShowSpecs,
		RefreshSec:   cfg.RefreshSec,
		Footer:       cfg.Footer,
		UpdatedAt:    time.Now().Unix(),
		OnlineNodes:  online,
		OfflineNodes: offline,
		TotalNodes:   len(nodes),
		TotalRxBps:   sumRx,
		TotalTxBps:   sumTx,
		TotalRxText:  fmtPublicBps(sumRx),
		TotalTxText:  fmtPublicBps(sumTx),
		AvgLoad1:     avgLoad,
		Groups:       groups,
		Nodes:        nodes,
	}, true
}

func (s *Server) handlePublicProbeWallJSON(w http.ResponseWriter, r *http.Request) {
	groupFilter := strings.TrimSpace(r.URL.Query().Get("group"))
	payload, ok := s.buildProbeWallPayload(r, groupFilter)
	if !ok {
		auth.WriteJSON(w, http.StatusNotFound, 40404, nil, "probe wall is disabled")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	auth.WriteJSON(w, 200, 0, payload, "ok")
}

func (s *Server) handlePublicProbeWallJS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(probeWallJS))
}

func (s *Server) handlePublicProbeWallHTML(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadProbeWallConfig()
	if !cfg.Enabled {
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	embed := q.Get("embed") == "1" || q.Get("embed") == "true"
	if embed && cfg.AllowEmbed {
		w.Header().Del("X-Frame-Options")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors *")
	}
	theme := strings.ToLower(strings.TrimSpace(q.Get("theme")))
	if theme != "dark" && theme != "light" {
		theme = cfg.Theme
	}
	dark := theme == "dark"
	lang := "zh"
	if strings.EqualFold(q.Get("lang"), "en") {
		lang = "en"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = probeWallHTMLTmpl.Execute(w, map[string]any{
		"Title":    cfg.Title,
		"Subtitle": cfg.Subtitle,
		"Dark":     dark,
		"Embed":    embed,
		"Lang":     lang,
		"Group":    strings.TrimSpace(q.Get("group")),
		"Refresh":  cfg.RefreshSec,
	})
}

var probeWallHTMLTmpl = template.Must(template.New("probe").Parse(`<!doctype html>
<html lang="{{.Lang}}" data-theme="{{if .Dark}}dark{{else}}light{{end}}" data-embed="{{if .Embed}}1{{else}}0{{end}}" data-group="{{.Group}}" data-refresh="{{.Refresh}}">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>{{.Title}}</title>
<style>
:root{
  --bg:#f8fafc;--bg-grad:radial-gradient(ellipse 80% 50% at 50% -12%,rgba(37,99,235,.08),transparent 70%);
  --card:#ffffff;--surf:#f1f5f9;--surf-2:#e2e8f0;--bd:rgba(15,23,42,.08);--bd-strong:rgba(15,23,42,.14);
  --tx:#0f172a;--mu:#475569;--sub:#64748b;--accent:#2563eb;--accent-fg:#ffffff;
  --ok:#10b981;--ok-soft:rgba(16,185,129,.12);
  --bad:#ef4444;--bad-soft:rgba(239,68,68,.12);--warn:#d97706;--warn-soft:rgba(245,158,11,.13);
  --bar:#2563eb;--shadow:0 1px 2px rgba(15,23,42,.04),0 6px 20px rgba(15,23,42,.03);
  --shadow-hover:0 4px 12px rgba(37,99,235,.08),0 14px 32px rgba(15,23,42,.06);
}
html[data-theme="dark"]{
  --bg:#0b1120;--bg-grad:radial-gradient(ellipse 80% 50% at 50% -12%,rgba(59,130,246,.14),transparent 70%);
  --card:#111827;--surf:#1e293b;--surf-2:#273449;--bd:rgba(148,163,184,.12);--bd-strong:rgba(148,163,184,.22);
  --tx:#f8fafc;--mu:#94a3b8;--sub:#64748b;--accent:#3b82f6;--accent-fg:#ffffff;
  --ok:#34d399;--ok-soft:rgba(52,211,153,.14);
  --bad:#f87171;--bad-soft:rgba(248,113,113,.15);--warn:#fbbf24;--warn-soft:rgba(251,191,36,.14);
  --bar:#3b82f6;--shadow:0 1px 0 rgba(255,255,255,.04),0 8px 24px rgba(0,0,0,.40);
  --shadow-hover:0 1px 0 rgba(59,130,246,.22),0 14px 36px rgba(0,0,0,.55);
}
*{box-sizing:border-box}
html,body{min-height:100%}
body{
  margin:0;background:var(--bg);background-image:var(--bg-grad);background-repeat:no-repeat;
  color:var(--tx);font-family:Inter,-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;
  font-size:13px;line-height:1.5;-webkit-font-smoothing:antialiased;
}
.mono{font-family:ui-monospace,"Cascadia Code","JetBrains Mono","SFMono-Regular",Consolas,monospace;font-variant-numeric:tabular-nums}
.wrap{max-width:1400px;margin:0 auto;padding:26px 24px 36px}
html[data-embed="1"] .wrap{padding:12px}
.hdr{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:14px;margin-bottom:20px}
.brand{display:flex;align-items:center;gap:12px}
.logo{
  width:36px;height:36px;border-radius:11px;background:var(--accent);color:var(--accent-fg);
  display:grid;place-items:center;flex-shrink:0;box-shadow:0 2px 10px rgba(37,99,235,.28);
}
.title-row{display:flex;align-items:center;gap:8px}
.title{font-size:17px;font-weight:650;letter-spacing:-.02em;line-height:1.2}
.live-pill{
  display:inline-flex;align-items:center;gap:5px;padding:2px 8px;border-radius:999px;
  font-size:10.5px;font-weight:500;background:var(--ok-soft);color:var(--ok);
}
.live-dot{width:6px;height:6px;border-radius:999px;background:var(--ok);animation:pwPulse 2s ease-in-out infinite}
@keyframes pwPulse{0%,100%{opacity:1;transform:scale(1)}50%{opacity:.45;transform:scale(.85)}}
.sub{font-size:12px;color:var(--sub);margin-top:2px}
.controls{display:flex;flex-wrap:wrap;gap:8px;align-items:center}
.search-wrap{position:relative;display:flex;align-items:center}
.search-ico{position:absolute;left:10px;width:14px;height:14px;color:var(--sub);pointer-events:none}
.search-input{
  height:34px;width:190px;padding:0 12px 0 32px;border-radius:11px;
  border:1px solid var(--bd);background:var(--card);color:var(--tx);font-size:12.5px;
  outline:none;transition:border-color .15s,box-shadow .15s;
}
.search-input:focus{border-color:var(--bd-strong);box-shadow:0 0 0 3px rgba(128,128,128,.1)}
.seg{display:inline-flex;align-items:center;padding:2px;border-radius:11px;border:1px solid var(--bd);background:var(--surf)}
.seg-btn,.icon-btn,.grp-btn{
  height:28px;border:0;border-radius:8.5px;background:transparent;color:var(--mu);
  font-size:12px;font-weight:500;padding:0 11px;cursor:pointer;display:inline-flex;align-items:center;gap:5px;
  transition:background .15s,color .15s,box-shadow .15s;
}
.seg-btn:hover,.icon-btn:hover,.grp-btn:hover{color:var(--tx)}
.seg-btn.active{background:var(--card);color:var(--tx);box-shadow:0 1px 2px rgba(0,0,0,.06)}
.icon-btn{height:34px;padding:0 10px;border:1px solid var(--bd);background:var(--card);border-radius:11px}
.stats{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin-bottom:16px}
@media(max-width:900px){.stats{grid-template-columns:repeat(2,minmax(0,1fr))}}
.stat{
  background:var(--card);border:1px solid var(--bd);border-radius:16px;padding:15px 16px;
  box-shadow:var(--shadow);display:flex;flex-direction:column;gap:6px;
}
.stat-top{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:12px;color:var(--mu);font-weight:500}
.stat-ico{width:28px;height:28px;border-radius:9px;background:var(--surf);border:1px solid var(--bd);display:grid;place-items:center;color:var(--tx)}
.stat-val{font-size:22px;font-weight:650;letter-spacing:-.02em;line-height:1.1}
.stat-pill{font-size:10.5px;padding:1px 7px;border-radius:999px;background:var(--ok-soft);color:var(--ok);font-weight:500}
.ann{
  background:var(--card);border:1px solid var(--bd-strong);border-radius:14px;
  padding:10px 14px;margin-bottom:14px;font-size:12.5px;color:var(--mu);box-shadow:var(--shadow);
}
.groups{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:14px}
.grp-btn{height:30px;padding:0 13px;border-radius:999px;border:1px solid var(--bd);background:var(--card)}
.grp-btn.active{background:var(--accent);color:var(--accent-fg);border-color:var(--accent)}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(320px,1fr));gap:14px}
.grid.list{grid-template-columns:1fr;gap:10px}
.card{
  background:var(--card);border:1px solid var(--bd);border-radius:18px;padding:16px;
  box-shadow:var(--shadow);display:flex;flex-direction:column;gap:13px;
  transition:border-color .18s,box-shadow .18s,transform .18s;
}
.card:hover{border-color:var(--bd-strong);box-shadow:var(--shadow-hover);transform:translateY(-1px)}
.card.offline{opacity:.72}
.node-top{display:flex;align-items:flex-start;justify-content:space-between;gap:10px}
.node-id{display:flex;align-items:center;gap:10px;min-width:0;flex:1}
.flag-wrap{position:relative;display:inline-flex;align-items:center;justify-content:center;flex-shrink:0}
.flag-svg{
  width:28px;height:19px;border-radius:4px;border:1px solid rgba(15,23,42,.12);
  box-shadow:0 1px 2px rgba(0,0,0,.08);display:block;overflow:hidden;
}
html[data-theme="dark"] .flag-svg{border-color:rgba(255,255,255,.16)}
.flag-dot{
  position:absolute;right:-3px;bottom:-3px;width:9px;height:9px;border-radius:999px;
  border:2px solid var(--card);
}
.flag-dot.on{background:var(--ok)}.flag-dot.off{background:var(--bad)}
.nm-box{min-width:0;flex:1}
.nm{font-weight:650;font-size:14.5px;letter-spacing:-.01em;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;line-height:1.25}
.meta{font-size:11px;color:var(--sub);margin-top:1px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.badges{display:flex;flex-wrap:wrap;justify-content:flex-end;gap:5px;flex-shrink:0}
.badge{
  font-size:10.5px;padding:2px 8px;border-radius:999px;
  background:var(--surf);color:var(--mu);border:1px solid var(--bd);white-space:nowrap;
}
.meters{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px}
.tile{background:var(--surf);border:1px solid var(--bd);border-radius:12px;padding:8px 10px}
.t-top{display:flex;align-items:baseline;justify-content:space-between;gap:4px}
.t-k{font-size:10.5px;color:var(--sub);font-weight:500}
.t-v{font-size:13px;font-weight:650;color:var(--tx)}
.track{height:5px;border-radius:999px;background:var(--surf-2);overflow:hidden;margin-top:6px}
.fill{height:100%;border-radius:999px;background:var(--bar);transition:width .35s ease}
.fill.warn{background:var(--warn)}.fill.bad{background:var(--bad)}
.net-row{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px;padding:2px 2px 0;font-size:11.5px;color:var(--mu)}
.net-item{display:flex;align-items:center;gap:4px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.net-item.right{justify-content:flex-end}
.net-item.center{justify-content:center}
.arr-rx{color:var(--ok);font-weight:600}.arr-tx{color:var(--mu);font-weight:600}
.trf-box{background:var(--surf);border:1px solid var(--bd);border-radius:12px;padding:8px 10px}
.trf-lbl{display:flex;justify-content:space-between;gap:8px;font-size:11px;color:var(--mu)}
.sparks{display:flex;flex-direction:column;gap:7px;padding-top:11px;border-top:1px solid var(--bd)}
.sp-row{display:grid;grid-template-columns:minmax(62px,auto) 1fr auto;align-items:center;gap:10px;font-size:11.5px}
.sp-name{color:var(--mu);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.sp-chart{display:flex;align-items:center;justify-content:center;height:24px;min-width:60px}
.sp-chart svg{width:100%;max-width:160px;height:24px;display:block}
.sp-val{display:flex;align-items:center;gap:6px;white-space:nowrap;justify-content:flex-end}
.sp-ms{font-weight:600;color:var(--tx)}
.loss-pill{font-size:10px;padding:1px 6px;border-radius:999px;font-weight:500}
.loss-ok{background:var(--ok-soft);color:var(--ok)}
.loss-warn{background:var(--warn-soft);color:var(--warn)}
.loss-bad{background:var(--bad-soft);color:var(--bad)}
.grid.list .card{
  display:grid;grid-template-columns:minmax(180px,1.2fr) minmax(240px,1.6fr) minmax(190px,1.1fr) auto;
  align-items:center;gap:16px;padding:12px 16px;
}
.grid.list .sparks{border-top:0;padding-top:0;flex-direction:row;flex-wrap:wrap;gap:10px;justify-content:flex-end}
.grid.list .sp-row{display:inline-flex;gap:6px;background:var(--surf);border:1px solid var(--bd);border-radius:999px;padding:3px 9px}
.grid.list .sp-chart{display:none}
.grid.list .badges{display:none}
.grid.list .trf-box{display:none}
@media(max-width:980px){
  .grid.list .card{grid-template-columns:1fr;gap:10px}
  .grid.list .sparks{justify-content:flex-start}
}
.empty{grid-column:1/-1;background:var(--card);border:1px solid var(--bd);border-radius:18px;text-align:center;color:var(--sub);padding:44px 20px}
.foot{margin-top:26px;text-align:center;font-size:11.5px;color:var(--sub);display:flex;align-items:center;justify-content:center;gap:8px}
</style>
</head>
<body>
<div class="wrap">
  <header class="hdr">
    <div class="brand">
      <div class="logo" aria-hidden="true">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none">
          <path d="M6 19V5h7a4.5 4.5 0 0 1 0 9H9.5" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/>
          <circle cx="17.5" cy="17.5" r="2.2" fill="currentColor"/>
        </svg>
      </div>
      <div>
        <div class="title-row">
          <span class="title" id="pw-title">{{.Title}}</span>
          <span class="live-pill"><span class="live-dot"></span><span id="pw-live-label">{{if eq .Lang "en"}}Live{{else}}实时{{end}}</span></span>
        </div>
        <div class="sub mono" id="pw-sub">{{.Subtitle}}</div>
      </div>
    </div>
    <div class="controls">
      <div class="search-wrap">
        <svg class="search-ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>
        <input id="pw-search" class="search-input" type="search" placeholder="{{if eq .Lang "en"}}Search node...{{else}}搜索节点或地区...{{end}}" />
      </div>
      <div class="seg" role="group">
        <button class="seg-btn active" id="pw-mode-grid" type="button">{{if eq .Lang "en"}}Grid{{else}}卡片{{end}}</button>
        <button class="seg-btn" id="pw-mode-list" type="button">{{if eq .Lang "en"}}List{{else}}列表{{end}}</button>
      </div>
      <button class="icon-btn" id="pw-lang" type="button">{{if eq .Lang "en"}}中文{{else}}EN{{end}}</button>
      <button class="icon-btn" id="pw-theme" type="button" aria-label="Theme"></button>
    </div>
  </header>
  <div id="pw-ann" class="ann" style="display:none"></div>
  <section class="stats" id="pw-stats"></section>
  <div class="groups" id="pw-groups"></div>
  <main class="grid" id="pw-grid"></main>
  <footer class="foot" id="pw-foot"></footer>
</div>
<script src="/probe/app.js" defer></script>
</body>
</html>`))

const probeWallJS = `(function(){
  const root = document.documentElement;
  const qs = new URLSearchParams(location.search);
  let lang = qs.get('lang') === 'en' ? 'en' : qs.get('lang') === 'zh' ? 'zh' : (localStorage.getItem('probe-lang') || root.lang || 'zh');
  if (lang !== 'en') lang = 'zh';
  root.lang = lang;
  const urlTheme = qs.get('theme');
  if (urlTheme === 'dark' || urlTheme === 'light') {
    root.dataset.theme = urlTheme;
  } else {
    const savedTheme = localStorage.getItem('probe-theme');
    if (savedTheme === 'dark' || savedTheme === 'light') root.dataset.theme = savedTheme;
  }

  let activeGroup = root.dataset.group || '';
  let viewMode = 'grid';
  let search = '';
  let latest = null;
  const txt = (zh, en) => (lang === 'en' ? en : zh);

  const COUNTRY_ZH = {
    DE:'德国',US:'美国',CN:'中国',HK:'中国香港',TW:'中国台湾',JP:'日本',KR:'韩国',SG:'新加坡',
    GB:'英国',FR:'法国',NL:'荷兰',RU:'俄罗斯',CA:'加拿大',AU:'澳大利亚',NZ:'新西兰',CH:'瑞士',
    SE:'瑞典',FI:'芬兰',DK:'丹麦',NO:'挪威',IS:'冰岛',IT:'意大利',ES:'西班牙',PT:'葡萄牙',
    PL:'波兰',UA:'乌克兰',BE:'比利时',AT:'奥地利',IE:'爱尔兰',CZ:'捷克',LU:'卢森堡',HU:'匈牙利',
    RO:'罗马尼亚',BG:'保加利亚',TR:'土耳其',IN:'印度',VN:'越南',TH:'泰国',MY:'马来西亚',ID:'印度尼西亚',
    PH:'菲律宾',BR:'巴西',MX:'墨西哥',AR:'阿根廷',CL:'智利',ZA:'南非',AE:'阿联酋',SA:'沙特',
    IL:'以色列',GR:'希腊',EE:'爱沙尼亚',LT:'立陶宛',LV:'拉脱维亚',SK:'斯洛伐克',SI:'斯洛文尼亚',
    HR:'克罗地亚',RS:'塞尔维亚',KZ:'哈萨克斯坦',CO:'哥伦比亚',PE:'秘鲁',NG:'尼日利亚',EG:'埃及',
    MC:'摩纳哥',MD:'摩尔多瓦'
  };

  const H3 = {
    DE:['#18181b','#dd0000','#ffce00'],NL:['#ae1c28','#ffffff','#21468b'],RU:['#ffffff','#0039a6','#d52b1e'],
    LU:['#ea141d','#ffffff','#51adff'],AT:['#ed2939','#ffffff','#ed2939'],HU:['#cd2a3e','#ffffff','#436f4d'],
    BG:['#ffffff','#00966e','#d62612'],EE:['#0072ce','#18181b','#ffffff'],LT:['#fdb913','#006a44','#c1272d'],
    LV:['#9e3039','#ffffff','#9e3039'],CO:['#fcd116','#003893','#ce1126'],SK:['#ffffff','#0b4ea2','#ee1c25'],
    SI:['#ffffff','#003da5','#ed1c24'],HR:['#ff0000','#ffffff','#171796'],RS:['#c6363c','#0c4076','#ffffff'],
    ES:['#aa151b','#f1bf00','#aa151b'],IN:['#ff9933','#ffffff','#138808'],AR:['#74acdf','#ffffff','#74acdf'],
    EG:['#ce1126','#ffffff','#18181b']
  };
  const H2 = { PL:['#ffffff','#dc143c'],UA:['#0057b7','#ffd700'],ID:['#ce1126','#ffffff'],MC:['#ce1126','#ffffff'] };
  const V3 = {
    FR:['#0055a4','#ffffff','#ef4135'],IT:['#009246','#ffffff','#ce2b37'],BE:['#18181b','#fae042','#ed2939'],
    IE:['#169b62','#ffffff','#ff883e'],RO:['#002b7f','#fcd116','#ce1126'],MD:['#0046ae','#ffd200','#cc092f'],
    PE:['#d91023','#ffffff','#d91023'],NG:['#008751','#ffffff','#008751'],MX:['#006847','#ffffff','#ce1126'],
    CA:['#ff0000','#ffffff','#ff0000']
  };

  function flagSVG(cc){
    const c = String(cc||'').toUpperCase();
    let inner = '';
    if (H3[c]) {
      const [t,m,b] = H3[c];
      inner = '<rect width="24" height="5.4" y="0" fill="'+t+'"/><rect width="24" height="5.4" y="5.3" fill="'+m+'"/><rect width="24" height="5.4" y="10.6" fill="'+b+'"/>';
    } else if (H2[c]) {
      const [t,b] = H2[c];
      inner = '<rect width="24" height="8" y="0" fill="'+t+'"/><rect width="24" height="8" y="8" fill="'+b+'"/>';
    } else if (V3[c]) {
      const [l,m,r] = V3[c];
      inner = '<rect width="8" height="16" x="0" fill="'+l+'"/><rect width="8" height="16" x="8" fill="'+m+'"/><rect width="8" height="16" x="16" fill="'+r+'"/>';
      if (c === 'CA') inner += '<path d="M12 4.5l1.1 2.2 2.1-.6-.8 2 1.6.9-2 .7.2 1.3h-4.4l.2-1.3-2-.7 1.6-.9-.8-2 2.1.6z" fill="#ff0000"/>';
    } else {
      switch (c) {
        case 'US':
          inner = '<rect width="24" height="16" fill="#fff"/>'+[0,2.46,4.92,7.38,9.84,12.3,14.76].map(y=>'<rect width="24" height="1.23" y="'+y+'" fill="#b22234"/>').join('')+'<rect width="10.5" height="8.6" fill="#3c3b6e"/><g fill="#fff"><circle cx="2.5" cy="2.2" r=".6"/><circle cx="5.2" cy="2.2" r=".6"/><circle cx="7.9" cy="2.2" r=".6"/><circle cx="3.8" cy="4.3" r=".6"/><circle cx="6.6" cy="4.3" r=".6"/><circle cx="2.5" cy="6.4" r=".6"/><circle cx="5.2" cy="6.4" r=".6"/><circle cx="7.9" cy="6.4" r=".6"/></g>';
          break;
        case 'GB':
          inner = '<rect width="24" height="16" fill="#012169"/><path d="M0 0L24 16M24 0L0 16" stroke="#fff" stroke-width="3.2"/><path d="M0 0L24 16M24 0L0 16" stroke="#c8102e" stroke-width="1.6"/><path d="M12 0V16M0 8H24" stroke="#fff" stroke-width="5.2"/><path d="M12 0V16M0 8H24" stroke="#c8102e" stroke-width="3"/>';
          break;
        case 'CN':
          inner = '<rect width="24" height="16" fill="#de2910"/><polygon points="5,2.2 5.9,4.9 8.7,4.9 6.4,6.5 7.3,9.2 5,7.5 2.7,9.2 3.6,6.5 1.3,4.9 4.1,4.9" fill="#ffde00"/><circle cx="10.2" cy="2.6" r=".7" fill="#ffde00"/><circle cx="11.6" cy="4.4" r=".7" fill="#ffde00"/><circle cx="11.6" cy="6.8" r=".7" fill="#ffde00"/><circle cx="10.1" cy="8.5" r=".7" fill="#ffde00"/>';
          break;
        case 'HK':
          inner = '<rect width="24" height="16" fill="#de2910"/><circle cx="12" cy="8" r="3.4" fill="none" stroke="#fff" stroke-width="1.3" stroke-dasharray="2.2 1.8"/><circle cx="12" cy="8" r="1.1" fill="#fff"/>';
          break;
        case 'TW':
          inner = '<rect width="24" height="16" fill="#fe0000"/><rect width="12" height="8.5" fill="#000095"/><circle cx="6" cy="4.25" r="2.1" fill="#fff"/>';
          break;
        case 'JP':
          inner = '<rect width="24" height="16" fill="#fff"/><circle cx="12" cy="8" r="4.5" fill="#bc002d"/>';
          break;
        case 'KR':
          inner = '<rect width="24" height="16" fill="#fff"/><circle cx="12" cy="8" r="4.1" fill="#cd2e3a"/><path d="M7.9 8A4.1 4.1 0 0 0 16.1 8A2.05 2.05 0 0 1 12 8A2.05 2.05 0 0 0 7.9 8Z" fill="#0047a0"/><path d="M4 3.5L6.5 2M17.5 2L20 3.5M4 12.5L6.5 14M17.5 14L20 12.5" stroke="#18181b" stroke-width="1.2"/>';
          break;
        case 'SG':
          inner = '<rect width="24" height="8" y="0" fill="#ef3340"/><rect width="24" height="8" y="8" fill="#fff"/><circle cx="5.2" cy="4" r="2.4" fill="#fff"/><circle cx="6.2" cy="4" r="2" fill="#ef3340"/>';
          break;
        case 'VN':
          inner = '<rect width="24" height="16" fill="#da251d"/><polygon points="12,3.4 13.3,7.3 17.4,7.3 14.1,9.7 15.3,13.6 12,11.2 8.7,13.6 9.9,9.7 6.6,7.3 10.7,7.3" fill="#ff0"/>';
          break;
        case 'BR':
          inner = '<rect width="24" height="16" fill="#009c3b"/><polygon points="12,2 21.5,8 12,14 2.5,8" fill="#ffdf00"/><circle cx="12" cy="8" r="3.1" fill="#002776"/>';
          break;
        case 'AU': case 'NZ':
          inner = '<rect width="24" height="16" fill="#012169"/><path d="M0 0L11 7.5M11 0L0 7.5" stroke="#fff" stroke-width="1.6"/><path d="M5.5 0V7.5M0 3.75H11" stroke="#fff" stroke-width="2.4"/><path d="M5.5 0V7.5M0 3.75H11" stroke="#c8102e" stroke-width="1.4"/><circle cx="18" cy="4.5" r=".9" fill="'+(c==='NZ'?'#c8102e':'#fff')+'"/><circle cx="19.5" cy="9" r=".9" fill="'+(c==='NZ'?'#c8102e':'#fff')+'"/><circle cx="16.5" cy="11.5" r=".9" fill="'+(c==='NZ'?'#c8102e':'#fff')+'"/>';
          break;
        case 'CH':
          inner = '<rect width="24" height="16" fill="#ff0000"/><rect x="10.2" y="3.2" width="3.6" height="9.6" fill="#fff"/><rect x="7.2" y="6.2" width="9.6" height="3.6" fill="#fff"/>';
          break;
        case 'SE':
          inner = '<rect width="24" height="16" fill="#006aa7"/><rect x="6.5" width="3.2" height="16" fill="#fecc00"/><rect y="6.4" width="24" height="3.2" fill="#fecc00"/>';
          break;
        case 'FI':
          inner = '<rect width="24" height="16" fill="#fff"/><rect x="6.5" width="3.6" height="16" fill="#003580"/><rect y="6.2" width="24" height="3.6" fill="#003580"/>';
          break;
        case 'DK':
          inner = '<rect width="24" height="16" fill="#c60c30"/><rect x="7" width="2.6" height="16" fill="#fff"/><rect y="6.7" width="24" height="2.6" fill="#fff"/>';
          break;
        case 'NO':
          inner = '<rect width="24" height="16" fill="#ba0c2f"/><rect x="6" width="4" height="16" fill="#fff"/><rect y="6" width="24" height="4" fill="#fff"/><rect x="7" width="2" height="16" fill="#00205b"/><rect y="7" width="24" height="2" fill="#00205b"/>';
          break;
        case 'IS':
          inner = '<rect width="24" height="16" fill="#02529c"/><rect x="6" width="4" height="16" fill="#fff"/><rect y="6" width="24" height="4" fill="#fff"/><rect x="7" width="2" height="16" fill="#dc1e35"/><rect y="7" width="24" height="2" fill="#dc1e35"/>';
          break;
        case 'TR':
          inner = '<rect width="24" height="16" fill="#e30a17"/><circle cx="9.5" cy="8" r="3.8" fill="#fff"/><circle cx="10.7" cy="8" r="3" fill="#e30a17"/><circle cx="15" cy="8" r="1.2" fill="#fff"/>';
          break;
        case 'CZ':
          inner = '<rect width="24" height="8" y="0" fill="#fff"/><rect width="24" height="8" y="8" fill="#d7141a"/><polygon points="0,0 11,8 0,16" fill="#11457e"/>';
          break;
        case 'AE':
          inner = '<rect width="18" height="5.4" x="6" y="0" fill="#00732f"/><rect width="18" height="5.4" x="6" y="5.3" fill="#fff"/><rect width="18" height="5.4" x="6" y="10.6" fill="#18181b"/><rect width="6" height="16" x="0" y="0" fill="#ff0000"/>';
          break;
        case 'TH':
          inner = '<rect width="24" height="16" fill="#a51931"/><rect width="24" height="10.6" y="2.7" fill="#fff"/><rect width="24" height="5.4" y="5.3" fill="#2d2a4a"/>';
          break;
        case 'MY':
          inner = '<rect width="24" height="16" fill="#fff"/>'+[0,2.3,4.6,6.9,9.2,11.5,13.8].map(y=>'<rect width="24" height="1.15" y="'+y+'" fill="#cc0001"/>').join('')+'<rect width="12" height="9.2" fill="#010066"/><circle cx="5.2" cy="4.6" r="2.4" fill="#fc0"/><circle cx="6.2" cy="4.6" r="2" fill="#010066"/>';
          break;
        case 'PT':
          inner = '<rect width="9.5" height="16" x="0" fill="#006600"/><rect width="14.5" height="16" x="9.5" fill="#ff0000"/><circle cx="9.5" cy="8" r="2.8" fill="#ff0"/>';
          break;
        case 'ZA':
          inner = '<rect width="24" height="8" y="0" fill="#e03c31"/><rect width="24" height="8" y="8" fill="#001489"/><polygon points="0,0 10.5,8 0,16" fill="#18181b"/><path d="M0 1L10 8H24M0 15L10 8" stroke="#007749" stroke-width="3.2" fill="none"/>';
          break;
        case 'GR':
          inner = '<rect width="24" height="16" fill="#0d5eaf"/>'+[1.8,5.4,9,12.6].map(y=>'<rect width="24" height="1.8" y="'+y+'" fill="#fff"/>').join('')+'<rect width="9" height="9" fill="#0d5eaf"/><rect x="3.6" width="1.8" height="9" fill="#fff"/><rect y="3.6" width="9" height="1.8" fill="#fff"/>';
          break;
        case 'IL':
          inner = '<rect width="24" height="16" fill="#fff"/><rect width="24" height="2.4" y="1.8" fill="#0038b8"/><rect width="24" height="2.4" y="11.8" fill="#0038b8"/><polygon points="12,4.8 14.8,9.8 9.2,9.8" fill="none" stroke="#0038b8" stroke-width=".9"/><polygon points="12,11.2 14.8,6.2 9.2,6.2" fill="none" stroke="#0038b8" stroke-width=".9"/>';
          break;
        case 'SA':
          inner = '<rect width="24" height="16" fill="#006c35"/><rect x="6" y="7" width="12" height="1.4" rx=".7" fill="#fff"/><rect x="7" y="10.2" width="10" height="1.1" rx=".5" fill="#fff"/>';
          break;
        case 'CL':
          inner = '<rect width="24" height="8" y="0" fill="#fff"/><rect width="24" height="8" y="8" fill="#d52b1e"/><rect width="8.5" height="8" x="0" y="0" fill="#0039a6"/><circle cx="4.25" cy="4" r="1.4" fill="#fff"/>';
          break;
        case 'PH':
          inner = '<rect width="24" height="8" y="0" fill="#0038a8"/><rect width="24" height="8" y="8" fill="#ce1126"/><polygon points="0,0 10.5,8 0,16" fill="#fff"/><circle cx="3.8" cy="8" r="1.7" fill="#fcd116"/>';
          break;
        case 'KZ':
          inner = '<rect width="24" height="16" fill="#00afca"/><circle cx="12" cy="8" r="3" fill="#fec50c"/>';
          break;
        default:
          inner = '<rect width="24" height="16" fill="#27272a"/><text x="12" y="11" text-anchor="middle" fill="#f4f4f5" font-size="8" font-weight="700" font-family="ui-monospace,monospace">'+esc(c||'GL')+'</text>';
      }
    }
    return '<svg class="flag-svg" viewBox="0 0 24 16" aria-label="'+esc(c)+'">'+inner+'</svg>';
  }

  function countryLabel(n){
    const c = String(n.country_code||'').toUpperCase();
    if (lang === 'zh' && COUNTRY_ZH[c]) return COUNTRY_ZH[c];
    return n.country_name || c || '';
  }

  function fmtBps(b){
    b = Number(b||0);
    if (b >= 1e9) return (b/1e9).toFixed(2)+' GB/s';
    if (b >= 1e6) return (b/1e6).toFixed(2)+' MB/s';
    if (b >= 1e3) return (b/1e3).toFixed(1)+' KB/s';
    return b.toFixed(0)+' B/s';
  }
  function fmtBytes(b){
    b = Number(b||0);
    const u = ['B','KB','MB','GB','TB'];
    let i=0; while(b>=1024 && i<u.length-1){ b/=1024; i++; }
    return (i===0?b.toFixed(0):b.toFixed(1))+' '+u[i];
  }
  function esc(s){
    return String(s??'').replace(/[&<>"']/g, m=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[m]));
  }
  function barCls(pct){ return pct>=90?'fill bad':pct>=75?'fill warn':'fill'; }
  function latColor(ms, loss){
    if (loss >= 5 || ms >= 200) return '#ef4444';
    if (loss > 0 || ms >= 100) return '#f59e0b';
    return '#10b981';
  }
  function lossCls(loss){
    if (loss >= 5) return 'loss-pill loss-bad';
    if (loss > 0) return 'loss-pill loss-warn';
    return 'loss-pill loss-ok';
  }
  function sparkSVG(pts, latestMs, lossPct){
    if (!Array.isArray(pts) || pts.length < 2) return '';
    const w=140, h=24, pad=3;
    const vals = pts.map(v=>Math.max(0, Number(v||0)));
    const mn = Math.min(...vals);
    const mx = Math.max(...vals);
    const span = Math.max(mx - mn, Math.max(2, mx * 0.25));
    const base = Math.max(0, mn - span * 0.2);
    const top = base + span * 1.4;
    const coords = vals.map((v,i)=>[
      (i/(vals.length-1))*(w-pad*2)+pad,
      h - pad - ((v - base)/(top - base))*(h - pad*2)
    ]);
    const linePts = coords.map(c=>c[0].toFixed(1)+','+c[1].toFixed(1)).join(' ');
    const areaPts = pad+','+(h-pad)+' '+linePts+' '+(w-pad)+','+(h-pad);
    const last = coords[coords.length-1];
    const col = latColor(Number(latestMs||0), Number(lossPct||0));
    return '<svg viewBox="0 0 '+w+' '+h+'" preserveAspectRatio="none" fill="none">'+
      '<polygon points="'+areaPts+'" fill="'+col+'" opacity="0.12"/>'+
      '<polyline points="'+linePts+'" stroke="'+col+'" stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round"/>'+
      '<circle cx="'+last[0].toFixed(1)+'" cy="'+last[1].toFixed(1)+'" r="2.2" fill="'+col+'"/>'+
    '</svg>';
  }

  function syncChromeLabels(){
    document.getElementById('pw-live-label').textContent = txt('实时','Live');
    document.getElementById('pw-search').placeholder = txt('搜索节点或地区...','Search node...');
    document.getElementById('pw-mode-grid').textContent = txt('卡片','Grid');
    document.getElementById('pw-mode-list').textContent = txt('列表','List');
    document.getElementById('pw-lang').textContent = lang === 'en' ? '中文' : 'EN';
    const isDark = root.dataset.theme === 'dark';
    document.getElementById('pw-theme').innerHTML = isDark
      ? '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M6.3 17.7l-1.4 1.4M19.1 4.9l-1.4 1.4"/></svg>'
      : '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>';
  }

  function render(){
    syncChromeLabels();
    if (!latest) return;
    document.getElementById('pw-title').textContent = latest.title || txt('节点探针','Panel Probe');
    const subBase = (latest.subtitle === 'Real-time Multi-VPS Telemetry' && lang === 'zh')
      ? '多节点实时遥测大屏'
      : (latest.subtitle || '');
    const ts = new Date(latest.updated_at*1000).toLocaleTimeString(lang==='en'?'en-US':'zh-CN', {hour12:false});
    document.getElementById('pw-sub').textContent = subBase ? subBase + ' · ' + ts : ts;

    const ann = document.getElementById('pw-ann');
    if (latest.announcement){ ann.style.display='block'; ann.textContent = latest.announcement; } else { ann.style.display='none'; }

    const onlinePct = latest.total_nodes > 0 ? Math.round((latest.online_nodes / latest.total_nodes) * 100) : 0;
    document.getElementById('pw-stats').innerHTML =
      '<div class="stat"><div class="stat-top"><span>'+txt('节点在线','Online Nodes')+'</span><span class="stat-pill mono">'+onlinePct+'%</span></div><div class="stat-val mono">'+latest.online_nodes+' <span style="font-size:14px;color:var(--sub);font-weight:500">/ '+latest.total_nodes+'</span></div></div>'+
      '<div class="stat"><div class="stat-top"><span>'+txt('总下行速率','Total Download')+'</span><span class="stat-ico"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 5v14M5 12l7 7 7-7"/></svg></span></div><div class="stat-val mono">'+esc(latest.total_rx_text || fmtBps(latest.total_rx_bps))+'</div></div>'+
      '<div class="stat"><div class="stat-top"><span>'+txt('总上行速率','Total Upload')+'</span><span class="stat-ico"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 19V5M5 12l7-7 7 7"/></svg></span></div><div class="stat-val mono">'+esc(latest.total_tx_text || fmtBps(latest.total_tx_bps))+'</div></div>'+
      '<div class="stat"><div class="stat-top"><span>'+txt('平均负载 (1分钟)','Avg Load (1m)')+'</span><span class="stat-ico"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 12h4l3-7 4 14 3-7h4"/></svg></span></div><div class="stat-val mono">'+Number(latest.avg_load1||0).toFixed(2)+'</div></div>';

    const gEl = document.getElementById('pw-groups');
    const gs = [''].concat(latest.groups||[]);
    gEl.innerHTML = gs.length>1 ? gs.map(g=>'<button class="grp-btn '+(activeGroup===g?'active':'')+'" data-g="'+esc(g)+'" type="button">'+(g?esc(g):txt('全部','All'))+'</button>').join('') : '';
    gEl.querySelectorAll('button').forEach(b=>b.onclick=()=>{activeGroup=b.dataset.g||'';render();});

    const grid = document.getElementById('pw-grid');
    grid.className = viewMode==='list' ? 'grid list' : 'grid';
    const q = search.trim().toLowerCase();
    const nodes = (latest.nodes||[]).filter(n=>{
      if (activeGroup && n.node_group !== activeGroup) return false;
      if (q) {
        const hay = (String(n.name)+' '+String(n.country_name||'')+' '+String(n.country_code||'')+' '+countryLabel(n)+' '+String(n.node_group||'')).toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
    if (nodes.length===0){
      grid.innerHTML = '<div class="empty">'+txt('暂无匹配的节点','No matching nodes')+'</div>';
    } else {
      grid.innerHTML = nodes.map(n=>{
        const on = n.status==='online';
        const cpu = Math.min(100, Math.max(0, Number(n.cpu_pct||0)));
        const mem = Math.min(100, Math.max(0, Number(n.mem_pct||0)));
        const dsk = Math.min(100, Math.max(0, Number(n.disk_pct||0)));
        const trf = Math.min(100, Math.max(0, Number(n.traffic_used_pct||0)));
        const region = countryLabel(n);
        const metaParts = [region, n.node_group, n.uptime_text].filter(Boolean);
        const specs = latest.show_specs && (n.os||n.arch) ? '<span class="badge mono">'+esc([n.os,n.arch].filter(Boolean).join(' · '))+'</span>' : '';
        const trfHtml = (latest.show_traffic && n.traffic_limit_bytes>0)
          ? '<div class="trf-box"><div class="trf-lbl"><span>'+txt('月流量','Monthly Traffic')+'</span><span class="mono">'+fmtBytes(n.traffic_used_bytes)+' / '+fmtBytes(n.traffic_limit_bytes)+' · '+trf.toFixed(0)+'%</span></div><div class="track"><div class="'+barCls(trf)+'" style="width:'+trf.toFixed(1)+'%"></div></div></div>'
          : '';
        const spHtml = (latest.show_latency && Array.isArray(n.latency_targets) && n.latency_targets.length>0)
          ? '<div class="sparks">'+n.latency_targets.slice(0,3).map(t=>{
              const ms = Number(t.latest_ms||0);
              const loss = Number(t.loss_pct||0);
              return '<div class="sp-row">'+
                '<span class="sp-name">'+esc(t.name)+'</span>'+
                '<span class="sp-chart">'+sparkSVG(t.points, ms, loss)+'</span>'+
                '<span class="sp-val mono"><span class="sp-ms">'+ms.toFixed(0)+'ms</span><span class="'+lossCls(loss)+'">'+loss.toFixed(0)+'%</span></span>'+
              '</div>';
            }).join('')+'</div>'
          : '';
        return '<article class="card '+(on?'':'offline')+'">'+
          '<div class="node-top">'+
            '<div class="node-id">'+
              '<div class="flag-wrap">'+flagSVG(n.country_code)+'<span class="flag-dot '+(on?'on':'off')+'"></span></div>'+
              '<div class="nm-box"><div class="nm">'+esc(n.name)+'</div>'+(metaParts.length?'<div class="meta">'+esc(metaParts.join(' · '))+'</div>':'')+'</div>'+
            '</div>'+
            '<div class="badges">'+specs+'</div>'+
          '</div>'+
          '<div class="meters">'+
            '<div class="tile"><div class="t-top"><span class="t-k">CPU</span><span class="t-v mono">'+cpu.toFixed(0)+'%</span></div><div class="track"><div class="'+barCls(cpu)+'" style="width:'+cpu.toFixed(1)+'%"></div></div></div>'+
            '<div class="tile"><div class="t-top"><span class="t-k">'+txt('内存','RAM')+'</span><span class="t-v mono">'+mem.toFixed(0)+'%</span></div><div class="track"><div class="'+barCls(mem)+'" style="width:'+mem.toFixed(1)+'%"></div></div></div>'+
            '<div class="tile"><div class="t-top"><span class="t-k">'+txt('磁盘','DISK')+'</span><span class="t-v mono">'+dsk.toFixed(0)+'%</span></div><div class="track"><div class="'+barCls(dsk)+'" style="width:'+dsk.toFixed(1)+'%"></div></div></div>'+
          '</div>'+
          '<div class="net-row mono">'+
            '<span class="net-item"><span class="arr-rx">↓</span>'+fmtBps(n.net_rx_bps)+'</span>'+
            '<span class="net-item center"><span class="arr-tx">↑</span>'+fmtBps(n.net_tx_bps)+'</span>'+
            '<span class="net-item right">'+txt('负载','Load')+' '+Number(n.load1||0).toFixed(2)+'</span>'+
          '</div>'+
          trfHtml + spHtml +
        '</article>';
      }).join('');
    }
    const footEl = document.getElementById('pw-foot');
    footEl.textContent = latest.footer || '';
  }

  async function pull(){
    try{
      const res = await fetch('/api/v1/public/probe-wall', {cache:'no-store'});
      if(!res.ok) return;
      const env = await res.json();
      if(env && env.data){ latest = env.data; render(); }
    }catch(e){}
  }

  document.getElementById('pw-search').addEventListener('input', e=>{ search = e.target.value||''; render(); });
  document.getElementById('pw-mode-grid').onclick = ()=>{ viewMode='grid'; document.getElementById('pw-mode-grid').classList.add('active'); document.getElementById('pw-mode-list').classList.remove('active'); render(); };
  document.getElementById('pw-mode-list').onclick = ()=>{ viewMode='list'; document.getElementById('pw-mode-list').classList.add('active'); document.getElementById('pw-mode-grid').classList.remove('active'); render(); };
  document.getElementById('pw-lang').onclick = ()=>{ lang = lang==='en'?'zh':'en'; root.lang = lang; localStorage.setItem('probe-lang', lang); render(); };
  document.getElementById('pw-theme').onclick = ()=>{ const next = root.dataset.theme==='dark'?'light':'dark'; root.dataset.theme = next; localStorage.setItem('probe-theme', next); syncChromeLabels(); };

  syncChromeLabels();
  pull();
  const sec = Math.max(3, Math.min(60, Number(root.dataset.refresh||5)));
  setInterval(pull, sec*1000);
})();`
