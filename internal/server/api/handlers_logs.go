package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"panel/internal/agentcore/logs"
	"panel/internal/auth"
	"panel/internal/server/nodehub"
)

const (
	logSearchTimeout    = 10 * time.Second
	logFleetNodeTimeout = 12 * time.Second
	logFleetMaxWindow   = 1000 // offset + limit for the cross-node aggregation
)

var logService = sync.OnceValue(logs.NewService)

// registerLogRoutes wires the unified log center. All routes are read-only.
//
//   - /api/v1/logs/*     node scoped (served locally or proxied through withNodeProxy)
//   - /api/v1/fleet/logs master only: fans out to every online node and merges by time
func (s *Server) registerLogRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/logs/sources", s.handleLogSources)
	reg("GET /api/v1/logs/search", s.handleLogSearch)
	reg("GET /api/v1/fleet/logs", s.handleFleetLogs)
}

// logRequestRestrictions derives the access restrictions of the caller:
// read-only roles may not read panel service logs and get secrets redacted,
// container-scoped roles may only read their containers.
func logRequestRestrictions(r *http.Request) (viewer bool, scope []string) {
	if p, ok := auth.GetPrincipal(r); ok && p != nil && p.IsViewer() {
		viewer = true
	} else if strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		viewer = true
	}
	return viewer, requestAllowedContainers(r)
}

func redactLogEntries(items []logs.Entry) {
	for i := range items {
		items[i].Message = redactLogSecrets(items[i].Message)
	}
}

func (s *Server) handleLogSources(w http.ResponseWriter, r *http.Request) {
	viewer, scope := logRequestRestrictions(r)
	ctx, cancel := context.WithTimeout(r.Context(), logSearchTimeout)
	defer cancel()
	res := logService().ListSources(ctx, logs.ListOptions{ExcludeSensitive: viewer, ContainerScope: scope})
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleLogSearch(w http.ResponseWriter, r *http.Request) {
	q, err := logs.ParseQuery(r.URL.Query(), time.Now())
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	viewer, scope := logRequestRestrictions(r)
	q.ExcludeSensitive = viewer
	q.ContainerScope = scope
	ctx, cancel := context.WithTimeout(r.Context(), logSearchTimeout)
	defer cancel()
	res := logService().Search(ctx, q)
	if viewer {
		redactLogEntries(res.Items)
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

// fleetNodeLogQuery builds the query string forwarded to every node: the caller's
// filters are kept, node selectors are dropped and the window is widened to
// offset+limit so the master can merge and page globally.
func fleetNodeLogQuery(v url.Values, window int) string {
	nv := url.Values{}
	for k, vals := range v {
		switch k {
		case "node_id", "node_ids", "limit", "offset":
			continue
		}
		nv[k] = append([]string(nil), vals...)
	}
	nv.Set("limit", strconv.Itoa(window))
	nv.Set("offset", "0")
	return nv.Encode()
}

type fleetNodeLogs struct {
	NodeID   string
	NodeName string
	Res      logs.Result
	Err      string
}

// mergeFleetLogs tags per-node results with their node, sorts every entry by
// time (newest first) and returns the requested page.
func mergeFleetLogs(parts []fleetNodeLogs, offset, limit int) map[string]any {
	var all []logs.Entry
	notices := make([]logs.Notice, 0)
	errs := make([]map[string]string, 0)
	nodes := make([]map[string]any, 0, len(parts))
	total := 0
	truncated := false
	for _, p := range parts {
		if p.Err != "" {
			errs = append(errs, map[string]string{"node_id": p.NodeID, "node_name": p.NodeName, "error": p.Err})
			continue
		}
		for _, e := range p.Res.Items {
			e.NodeID, e.NodeName = p.NodeID, p.NodeName
			all = append(all, e)
		}
		for _, n := range p.Res.Notices {
			n.NodeID, n.NodeName = p.NodeID, p.NodeName
			notices = append(notices, n)
		}
		total += p.Res.Total
		truncated = truncated || p.Res.Truncated
		nodes = append(nodes, map[string]any{
			"node_id": p.NodeID, "node_name": p.NodeName, "total": p.Res.Total, "supported": p.Res.Supported,
		})
	}
	logs.SortEntries(all)
	page, cut := logs.CapOutput(logs.Page(all, offset, limit), logs.MaxMessageBytes, logs.MaxOutputBytes)
	return map[string]any{
		"items":     page,
		"total":     total,
		"limit":     limit,
		"offset":    offset,
		"truncated": truncated || cut,
		"notices":   notices,
		"errors":    errs,
		"nodes":     nodes,
	}
}

func (s *Server) handleFleetLogs(w http.ResponseWriter, r *http.Request) {
	if s.isAgentMode {
		auth.WriteJSON(w, http.StatusNotFound, 40404, nil, "fleet logs are only available on the master")
		return
	}
	rawQuery := r.URL.Query()
	q, err := logs.ParseQuery(rawQuery, time.Now())
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	window := q.Offset + q.Limit
	if window > logFleetMaxWindow {
		auth.WriteJSON(w, 400, 40001, nil, fmt.Sprintf("offset + limit must not exceed %d for fleet queries", logFleetMaxWindow))
		return
	}

	nodes := s.fleetOnlineNodesFor(r)
	if want := splitNodeIDs(rawQuery["node_ids"]); len(want) > 0 {
		filtered := nodes[:0:0]
		for _, n := range nodes {
			if want[n.ID] {
				filtered = append(filtered, n)
			}
		}
		nodes = filtered
	}

	principal, _ := auth.GetPrincipal(r)
	viewer, _ := logRequestRestrictions(r)
	nodeQuery := fleetNodeLogQuery(rawQuery, window)
	localQuery := q
	localQuery.Limit, localQuery.Offset = window, 0

	parts := make([]fleetNodeLogs, len(nodes))
	var wg sync.WaitGroup
	for i, n := range nodes {
		wg.Add(1)
		go func(i int, node nodehub.NodeInfo) {
			defer wg.Done()
			part := fleetNodeLogs{NodeID: node.ID, NodeName: node.Name}
			var scope []string
			if principal != nil {
				scope = principal.AllowedContainersForNode(node.ID)
			}
			if node.IsLocal {
				lq := localQuery
				lq.ExcludeSensitive = viewer
				lq.ContainerScope = scope
				ctx, cancel := context.WithTimeout(r.Context(), logSearchTimeout)
				defer cancel()
				part.Res = logService().Search(ctx, lq)
				if viewer {
					redactLogEntries(part.Res.Items)
				}
				parts[i] = part
				return
			}
			headers := map[string]string{}
			if principal != nil {
				headers["X-Panel-Role"] = auth.NormalizeRole(principal.Role)
			}
			if len(scope) > 0 {
				headers["X-Panel-Container-Scope"] = strings.Join(scope, ",")
			}
			ctx, cancel := context.WithTimeout(r.Context(), logFleetNodeTimeout)
			defer cancel()
			resp, ferr := s.hub.ForwardWithOptions(ctx, node.ID, http.MethodGet, "/api/v1/logs/search?"+nodeQuery, headers, nil, logFleetNodeTimeout)
			switch {
			case ferr != nil:
				part.Err = ferr.Error()
			case resp.Status == http.StatusNotFound:
				part.Err = "node agent does not support the log center, please upgrade the agent"
			case resp.Status >= 400 || resp.Error != "":
				part.Err = fmt.Sprintf("HTTP %d %s", resp.Status, resp.Error)
			default:
				var env struct {
					Data logs.Result `json:"data"`
				}
				if jerr := json.Unmarshal(resp.Body, &env); jerr != nil {
					part.Err = "invalid response from node"
				} else {
					part.Res = env.Data
				}
			}
			parts[i] = part
		}(i, n)
	}
	wg.Wait()
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].NodeName < parts[j].NodeName })
	auth.WriteJSON(w, 200, 0, mergeFleetLogs(parts, q.Offset, q.Limit), "ok")
}

func splitNodeIDs(vals []string) map[string]bool {
	out := map[string]bool{}
	for _, v := range vals {
		for _, part := range strings.Split(v, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out[p] = true
			}
		}
	}
	return out
}
