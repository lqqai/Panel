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

func (s *Server) buildProbeWallPayload(groupFilter string) (probeWallPayload, bool) {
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
	payload, ok := s.buildProbeWallPayload(groupFilter)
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
:root{--bg:#f5f5f7;--card:#fff;--surf:#f1f1f4;--bd:rgba(15,23,42,.08);--tx:#0b0b0c;--mu:#52525b;--sub:#7e828c;--ok:#10b981;--bad:#ef4444;--warn:#f59e0b;--bar:#0b0b0c}
html[data-theme="dark"]{--bg:#0c0c0d;--card:#141416;--surf:#1c1c1f;--bd:rgba(255,255,255,.08);--tx:#f4f4f5;--mu:#a1a1aa;--sub:#71717a;--bar:#e4e4e7}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--tx);font-family:Inter,-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC",sans-serif;font-size:13px;line-height:1.5}
.wrap{max-width:1360px;margin:0 auto;padding:20px}
html[data-embed="1"] .wrap{padding:10px}
.hdr{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px;margin-bottom:16px}
.brand{display:flex;align-items:center;gap:10px}
.logo{width:28px;height:28px;border-radius:8px;background:var(--tx);color:var(--bg);display:grid;place-items:center;font-weight:700;font-size:14px}
.title{font-size:16px;font-weight:600;letter-spacing:-.01em}
.sub{font-size:12px;color:var(--sub)}
.controls{display:flex;flex-wrap:wrap;gap:8px;align-items:center}
.pill,.btn,input{height:32px;border-radius:10px;border:1px solid var(--bd);background:var(--card);color:var(--tx);padding:0 10px;font-size:12px}
.btn{cursor:pointer}.btn:hover{background:var(--surf)}.btn.active{background:var(--tx);color:var(--bg);border-color:var(--tx)}
.stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:10px;margin-bottom:16px}
.stat{background:var(--card);border:1px solid var(--bd);border-radius:14px;padding:12px 14px}
.stat-k{font-size:11px;color:var(--sub)}
.stat-v{font-size:18px;font-weight:600;font-variant-numeric:tabular-nums;margin-top:2px}
.ann{background:var(--surf);border:1px solid var(--bd);border-radius:12px;padding:9px 14px;margin-bottom:14px;font-size:12px;color:var(--mu)}
.groups{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:14px}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(310px,1fr));gap:12px}
.grid.list{grid-template-columns:1fr}
.card{background:var(--card);border:1px solid var(--bd);border-radius:16px;padding:14px;display:flex;flex-direction:column;gap:10px}
.grid.list .card{flex-direction:row;flex-wrap:wrap;align-items:center;justify-content:space-between;padding:10px 14px}
.row{display:flex;align-items:center;justify-content:space-between;gap:8px}
.dot{width:8px;height:8px;border-radius:999px;display:inline-block;flex-shrink:0}
.dot.on{background:var(--ok)}.dot.off{background:var(--bad)}
.nm{font-weight:600;font-size:13.5px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.badge{font-size:10.5px;padding:1px 7px;border-radius:999px;background:var(--surf);color:var(--mu);border:1px solid var(--bd)}
.meters{display:grid;grid-template-columns:repeat(3,1fr);gap:8px}
.m-lbl{display:flex;justify-content:space-between;gap:8px;font-size:11px;color:var(--mu);font-variant-numeric:tabular-nums;white-space:nowrap}
.track{height:5px;border-radius:999px;background:var(--surf);overflow:hidden;margin-top:4px}
.fill{height:100%;background:var(--bar);border-radius:999px;transition:width .3s}
.fill.warn{background:var(--warn)}.fill.bad{background:var(--bad)}
.sparks{display:flex;flex-direction:column;gap:6px;padding-top:6px;border-top:1px solid var(--bd)}
.sp-row{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:11px;color:var(--mu);font-variant-numeric:tabular-nums}
.foot{margin-top:20px;text-align:center;font-size:11px;color:var(--sub)}
.mono{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-variant-numeric:tabular-nums}
</style>
</head>
<body>
<div class="wrap">
  <div class="hdr">
    <div class="brand">
      <div class="logo">P</div>
      <div>
        <div class="title" id="pw-title">{{.Title}}</div>
        <div class="sub" id="pw-sub">{{.Subtitle}}</div>
      </div>
    </div>
    <div class="controls">
      <input id="pw-search" type="search" placeholder="Search node..." />
      <button class="btn active" id="pw-mode-grid" type="button">Grid</button>
      <button class="btn" id="pw-mode-list" type="button">List</button>
      <button class="btn" id="pw-theme" type="button">Theme</button>
    </div>
  </div>
  <div id="pw-ann" class="ann" style="display:none"></div>
  <div class="stats" id="pw-stats"></div>
  <div class="groups" id="pw-groups"></div>
  <div class="grid" id="pw-grid"></div>
  <div class="foot" id="pw-foot"></div>
</div>
<script src="/probe/app.js" defer></script>
</body>
</html>`))

const probeWallJS = `(function(){
  const root = document.documentElement;
  const isEn = root.lang === 'en';
  let activeGroup = root.dataset.group || '';
  let viewMode = 'grid';
  let search = '';
  let latest = null;
  const txt = (zh, en) => (isEn ? en : zh);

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
  function flag(cc){
    if(!cc || cc.length!==2) return '';
    return String.fromCodePoint(...cc.toUpperCase().split('').map(c=>127397+c.charCodeAt(0)));
  }
  function esc(s){
    return String(s??'').replace(/[&<>"']/g, m=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[m]));
  }
  function sparkSVG(pts){
    if(!Array.isArray(pts) || pts.length<2) return '';
    const w=100, h=20, max=Math.max(20, ...pts);
    const p = pts.map((v,i)=>((i/(pts.length-1))*w).toFixed(1)+','+(h-(Math.max(0,v)/max)*(h-4)-2).toFixed(1)).join(' ');
    return '<svg width="'+w+'" height="'+h+'" viewBox="0 0 '+w+' '+h+'" fill="none"><polyline points="'+p+'" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round" stroke-linecap="round" opacity="0.75"/></svg>';
  }
  function barCls(pct){ return pct>=90?'fill bad':pct>=75?'fill warn':'fill'; }
  function render(){
    if(!latest) return;
    document.getElementById('pw-title').textContent = latest.title || 'Panel Probe';
    document.getElementById('pw-sub').textContent = (latest.subtitle || '') + ' · ' + new Date(latest.updated_at*1000).toLocaleTimeString();
    const ann = document.getElementById('pw-ann');
    if(latest.announcement){ ann.style.display='block'; ann.textContent = latest.announcement; } else { ann.style.display='none'; }

    document.getElementById('pw-stats').innerHTML =
      '<div class="stat"><div class="stat-k">'+txt('节点在线','Online Nodes')+'</div><div class="stat-v">'+latest.online_nodes+' / '+latest.total_nodes+'</div></div>'+
      '<div class="stat"><div class="stat-k">'+txt('总下行速率','Total Rx')+'</div><div class="stat-v mono">'+esc(latest.total_rx_text || fmtBps(latest.total_rx_bps))+'</div></div>'+
      '<div class="stat"><div class="stat-k">'+txt('总上行速率','Total Tx')+'</div><div class="stat-v mono">'+esc(latest.total_tx_text || fmtBps(latest.total_tx_bps))+'</div></div>'+
      '<div class="stat"><div class="stat-k">'+txt('平均负载 (1m)','Avg Load (1m)')+'</div><div class="stat-v mono">'+Number(latest.avg_load1||0).toFixed(2)+'</div></div>';

    const gEl = document.getElementById('pw-groups');
    const gs = [''].concat(latest.groups||[]);
    gEl.innerHTML = gs.length>1 ? gs.map(g=>'<button class="btn '+(activeGroup===g?'active':'')+'" data-g="'+esc(g)+'" type="button">'+(g?esc(g):txt('全部','All'))+'</button>').join('') : '';
    gEl.querySelectorAll('button').forEach(b=>b.onclick=()=>{activeGroup=b.dataset.g||'';render();});

    const grid = document.getElementById('pw-grid');
    grid.className = viewMode==='list' ? 'grid list' : 'grid';
    const q = search.trim().toLowerCase();
    const nodes = (latest.nodes||[]).filter(n=>{
      if(activeGroup && n.node_group !== activeGroup) return false;
      if(q && !(String(n.name).toLowerCase().includes(q) || String(n.country_name||'').toLowerCase().includes(q) || String(n.node_group||'').toLowerCase().includes(q))) return false;
      return true;
    });
    if(nodes.length===0){
      grid.innerHTML = '<div class="card" style="grid-column:1/-1;text-align:center;color:var(--sub);padding:32px">'+txt('暂无匹配的节点','No matching nodes')+'</div>';
    } else {
      grid.innerHTML = nodes.map(n=>{
        const on = n.status==='online';
        const cpu = Math.min(100, Math.max(0, Number(n.cpu_pct||0)));
        const mem = Math.min(100, Math.max(0, Number(n.mem_pct||0)));
        const dsk = Math.min(100, Math.max(0, Number(n.disk_pct||0)));
        const trf = Math.min(100, Math.max(0, Number(n.traffic_used_pct||0)));
        const specs = latest.show_specs && (n.os||n.arch) ? '<span class="badge">'+esc([n.os,n.arch].filter(Boolean).join(' · '))+'</span>' : '';
        const trfHtml = (latest.show_traffic && n.traffic_limit_bytes>0)
          ? '<div style="margin-top:2px"><div class="m-lbl"><span>'+txt('月流量','Traffic')+'</span><span>'+fmtBytes(n.traffic_used_bytes)+' / '+fmtBytes(n.traffic_limit_bytes)+' ('+trf.toFixed(0)+'%)</span></div><div class="track"><div class="'+barCls(trf)+'" style="width:'+trf.toFixed(1)+'%"></div></div></div>'
          : '';
        const spHtml = (latest.show_latency && Array.isArray(n.latency_targets) && n.latency_targets.length>0)
          ? '<div class="sparks">'+n.latency_targets.slice(0,3).map(t=>'<div class="sp-row"><span>'+esc(t.name)+'</span><span>'+sparkSVG(t.points)+'</span><span class="mono">'+Number(t.latest_ms||0).toFixed(0)+'ms / '+Number(t.loss_pct||0).toFixed(0)+'%</span></div>').join('')+'</div>'
          : '';
        return '<div class="card">'+
          '<div class="row"><div style="display:flex;align-items:center;gap:8px;min-width:0"><span class="dot '+(on?'on':'off')+'"></span><span>'+flag(n.country_code)+'</span><span class="nm">'+esc(n.name)+'</span></div><div style="display:flex;gap:6px;flex-shrink:0">'+(n.node_group?'<span class="badge">'+esc(n.node_group)+'</span>':'')+specs+'</div></div>'+
          '<div class="meters">'+
            '<div><div class="m-lbl"><span>CPU</span><span>'+cpu.toFixed(0)+'%</span></div><div class="track"><div class="'+barCls(cpu)+'" style="width:'+cpu.toFixed(1)+'%"></div></div></div>'+
            '<div><div class="m-lbl"><span>RAM</span><span>'+mem.toFixed(0)+'%</span></div><div class="track"><div class="'+barCls(mem)+'" style="width:'+mem.toFixed(1)+'%"></div></div></div>'+
            '<div><div class="m-lbl"><span>DISK</span><span>'+dsk.toFixed(0)+'%</span></div><div class="track"><div class="'+barCls(dsk)+'" style="width:'+dsk.toFixed(1)+'%"></div></div></div>'+
          '</div>'+
          '<div class="row mono" style="font-size:11px;color:var(--mu)"><span>↓ '+fmtBps(n.net_rx_bps)+'</span><span>↑ '+fmtBps(n.net_tx_bps)+'</span><span>Load '+Number(n.load1||0).toFixed(2)+'</span></div>'+
          trfHtml + spHtml +
        '</div>';
      }).join('');
    }
    document.getElementById('pw-foot').textContent = latest.footer || '';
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
  document.getElementById('pw-theme').onclick = ()=>{ root.dataset.theme = root.dataset.theme==='dark'?'light':'dark'; };

  pull();
  const sec = Math.max(3, Math.min(60, Number(root.dataset.refresh||5)));
  setInterval(pull, sec*1000);
})();`
