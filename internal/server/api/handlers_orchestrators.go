package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"panel/internal/agentcore/k3s"
	"panel/internal/agentcore/orchexec"
	"panel/internal/agentcore/podman"
	"panel/internal/agentcore/swarm"
	"panel/internal/auth"
)

// ==================== ORCHESTRATORS: runtime (Docker/Podman) · Swarm · K3s ====================
//
// All routes are node-level: the master proxies them to the target agent via X-Node-ID exactly
// like /api/v1/docker/*. Missing runtimes yield structured "unavailable" payloads, never 500.

var (
	orchSwarm = swarm.NewManager()
	orchK3s   = k3s.NewManager()

	orchFallbackOnce sync.Once
	orchFallback     *podman.Resolver
)

func (s *Server) registerOrchestratorRoutes(reg func(string, http.HandlerFunc)) {
	// Runtime abstraction (docker | podman)
	reg("GET /api/v1/runtime/info", s.handleRuntimeInfo)
	reg("PUT /api/v1/runtime/preference", s.handleRuntimePreference)

	// Docker Swarm
	reg("GET /api/v1/swarm/status", s.handleSwarmStatus)
	reg("GET /api/v1/swarm/nodes", s.handleSwarmNodes)
	reg("GET /api/v1/swarm/services", s.handleSwarmServices)
	reg("GET /api/v1/swarm/tasks", s.handleSwarmTasks)
	reg("POST /api/v1/swarm/services/{name}/scale", s.handleSwarmScale)
	reg("POST /api/v1/swarm/services/{name}/restart", s.handleSwarmRestart)
	reg("GET /api/v1/swarm/services/{name}/logs", s.handleSwarmLogs)
	reg("DELETE /api/v1/swarm/services/{name}", s.handleSwarmRemoveService)
	reg("GET /api/v1/swarm/stacks", s.handleSwarmStacks)
	reg("POST /api/v1/swarm/stacks", s.handleSwarmStackDeploy)
	reg("DELETE /api/v1/swarm/stacks/{name}", s.handleSwarmStackRemove)

	// K3s
	reg("GET /api/v1/k3s/status", s.handleK3sStatus)
	reg("POST /api/v1/k3s/install", s.handleK3sInstall)
	reg("GET /api/v1/k3s/overview", s.handleK3sOverview)
	reg("GET /api/v1/k3s/resources", s.handleK3sResources)
	reg("GET /api/v1/k3s/pods/{namespace}/{name}/logs", s.handleK3sPodLogs)
	reg("DELETE /api/v1/k3s/pods/{namespace}/{name}", s.handleK3sDeletePod)
	reg("POST /api/v1/k3s/deployments/{namespace}/{name}/scale", s.handleK3sScale)
	reg("POST /api/v1/k3s/deployments/{namespace}/{name}/restart", s.handleK3sRestart)
	reg("POST /api/v1/k3s/apply", s.handleK3sApply)
}

// ---------------------------------------------------------------- shared helpers

func (s *Server) runtimeResolver() *podman.Resolver {
	if r := podman.Default(); r != nil {
		return r
	}
	orchFallbackOnce.Do(func() { orchFallback = podman.NewResolver(nil, s.st, podman.DefaultProbe()) })
	return orchFallback
}

// orchDenyScoped blocks principals limited to specific containers: swarm/k3s are cluster wide.
func orchDenyScoped(w http.ResponseWriter, r *http.Request) bool {
	if scope := requestAllowedContainers(r); len(scope) > 0 {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "orchestrator APIs are not available to container-scoped grants")
		return true
	}
	return false
}

func (s *Server) orchAudit(r *http.Request, module, action, target string) {
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", module, action, target, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
}

// orchFail maps orchestrator errors to HTTP: unavailable runtime → 409, everything else → 400.
func orchFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, swarm.ErrNotActive), errors.Is(err, swarm.ErrNotManager), errors.Is(err, k3s.ErrNotReady), orchexec.IsNotInstalled(err):
		auth.WriteJSON(w, http.StatusConflict, 40901, nil, err.Error())
	default:
		auth.WriteJSON(w, http.StatusBadRequest, 40001, nil, err.Error())
	}
}

// decodeOptionalBody decodes JSON but treats an empty body as "no fields".
func decodeOptionalBody(r *http.Request, dst any) error {
	if err := decodeBody(r, dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func queryInt(r *http.Request, key string, def int) int {
	if v := strings.TrimSpace(r.URL.Query().Get(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// ---------------------------------------------------------------- runtime info / preference

type runtimeInfoResp struct {
	podman.Info
	Swarm swarm.Status `json:"swarm"`
	K3s   k3s.Status   `json:"k3s"`
}

func (s *Server) buildRuntimeInfo(ctx context.Context) runtimeInfoResp {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	res := s.runtimeResolver()
	info := res.Info(ctx)
	out := runtimeInfoResp{Info: info}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		out.Swarm = s.swarmStatusFor(ctx, info)
	}()
	go func() {
		defer wg.Done()
		out.K3s = orchK3s.Detect(ctx)
	}()
	wg.Wait()
	return out
}

// swarmStatusFor avoids touching the docker CLI when Docker is not the usable runtime.
func (s *Server) swarmStatusFor(ctx context.Context, info podman.Info) swarm.Status {
	if info.Active == podman.RuntimePodman {
		return swarm.Status{Installed: true, State: swarm.StateUnsupported, ReasonCode: "podman_runtime"}
	}
	for _, rt := range info.Runtimes {
		if rt.Name == podman.RuntimeDocker && !rt.Available && runtime.GOOS == "linux" {
			return swarm.Status{Installed: rt.Installed, State: swarm.StateUnavailable, ReasonCode: rt.ReasonCode}
		}
	}
	return orchSwarm.Detect(ctx)
}

func (s *Server) handleRuntimeInfo(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, s.buildRuntimeInfo(r.Context()), "ok")
}

func (s *Server) handleRuntimePreference(w http.ResponseWriter, r *http.Request) {
	if orchDenyScoped(w, r) {
		return
	}
	var req struct {
		Runtime string `json:"runtime"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	pref, err := s.runtimeResolver().SetPreference(req.Runtime)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	s.orchAudit(r, "docker", "runtime_preference", pref)
	auth.WriteJSON(w, 200, 0, s.buildRuntimeInfo(r.Context()), "ok")
}
