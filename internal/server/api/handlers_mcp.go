package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"panel/internal/agentcore/logs"
	"panel/internal/auth"
	"panel/internal/server/mcp"
)

func (s *Server) registerMCPRoutes(reg func(string, http.HandlerFunc)) {
	reg("POST /api/v1/mcp", s.handleMCPRequest)
}

func (s *Server) mcpToolDefsForPrincipal(p *auth.Principal) []mcp.ToolDef {
	all := []mcp.ToolDef{
		{Name: "panel_fleet_overview", Description: "List all accessible nodes with online status and metrics", ReadOnly: true, Module: "nodes", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}},
		{Name: "panel_node_metrics", Description: "Get local node CPU/memory/disk/hardware metrics", ReadOnly: true, Module: "dashboard", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}},
		{Name: "panel_list_containers", Description: "List Docker containers on local node", ReadOnly: true, Module: "containers", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}},
		{Name: "panel_container_action", Description: "Start/stop/restart a container (requires write perm and confirm:true)", ReadOnly: false, Module: "containers", InputSchema: map[string]any{"type": "object", "required": []string{"container", "action", "confirm"}, "properties": map[string]any{"container": map[string]any{"type": "string"}, "action": map[string]any{"type": "string", "enum": []string{"start", "stop", "restart"}}, "confirm": map[string]any{"type": "boolean"}}}},
		{Name: "panel_list_websites", Description: "List configured websites", ReadOnly: true, Module: "websites", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}},
		{Name: "panel_list_alerts", Description: "List recent alert events", ReadOnly: true, Module: "monitors", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"limit": map[string]any{"type": "integer"}}}},
		{Name: "panel_search_logs", Description: "Search unified local logs", ReadOnly: true, Module: "monitors", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}}}},
		{Name: "panel_list_backups", Description: "List recent backup records", ReadOnly: true, Module: "backups", InputSchema: map[string]any{"type": "object", "properties": map[string]any{}}},
	}
	out := make([]mcp.ToolDef, 0, len(all))
	for _, t := range all {
		act := "read"
		if !t.ReadOnly {
			act = "write"
		}
		if p != nil && p.HasPerm(t.Module, act) {
			out = append(out, t)
		}
	}
	return out
}

func (s *Server) handleMCPRequest(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.GetPrincipal(r)
	if !ok {
		auth.WriteJSON(w, http.StatusUnauthorized, 40101, nil, "unauthorized")
		return
	}
	var req mcp.JSONRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(mcp.JSONRPCResponse{JSONRPC: "2.0", Error: &struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{Code: -32700, Message: "parse error"}})
		return
	}
	tools := s.mcpToolDefsForPrincipal(p)
	resources := []mcp.ResourceDef{
		{URI: "panel://nodes", Name: "Nodes", Description: "Cluster node inventory", MimeType: "application/json"},
		{URI: "panel://alerts/recent", Name: "Recent Alerts", Description: "Latest 20 alert events", MimeType: "application/json"},
	}
	resp := mcp.Handle(r.Context(), req, mcp.Handlers{
		Tools:     tools,
		Resources: resources,
		CallTool: func(ctx context.Context, name string, args map[string]any) (any, error) {
			return s.execMCPTool(ctx, r, p, name, args)
		},
		ReadResource: func(ctx context.Context, uri string) (string, error) {
			switch uri {
			case "panel://nodes":
				nodes, err := s.hub.ListNodes()
				if err != nil {
					return "", err
				}
				b, _ := json.MarshalIndent(nodes, "", "  ")
				return string(b), nil
			case "panel://alerts/recent":
				rows, err := s.st.DB.Query(`SELECT id, node_id, category, level, title, message, created_at FROM alert_events ORDER BY id DESC LIMIT 20`)
				if err != nil {
					return "", err
				}
				defer rows.Close()
				items := make([]map[string]any, 0)
				for rows.Next() {
					var id, ca int64
					var nid, cat, lvl, title, msg string
					if rows.Scan(&id, &nid, &cat, &lvl, &title, &msg, &ca) == nil {
						items = append(items, map[string]any{"id": id, "node_id": nid, "category": cat, "level": lvl, "title": title, "message": msg, "created_at": ca})
					}
				}
				b, _ := json.MarshalIndent(items, "", "  ")
				return string(b), nil
			default:
				return "", fmt.Errorf("unknown resource: %s", uri)
			}
		},
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) execMCPTool(ctx context.Context, r *http.Request, p *auth.Principal, name string, args map[string]any) (any, error) {
	switch name {
	case "panel_fleet_overview":
		return s.hub.ListNodes()
	case "panel_node_metrics":
		return s.mc.Overview(), nil
	case "panel_list_containers":
		if !s.dm.Available() {
			return map[string]any{"available": false, "items": []any{}}, nil
		}
		return s.dm.ListContainers()
	case "panel_container_action":
		if !p.HasPerm("containers", "write") {
			return nil, errors.New("forbidden: containers:write required")
		}
		confirmed, _ := args["confirm"].(bool)
		if !confirmed {
			return nil, errors.New("confirm:true is required for write actions")
		}
		cname, _ := args["container"].(string)
		action, _ := args["action"].(string)
		if cname == "" || (action != "start" && action != "stop" && action != "restart") {
			return nil, errors.New("invalid container or action")
		}
		err := s.dm.ContainerAction(cname, action)
		out := "ok"
		if err != nil {
			out = err.Error()
		}
		s.st.WriteAudit(p.UserID, p.Username, "operation", "local", "mcp", "container_"+action, cname, s.authSvc.ClientIP(r), "panel-mcp", 200, 0, out)
		return map[string]any{"output": out}, err
	case "panel_list_websites":
		return s.wm.List()
	case "panel_list_alerts":
		limit := 20
		if v, ok := args["limit"].(float64); ok && v > 0 && v <= 100 {
			limit = int(v)
		}
		rows, err := s.st.DB.Query(`SELECT id, node_id, category, level, title, message, created_at FROM alert_events ORDER BY id DESC LIMIT ?`, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]map[string]any, 0)
		for rows.Next() {
			var id, ca int64
			var nid, cat, lvl, title, msg string
			if rows.Scan(&id, &nid, &cat, &lvl, &title, &msg, &ca) == nil {
				out = append(out, map[string]any{"id": id, "node_id": nid, "category": cat, "level": lvl, "title": title, "message": msg, "created_at": ca})
			}
		}
		return out, nil
	case "panel_search_logs":
		kw, _ := args["q"].(string)
		lim := 50
		if v, ok := args["limit"].(float64); ok && v > 0 && v <= 200 {
			lim = int(v)
		}
		return logService().Search(ctx, logs.Query{Keyword: strings.TrimSpace(kw), Limit: lim}), nil
	case "panel_list_backups":
		rows, err := s.st.DB.Query(`SELECT id, category, source_name, size_bytes, status, created_at FROM backup_records ORDER BY created_at DESC LIMIT 30`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]map[string]any, 0)
		for rows.Next() {
			var id, cat, src, st string
			var sz, ca int64
			if rows.Scan(&id, &cat, &src, &sz, &st, &ca) == nil {
				out = append(out, map[string]any{"id": id, "category": cat, "source_name": src, "size_bytes": sz, "status": st, "created_at": ca})
			}
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}
