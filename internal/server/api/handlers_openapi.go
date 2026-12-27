package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"panel/internal/agentcore/logs"
	"panel/internal/auth"
)

func (s *Server) registerExtraSystemRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/system/openapi.yaml", s.handleGetOpenAPIYAML)
	reg("POST /api/v1/ai/chat/tools", s.handleAIChatWithTools)
}

func (s *Server) handleGetOpenAPIYAML(w http.ResponseWriter, r *http.Request) {
	candidates := []string{
		filepath.Join("docs", "openapi.yaml"),
		filepath.Join("..", "..", "..", "docs", "openapi.yaml"),
		"/opt/panel/docs/openapi.yaml",
	}
	for _, p := range candidates {
		if b, err := os.ReadFile(p); err == nil {
			w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
			_, _ = w.Write(b)
			return
		}
	}
	auth.WriteJSON(w, 404, 40404, nil, "openapi.yaml not found on disk")
}

func (s *Server) handleAIChatWithTools(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProviderID string `json:"provider_id"`
		Prompt     string `json:"prompt"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Prompt) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "prompt is required")
		return
	}
	sys := "你是 Panel 多节点运维助手。可先调用只读工具收集实时指标、容器、网站、告警和日志，再给出准确诊断与建议。"
	ans, traces, err := s.aiSvc.CompleteWithTools(r.Context(), req.ProviderID, sys, req.Prompt, func(name string, args map[string]any) (string, error) {
		var val any
		var eerr error
		switch name {
		case "get_fleet_overview":
			val, eerr = s.hub.ListNodes()
		case "get_node_metrics":
			val = s.mc.Overview()
		case "list_containers":
			val, eerr = s.dm.ListContainers()
		case "list_websites":
			val, eerr = s.wm.List()
		case "list_alerts":
			lim := 20
			if v, ok := args["limit"].(float64); ok && v > 0 && v <= 100 {
				lim = int(v)
			}
			rows, qerr := s.st.DB.Query(`SELECT id, node_id, category, level, title, message, created_at FROM alert_events ORDER BY id DESC LIMIT ?`, lim)
			if qerr != nil {
				return "", qerr
			}
			defer rows.Close()
			items := []map[string]any{}
			for rows.Next() {
				var id, ca int64
				var nid, cat, lvl, title, msg string
				if rows.Scan(&id, &nid, &cat, &lvl, &title, &msg, &ca) == nil {
					items = append(items, map[string]any{"id": id, "node_id": nid, "category": cat, "level": lvl, "title": title, "message": msg, "created_at": ca})
				}
			}
			val = items
		case "search_logs":
			kw, _ := args["q"].(string)
			lim := 50
			if v, ok := args["limit"].(float64); ok && v > 0 && v <= 200 {
				lim = int(v)
			}
			val = logService().Search(r.Context(), logs.Query{Keyword: strings.TrimSpace(kw), Limit: lim})
		default:
			return "unsupported tool", nil
		}
		if eerr != nil {
			return "", eerr
		}
		b, _ := json.Marshal(val)
		return string(b), nil
	})
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"answer": ans, "tool_traces": traces}, "ok")
}
