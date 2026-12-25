package api

import (
	"context"
	"net/http"
	"runtime"
	"strings"

	"panel/internal/agentcore/k3s"
	"panel/internal/auth"
	"panel/internal/server/tasks"
)

// ==================== ORCHESTRATORS: K3s ====================

// k3sReadGuard answers 200 {available:false} (never 500) when k3s/kubectl is not usable.
func (s *Server) k3sReadGuard(w http.ResponseWriter, r *http.Request) bool {
	if orchDenyScoped(w, r) {
		return false
	}
	if orchK3s.Available() {
		return true
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"available": false, "status": orchK3s.Detect(r.Context()), "items": []any{}}, "ok")
	return false
}

func (s *Server) handleK3sStatus(w http.ResponseWriter, r *http.Request) {
	if orchDenyScoped(w, r) {
		return
	}
	auth.WriteJSON(w, 200, 0, orchK3s.Detect(r.Context()), "ok")
}

func (s *Server) handleK3sInstall(w http.ResponseWriter, r *http.Request) {
	if orchDenyScoped(w, r) || !auth.RequireConfirm(w, r) {
		return
	}
	if runtime.GOOS != "linux" {
		auth.WriteJSON(w, http.StatusBadRequest, 40001, nil, "K3s installation is only supported on Linux")
		return
	}
	var req struct {
		Version string `json:"version"`
	}
	if err := decodeOptionalBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if st := orchK3s.Detect(r.Context()); st.Installed {
		auth.WriteJSON(w, http.StatusConflict, 40901, nil, "k3s is already installed on this node")
		return
	}
	region := s.st.GetSetting("network_region")
	script, err := k3s.InstallScript(region, req.Version)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "install_k3s", "安装 K3s", func(ctx context.Context, appendLog func(string)) error {
		mirror := "global"
		if strings.EqualFold(region, "cn") {
			mirror = "cn (INSTALL_K3S_MIRROR=cn)"
		}
		appendLog("[panel] installing k3s, network_region=" + mirror + "\n")
		return tasks.RunShellStreamContext(ctx, script, appendLog)
	})
	s.orchAudit(r, "k3s", "install", strings.TrimSpace(req.Version))
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleK3sOverview(w http.ResponseWriter, r *http.Request) {
	if !s.k3sReadGuard(w, r) {
		return
	}
	ov, err := orchK3s.Overview(r.Context())
	if err != nil {
		orchFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"available": true, "overview": ov}, "ok")
}

func (s *Server) handleK3sResources(w http.ResponseWriter, r *http.Request) {
	if !s.k3sReadGuard(w, r) {
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	ns := strings.TrimSpace(r.URL.Query().Get("namespace"))
	items, err := orchK3s.List(r.Context(), kind, ns)
	if err != nil {
		orchFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"available": true, "kind": kind, "namespace": ns, "items": items}, "ok")
}

func (s *Server) handleK3sPodLogs(w http.ResponseWriter, r *http.Request) {
	if orchDenyScoped(w, r) {
		return
	}
	q := r.URL.Query()
	logs, err := orchK3s.PodLogs(r.Context(), r.PathValue("namespace"), r.PathValue("name"), q.Get("container"), queryInt(r, "tail", 200), q.Get("previous") == "1")
	if err != nil {
		orchFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"logs": logs}, "ok")
}

func (s *Server) handleK3sDeletePod(w http.ResponseWriter, r *http.Request) {
	if orchDenyScoped(w, r) || !auth.RequireConfirm(w, r) {
		return
	}
	ns, name := r.PathValue("namespace"), r.PathValue("name")
	out, err := orchK3s.DeletePod(r.Context(), ns, name)
	if err != nil {
		orchFail(w, err)
		return
	}
	s.orchAudit(r, "k3s", "pod_delete", ns+"/"+name)
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleK3sScale(w http.ResponseWriter, r *http.Request) {
	if orchDenyScoped(w, r) {
		return
	}
	var req struct {
		Replicas *int `json:"replicas"`
	}
	if err := decodeBody(r, &req); err != nil || req.Replicas == nil {
		auth.WriteJSON(w, 400, 40001, nil, "replicas is required")
		return
	}
	ns, name := r.PathValue("namespace"), r.PathValue("name")
	out, err := orchK3s.ScaleDeployment(r.Context(), ns, name, *req.Replicas)
	if err != nil {
		orchFail(w, err)
		return
	}
	s.orchAudit(r, "k3s", "deployment_scale", ns+"/"+name)
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleK3sRestart(w http.ResponseWriter, r *http.Request) {
	if orchDenyScoped(w, r) {
		return
	}
	ns, name := r.PathValue("namespace"), r.PathValue("name")
	out, err := orchK3s.RestartDeployment(r.Context(), ns, name)
	if err != nil {
		orchFail(w, err)
		return
	}
	s.orchAudit(r, "k3s", "deployment_restart", ns+"/"+name)
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

// handleK3sApply runs `kubectl apply --dry-run=server` first. With dry_run=true it stops there;
// otherwise (X-Confirm-Action required) it applies only if the server-side precheck passed.
func (s *Server) handleK3sApply(w http.ResponseWriter, r *http.Request) {
	if orchDenyScoped(w, r) {
		return
	}
	var req struct {
		YAML      string `json:"yaml"`
		Namespace string `json:"namespace"`
		DryRun    bool   `json:"dry_run"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if !req.DryRun && !auth.RequireConfirm(w, r) {
		return
	}
	res, err := orchK3s.Apply(r.Context(), req.YAML, req.Namespace, req.DryRun)
	if err != nil {
		if res.DryRunOutput != "" || res.Output != "" {
			auth.WriteJSON(w, http.StatusBadRequest, 40001, res, err.Error())
			return
		}
		orchFail(w, err)
		return
	}
	if !req.DryRun {
		s.orchAudit(r, "k3s", "apply", strings.TrimSpace(req.Namespace))
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}
