package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/ai"
	"panel/internal/vault"
)

func (s *Server) registerAIInfraRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/ai/infra/status", s.handleAIInfraStatus)
	reg("GET /api/v1/ai/gateway/keys", s.handleAIGWListKeys)
	reg("POST /api/v1/ai/gateway/keys", s.handleAIGWCreateKey)
	reg("DELETE /api/v1/ai/gateway/keys/{id}", s.handleAIGWDeleteKey)
}

func (s *Server) registerAIGatewayPublicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/ai/gateway/v1/models", s.handleAIGWProxyModels)
	mux.HandleFunc("POST /api/v1/ai/gateway/v1/chat/completions", s.handleAIGWProxyChat)
}

func (s *Server) handleAIInfraStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	ollamaURL := s.st.GetSetting("ai_ollama_url")
	vllmURL := s.st.GetSetting("ai_vllm_url")
	auth.WriteJSON(w, 200, 0, ai.DetectLocalAI(ctx, ollamaURL, vllmURL), "ok")
}

func (s *Server) handleAIGWListKeys(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, key_prefix, allowed_models_json, daily_req_limit, req_today, total_reqs, total_tokens, enabled, created_at FROM ai_gateway_keys ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, pre, mj string
		var lim, today, total, toks, en int
		var ca int64
		if rows.Scan(&id, &name, &pre, &mj, &lim, &today, &total, &toks, &en, &ca) == nil {
			var models []string
			_ = json.Unmarshal([]byte(mj), &models)
			out = append(out, map[string]any{
				"id": id, "name": name, "key_prefix": pre, "allowed_models": models,
				"daily_req_limit": lim, "req_today": today, "total_reqs": total,
				"total_tokens": toks, "enabled": en == 1, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleAIGWCreateKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          string   `json:"name"`
		AllowedModels []string `json:"allowed_models"`
		DailyReqLimit int      `json:"daily_req_limit"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name is required")
		return
	}
	if len(req.AllowedModels) == 0 {
		req.AllowedModels = []string{"*"}
	}
	rawKey := "pnl_ai_" + vault.RandomHex(18)
	prefix := rawKey[:14] + "..."
	mb, _ := json.Marshal(req.AllowedModels)
	id := newID("aigk")
	now := time.Now().Unix()
	today := time.Now().UTC().Format("2006-01-02")
	_, err := s.st.DB.Exec(`INSERT INTO ai_gateway_keys(id, name, key_prefix, key_hash, allowed_models_json, daily_req_limit, last_reset_day, enabled, created_at, updated_at) VALUES (?,?,?,?,?,?,?,1,?,?)`,
		id, strings.TrimSpace(req.Name), prefix, vault.SHA256Hex(rawKey), string(mb), req.DailyReqLimit, today, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "name": req.Name, "key": rawKey, "key_prefix": prefix}, "ok")
}

func (s *Server) handleAIGWDeleteKey(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM ai_gateway_keys WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) authenticateAIGWKey(r *http.Request) (keyID string, allowedModels []string, limit, todayCount int, ok bool) {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(hdr), "bearer ") {
		return "", nil, 0, 0, false
	}
	tok := strings.TrimSpace(hdr[7:])
	if !strings.HasPrefix(tok, "pnl_ai_") {
		return "", nil, 0, 0, false
	}
	var mj, lastDay string
	var en int
	err := s.st.DB.QueryRow(`SELECT id, allowed_models_json, daily_req_limit, req_today, last_reset_day, enabled FROM ai_gateway_keys WHERE key_hash=? LIMIT 1`, vault.SHA256Hex(tok)).
		Scan(&keyID, &mj, &limit, &todayCount, &lastDay, &en)
	if err != nil || en == 0 {
		return "", nil, 0, 0, false
	}
	curDay := time.Now().UTC().Format("2006-01-02")
	if lastDay != curDay {
		todayCount = 0
		_, _ = s.st.DB.Exec(`UPDATE ai_gateway_keys SET req_today=0, last_reset_day=? WHERE id=?`, curDay, keyID)
	}
	_ = json.Unmarshal([]byte(mj), &allowedModels)
	return keyID, allowedModels, limit, todayCount, true
}

func (s *Server) handleAIGWProxyModels(w http.ResponseWriter, r *http.Request) {
	if _, _, _, _, ok := s.authenticateAIGWKey(r); !ok {
		auth.WriteJSON(w, http.StatusUnauthorized, 40101, nil, "invalid AI gateway key")
		return
	}
	models, _ := s.aiSvc.FetchModelsContext(r.Context(), "")
	data := make([]map[string]any, 0, len(models))
	for _, m := range models {
		data = append(data, map[string]any{"id": m, "object": "model", "owned_by": "panel-gateway"})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
}

func (s *Server) handleAIGWProxyChat(w http.ResponseWriter, r *http.Request) {
	keyID, allowed, limit, todayCount, ok := s.authenticateAIGWKey(r)
	if !ok {
		auth.WriteJSON(w, http.StatusUnauthorized, 40101, nil, "invalid AI gateway key")
		return
	}
	var req struct {
		Model    string       `json:"model"`
		Messages []ai.Message `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := ai.CheckGatewayQuota(allowed, req.Model, limit, todayCount); err != nil {
		auth.WriteJSON(w, http.StatusTooManyRequests, 42901, nil, err.Error())
		return
	}
	var sys, usr strings.Builder
	for _, m := range req.Messages {
		if m.Role == "system" {
			sys.WriteString(m.Content + "\n")
		} else {
			usr.WriteString(m.Content + "\n")
		}
	}
	reply, err := s.aiSvc.Complete(r.Context(), "", sys.String(), usr.String())
	if err != nil {
		auth.WriteJSON(w, 502, 50201, nil, err.Error())
		return
	}
	now := time.Now().Unix()
	estTokens := (len(usr.String()) + len(reply)) / 4
	_, _ = s.st.DB.Exec(`UPDATE ai_gateway_keys SET req_today=req_today+1, total_reqs=total_reqs+1, total_tokens=total_tokens+?, updated_at=? WHERE id=?`, estTokens, now, keyID)
	w.Header().Set("Content-Type", "application/json")
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(map[string]any{
		"id":      "chatcmpl-" + vault.RandomHex(6),
		"object":  "chat.completion",
		"created": now,
		"model":   req.Model,
		"choices": []map[string]any{
			{"index": 0, "message": map[string]string{"role": "assistant", "content": reply}, "finish_reason": "stop"},
		},
	})
	_, _ = w.Write(buf.Bytes())
}
