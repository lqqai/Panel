package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"panel/internal/agentcore/docker"
	"panel/internal/auth"
	"panel/internal/server/nodehub"
	"panel/internal/vault"
)

func formatGB(gb float64) string {
	return fmt.Sprintf("%.2f GiB", gb)
}

// ==================== MULTI-NODE OVERVIEW & BATCH OPS ====================

type NodeOverviewItem struct {
	nodehub.NodeInfo
	CPUPct            float64 `json:"cpu_pct"`
	MemPct            float64 `json:"mem_pct"`
	MemUsedBytes      uint64  `json:"mem_used_bytes"`
	MemTotalBytes     uint64  `json:"mem_total_bytes"`
	DiskPct           float64 `json:"disk_pct"`
	Load1             float64 `json:"load1"`
	NetRxBps          int64   `json:"net_rx_bps"`
	NetTxBps          int64   `json:"net_tx_bps"`
	UptimeText        string  `json:"uptime_text"`
	VirtType          string  `json:"virt_type,omitempty"`
	VirtProduct       string  `json:"virt_product,omitempty"`
	WebPort           int     `json:"web_port,omitempty"`
	PanelURL          string  `json:"panel_url,omitempty"`
	TrafficUsedBytes  int64   `json:"traffic_used_bytes"`
	TrafficLimitBytes int64   `json:"traffic_limit_bytes"`
	TrafficUsedPct    float64 `json:"traffic_used_pct"`
	TrafficCycleStart string  `json:"traffic_cycle_start,omitempty"`
	TrafficCycleEnd   string  `json:"traffic_cycle_end,omitempty"`
	DaysToExpire      *int    `json:"days_to_expire,omitempty"`
	MonthlyCostCNY    float64 `json:"monthly_cost_cny"`
}

func (s *Server) handleNodesOverview(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.hub.ListNodes()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	statsMap := make(map[string]nodehub.NodeMetricSnapshot)
	for _, st := range s.hub.NodeStats() {
		statsMap[st.NodeID] = st
	}
	localOv := s.mc.Overview()
	tlsEn, _, _ := s.tlsInfo()
	scheme := "http"
	if s.isHTTPSRequest(r) || tlsEn {
		scheme = "https"
	}
	entSuffix := ""
	if ent := strings.Trim(strings.TrimSpace(s.st.GetSetting("entrance_code")), "/"); ent != "" {
		entSuffix = "/" + ent
	}
	localWebPort, _ := strconv.Atoi(s.effectiveWebPort())

	p, _ := auth.GetPrincipal(r)
	out := make([]NodeOverviewItem, 0, len(nodes))
	for i := range nodes {
		if p != nil && !p.AllowsNode(nodes[i].ID) {
			continue
		}
		fillLocalNodeIP(r, &nodes[i])
		if cc, cn := s.lookupNodeGeo(nodes[i].PublicIP); cc != "" {
			nodes[i].CountryCode = cc
			nodes[i].CountryName = cn
		}
		item := NodeOverviewItem{NodeInfo: nodes[i]}
		if nodes[i].ExpireAt > 0 {
			d := daysUntil(nodes[i].ExpireAt, time.Now().Unix())
			item.DaysToExpire = &d
		}
		item.MonthlyCostCNY = monthlyCostCNY(nodes[i].RenewPrice, nodes[i].Currency, nodes[i].BillingCycle)
		if nodes[i].IsLocal {
			item.OS = localOv.OS
			item.Arch = localOv.Arch
			item.KernelVersion = localOv.Kernel
			item.CPUPct = localOv.Latest.CPUPct
			item.MemPct = localOv.Latest.MemPct
			item.MemUsedBytes = localOv.Latest.MemUsedBytes
			item.MemTotalBytes = localOv.Latest.MemTotalBytes
			item.DiskPct = localOv.DiskPct
			item.Load1 = localOv.Latest.Load1
			item.NetRxBps = int64(localOv.Latest.NetRxBps)
			item.NetTxBps = int64(localOv.Latest.NetTxBps)
			item.UptimeText = localOv.UptimeText
			item.VirtType = localOv.VirtType
			item.VirtProduct = localOv.VirtProduct
			item.WebPort = localWebPort
			if s.trf != nil {
				ts := s.trf.Summary()
				item.TrafficUsedBytes = ts.CountedBytes
				item.TrafficLimitBytes = ts.LimitBytes
				item.TrafficUsedPct = ts.UsedPct
				item.TrafficCycleStart = ts.CycleStart
				item.TrafficCycleEnd = ts.CycleEnd
			}
			applyAssetTrafficQuota(&item)
		} else {
			st, hasStat := statsMap[nodes[i].ID]
			if hasStat {
				item.CPUPct = st.CPUPct
				item.MemPct = st.MemPct
				item.DiskPct = st.DiskPct
				item.Load1 = st.Load1
				item.NetRxBps = st.NetRxBps
				item.NetTxBps = st.NetTxBps
				item.TrafficCycleStart = st.TrafficCycleStart
				item.TrafficCycleEnd = st.TrafficCycleEnd
			}
			item.TrafficUsedBytes, item.TrafficLimitBytes, item.TrafficUsedPct = resolveRemoteNodeTrafficQuota(nodes[i], st, hasStat)
			if wp := s.hub.NodeWebPort(nodes[i].ID); wp > 0 {
				item.WebPort = wp
				if ip := strings.TrimSpace(nodes[i].PublicIP); ip != "" {
					item.PanelURL = fmt.Sprintf("%s://%s%s", scheme, formatHostPortURL(ip, strconv.Itoa(wp)), entSuffix)
				}
			}
		}
		out = append(out, item)
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func runLocalCommand(command string, timeoutSec int) (int, string, int64) {
	if timeoutSec <= 0 || timeoutSec > 120 {
		timeoutSec = 30
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)
	defer cancel()
	start := time.Now()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-Command", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	out, err := cmd.CombinedOutput()
	dur := time.Since(start).Milliseconds()
	exitCode := 0
	if err != nil {
		exitCode = 1
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		}
		if len(out) == 0 {
			out = []byte(err.Error())
		}
	}
	return exitCode, string(out), dur
}

func (s *Server) handleHostExec(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Command    string `json:"command"`
		TimeoutSec int    `json:"timeout_sec"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Command) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "command is required")
		return
	}
	code, out, dur := runLocalCommand(req.Command, req.TimeoutSec)
	auth.WriteJSON(w, 200, 0, map[string]any{
		"exit_code":   code,
		"output":      out,
		"duration_ms": dur,
	}, "ok")
}

func (s *Server) handleNodesBatchExec(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		NodeIDs    []string `json:"node_ids"`
		Group      string   `json:"group"`
		Tag        string   `json:"tag"`
		Command    string   `json:"command"`
		TimeoutSec int      `json:"timeout_sec"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Command) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "command is required")
		return
	}
	req.NodeIDs = s.resolveTargetNodeIDs(req.NodeIDs, req.Group, req.Tag)
	if len(req.NodeIDs) == 0 {
		auth.WriteJSON(w, 400, 40001, nil, "no target nodes matched")
		return
	}
	type batchRes struct {
		NodeID     string `json:"node_id"`
		NodeName   string `json:"node_name"`
		OK         bool   `json:"ok"`
		ExitCode   int    `json:"exit_code"`
		Output     string `json:"output"`
		DurationMs int64  `json:"duration_ms"`
	}
	nodes, _ := s.hub.ListNodes()
	nameMap := make(map[string]string)
	for _, n := range nodes {
		nameMap[n.ID] = n.Name
	}

	results := make([]batchRes, len(req.NodeIDs))
	var wg sync.WaitGroup
	payload, _ := json.Marshal(map[string]any{"command": req.Command, "timeout_sec": req.TimeoutSec})
	for i, nid := range req.NodeIDs {
		wg.Add(1)
		go func(idx int, id string) {
			defer wg.Done()
			res := batchRes{NodeID: id, NodeName: nameMap[id]}
			if id == "local" {
				code, out, dur := runLocalCommand(req.Command, req.TimeoutSec)
				res.ExitCode = code
				res.Output = out
				res.DurationMs = dur
				res.OK = code == 0
			} else {
				start := time.Now()
				tmo := time.Duration(max(req.TimeoutSec+15, 30)) * time.Second
				hdrs := map[string]string{"Content-Type": "application/json", "X-Confirm-Action": "true"}
				resp, err := s.hub.ForwardWithOptions(r.Context(), id, http.MethodPost, "/api/v1/host/exec", hdrs, payload, tmo)
				res.DurationMs = time.Since(start).Milliseconds()
				if err != nil {
					res.ExitCode = -1
					res.Output = err.Error()
				} else {
					var env struct {
						Code int `json:"code"`
						Data struct {
							ExitCode   int    `json:"exit_code"`
							Output     string `json:"output"`
							DurationMs int64  `json:"duration_ms"`
						} `json:"data"`
						Message string `json:"message"`
					}
					if json.Unmarshal(resp.Body, &env) == nil && env.Code == 0 {
						res.ExitCode = env.Data.ExitCode
						res.Output = env.Data.Output
						res.DurationMs = env.Data.DurationMs
						res.OK = env.Data.ExitCode == 0
					} else {
						res.ExitCode = -1
						res.Output = string(resp.Body)
					}
				}
			}
			results[idx] = res
		}(i, nid)
	}
	wg.Wait()
	auth.WriteJSON(w, 200, 0, results, "ok")
}

func (s *Server) handleNodesBatchFile(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		NodeIDs  []string `json:"node_ids"`
		Group    string   `json:"group"`
		Tag      string   `json:"tag"`
		DestPath string   `json:"dest_path"`
		Content  string   `json:"content"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.DestPath) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "dest_path is required")
		return
	}
	req.NodeIDs = s.resolveTargetNodeIDs(req.NodeIDs, req.Group, req.Tag)
	if len(req.NodeIDs) == 0 {
		auth.WriteJSON(w, 400, 40001, nil, "no target nodes matched")
		return
	}
	type fileRes struct {
		NodeID string `json:"node_id"`
		OK     bool   `json:"ok"`
		Error  string `json:"error,omitempty"`
	}
	results := make([]fileRes, len(req.NodeIDs))
	p, _ := auth.GetPrincipal(r)
	actor := "admin"
	if p != nil {
		actor = p.Username
	}
	var wg sync.WaitGroup
	payload, _ := json.Marshal(map[string]string{"path": req.DestPath, "content": req.Content})
	for i, nid := range req.NodeIDs {
		wg.Add(1)
		go func(idx int, id string) {
			defer wg.Done()
			if id == "local" {
				err := s.fm.WriteText(req.DestPath, req.Content, actor)
				if err != nil {
					results[idx] = fileRes{NodeID: id, OK: false, Error: err.Error()}
				} else {
					results[idx] = fileRes{NodeID: id, OK: true}
				}
				return
			}
			resp, err := s.hub.Forward(id, http.MethodPut, "/api/v1/files/content", payload)
			if err != nil || resp.Status >= 400 {
				msg := ""
				if err != nil {
					msg = err.Error()
				} else {
					msg = string(resp.Body)
				}
				results[idx] = fileRes{NodeID: id, OK: false, Error: msg}
			} else {
				results[idx] = fileRes{NodeID: id, OK: true}
			}
		}(i, nid)
	}
	wg.Wait()
	auth.WriteJSON(w, 200, 0, results, "ok")
}

// ==================== DOCKER IMAGES / VOLUMES / NETWORKS / TEMPLATES ====================

func (s *Server) handlePullImage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Image string `json:"image"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if _, err := docker.ValidateImageRef(req.Image); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "docker_pull", "拉取镜像 "+req.Image, func(ctx context.Context, appendLog func(string)) error {
		return s.dm.PullImageStreamContext(ctx, req.Image, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleDeleteImage(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	force := r.URL.Query().Get("force") == "1"
	if err := s.dm.RemoveImage(r.PathValue("id"), force); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleExportImage(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if _, err := docker.ValidateImageRef(ref); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	fn := strings.NewReplacer("/", "_", ":", "_").Replace(ref) + ".tar"
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fn))
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if err := s.dm.ExportImage(ref, w); err != nil {
		http.Error(w, err.Error(), 500)
	}
}

func (s *Server) handleImportImage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2*1024*1024*1024)
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	defer f.Close()
	out, err := s.dm.ImportImage(f)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleListVolumes(w http.ResponseWriter, r *http.Request) {
	list, err := s.dm.ListVolumes()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCreateVolume(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string `json:"name"`
		Driver string `json:"driver"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.dm.CreateVolume(req.Name, req.Driver); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteVolume(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	force := r.URL.Query().Get("force") == "1"
	if err := s.dm.RemoveVolume(r.PathValue("name"), force); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListNetworks(w http.ResponseWriter, r *http.Request) {
	list, err := s.dm.ListNetworks()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCreateNetwork(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Driver   string `json:"driver"`
		Subnet   string `json:"subnet"`
		Gateway  string `json:"gateway"`
		Internal bool   `json:"internal"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.dm.CreateNetwork(req.Name, req.Driver, req.Subnet, req.Gateway, req.Internal); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteNetwork(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	if err := s.dm.RemoveNetwork(r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleSaveAppTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug          string `json:"slug"`
		Name          string `json:"name"`
		Category      string `json:"category"`
		Version       string `json:"version"`
		ComposeYAML   string `json:"compose_yaml"`
		EnvSchemaJSON string `json:"env_schema_json"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.ComposeYAML = strings.TrimSpace(req.ComposeYAML)
	if req.Name == "" || req.ComposeYAML == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name and compose_yaml are required")
		return
	}
	if req.Slug == "" {
		req.Slug = strings.ToLower(strings.ReplaceAll(req.Name, " ", "-")) + "-" + vault.RandomHex(3)
	}
	if req.Category == "" {
		req.Category = "自定义"
	}
	if req.Version == "" {
		req.Version = "custom"
	}
	envSchema := strings.TrimSpace(req.EnvSchemaJSON)
	if envSchema == "" {
		envSchema = "[]"
	} else {
		var tmp []map[string]any
		if json.Unmarshal([]byte(envSchema), &tmp) != nil {
			auth.WriteJSON(w, 400, 40001, nil, "env_schema_json must be a JSON array")
			return
		}
	}
	now := time.Now().Unix()
	id := newID("tpl")
	_, err := s.st.DB.Exec(`INSERT INTO app_templates(id, slug, name, category, version, compose_yaml, env_schema_json, is_builtin, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)
		ON CONFLICT(slug) DO UPDATE SET name=excluded.name, category=excluded.category, version=excluded.version, compose_yaml=excluded.compose_yaml, env_schema_json=excluded.env_schema_json, updated_at=excluded.updated_at WHERE app_templates.is_builtin=0`,
		id, req.Slug, req.Name, req.Category, req.Version, req.ComposeYAML, envSchema, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id, "slug": req.Slug}, "ok")
}

func (s *Server) handleDeleteAppTemplate(w http.ResponseWriter, r *http.Request) {
	res, err := s.st.DB.Exec(`DELETE FROM app_templates WHERE id=? AND is_builtin=0`, r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		auth.WriteJSON(w, 400, 40001, nil, "cannot delete built-in or missing template")
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

