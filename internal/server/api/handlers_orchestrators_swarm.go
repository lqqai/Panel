package api

import (
	"net/http"
	"strings"

	"panel/internal/agentcore/swarm"
	"panel/internal/auth"
)

// ==================== ORCHESTRATORS: Docker Swarm ====================

func (s *Server) swarmPodmanActive(r *http.Request) bool {
	return s.runtimeResolver().Info(r.Context()).Active == "podman"
}

func (s *Server) swarmStatus(r *http.Request) swarm.Status {
	return s.swarmStatusFor(r.Context(), s.runtimeResolver().Info(r.Context()))
}

// swarmReadGuard writes a structured "unavailable" payload (HTTP 200) and returns false unless
// this node is an active swarm manager.
func (s *Server) swarmReadGuard(w http.ResponseWriter, r *http.Request) bool {
	if orchDenyScoped(w, r) {
		return false
	}
	st := s.swarmStatus(r)
	if st.Active() && st.IsManager {
		return true
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"available": false, "status": st, "items": []any{}}, "ok")
	return false
}

func (s *Server) swarmWriteGuard(w http.ResponseWriter, r *http.Request) bool {
	if orchDenyScoped(w, r) {
		return false
	}
	if s.swarmPodmanActive(r) {
		auth.WriteJSON(w, http.StatusConflict, 40901, nil, "Docker Swarm is not supported while Podman is the active runtime")
		return false
	}
	return true
}

func (s *Server) handleSwarmStatus(w http.ResponseWriter, r *http.Request) {
	if orchDenyScoped(w, r) {
		return
	}
	auth.WriteJSON(w, 200, 0, s.swarmStatus(r), "ok")
}

func (s *Server) handleSwarmNodes(w http.ResponseWriter, r *http.Request) {
	if !s.swarmReadGuard(w, r) {
		return
	}
	items, err := orchSwarm.ListNodes(r.Context())
	if err != nil {
		orchFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"available": true, "items": items}, "ok")
}

func (s *Server) handleSwarmServices(w http.ResponseWriter, r *http.Request) {
	if !s.swarmReadGuard(w, r) {
		return
	}
	items, err := orchSwarm.ListServices(r.Context())
	if err != nil {
		orchFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"available": true, "items": items}, "ok")
}

func (s *Server) handleSwarmTasks(w http.ResponseWriter, r *http.Request) {
	if !s.swarmReadGuard(w, r) {
		return
	}
	items, err := orchSwarm.ListTasks(r.Context(), strings.TrimSpace(r.URL.Query().Get("service")))
	if err != nil {
		orchFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"available": true, "items": items}, "ok")
}

func (s *Server) handleSwarmScale(w http.ResponseWriter, r *http.Request) {
	if !s.swarmWriteGuard(w, r) {
		return
	}
	var req struct {
		Replicas *int `json:"replicas"`
	}
	if err := decodeBody(r, &req); err != nil || req.Replicas == nil {
		auth.WriteJSON(w, 400, 40001, nil, "replicas is required")
		return
	}
	name := r.PathValue("name")
	out, err := orchSwarm.Scale(r.Context(), name, *req.Replicas)
	if err != nil {
		orchFail(w, err)
		return
	}
	s.orchAudit(r, "swarm", "service_scale", name)
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleSwarmRestart(w http.ResponseWriter, r *http.Request) {
	if !s.swarmWriteGuard(w, r) {
		return
	}
	name := r.PathValue("name")
	out, err := orchSwarm.Restart(r.Context(), name)
	if err != nil {
		orchFail(w, err)
		return
	}
	s.orchAudit(r, "swarm", "service_restart", name)
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleSwarmLogs(w http.ResponseWriter, r *http.Request) {
	if !s.swarmWriteGuard(w, r) { // read-only op, but needs the same podman/scope checks
		return
	}
	logs, err := orchSwarm.Logs(r.Context(), r.PathValue("name"), queryInt(r, "tail", 200))
	if err != nil {
		orchFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"logs": logs}, "ok")
}

func (s *Server) handleSwarmRemoveService(w http.ResponseWriter, r *http.Request) {
	if !s.swarmWriteGuard(w, r) || !auth.RequireConfirm(w, r) {
		return
	}
	name := r.PathValue("name")
	if err := orchSwarm.Remove(r.Context(), name); err != nil {
		orchFail(w, err)
		return
	}
	s.orchAudit(r, "swarm", "service_remove", name)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleSwarmStacks(w http.ResponseWriter, r *http.Request) {
	if !s.swarmReadGuard(w, r) {
		return
	}
	items, err := orchSwarm.ListStacks(r.Context())
	if err != nil {
		orchFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"available": true, "items": items}, "ok")
}

func (s *Server) handleSwarmStackDeploy(w http.ResponseWriter, r *http.Request) {
	if !s.swarmWriteGuard(w, r) || !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Name         string   `json:"name"`
		ComposeYAML  string   `json:"compose_yaml"`
		Env          []string `json:"env"`
		Prune        bool     `json:"prune"`
		RegistryAuth bool     `json:"with_registry_auth"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	out, err := orchSwarm.DeployStack(r.Context(), swarm.StackDeploySpec{
		Name: req.Name, ComposeYAML: req.ComposeYAML, Env: req.Env, Prune: req.Prune, RegistryAuth: req.RegistryAuth,
	})
	if err != nil {
		if strings.TrimSpace(out) != "" {
			auth.WriteJSON(w, http.StatusBadRequest, 40001, map[string]string{"output": out}, err.Error())
			return
		}
		orchFail(w, err)
		return
	}
	s.orchAudit(r, "swarm", "stack_deploy", strings.TrimSpace(req.Name))
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleSwarmStackRemove(w http.ResponseWriter, r *http.Request) {
	if !s.swarmWriteGuard(w, r) || !auth.RequireConfirm(w, r) {
		return
	}
	name := r.PathValue("name")
	out, err := orchSwarm.RemoveStack(r.Context(), name)
	if err != nil {
		orchFail(w, err)
		return
	}
	s.orchAudit(r, "swarm", "stack_remove", name)
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}
