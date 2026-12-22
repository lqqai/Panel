package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
	"panel/internal/vault"
)

type Provider struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	BaseURL   string `json:"base_url"`
	APIKey    string `json:"api_key"`
	Model     string `json:"model"`
	IsDefault bool   `json:"is_default"`
	Enabled   bool   `json:"enabled"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Service struct {
	st *store.Store
}

func NewService(st *store.Store) *Service {
	return &Service{st: st}
}

func (s *Service) ListProviders() ([]Provider, error) {
	rows, err := s.st.DB.Query(`SELECT id, name, base_url, api_key_enc, model, is_default, enabled FROM ai_providers ORDER BY is_default DESC, updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Provider
	for rows.Next() {
		var p Provider
		var keyEnc string
		var def, en int
		if rows.Scan(&p.ID, &p.Name, &p.BaseURL, &keyEnc, &p.Model, &def, &en) == nil {
			p.APIKey = vault.Mask(keyEnc)
			p.IsDefault = def == 1
			p.Enabled = en == 1
			out = append(out, p)
		}
	}
	return out, nil
}

func validateProviderURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return errors.New("invalid base_url")
	}
	sch := strings.ToLower(u.Scheme)
	if sch != "http" && sch != "https" {
		return errors.New("base_url must use http:// or https://")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "metadata.google.internal" || host == "0.0.0.0" {
		return errors.New("disallowed AI provider host")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return errors.New("disallowed link-local AI provider host")
		}
	}
	return nil
}

func (s *Service) SaveProvider(p Provider) (Provider, error) {
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if p.BaseURL == "" || p.Model == "" {
		return p, errors.New("base_url and model are required")
	}
	if err := validateProviderURL(p.BaseURL); err != nil {
		return p, err
	}
	now := time.Now().Unix()
	if p.ID == "" {
		p.ID = "ai_" + vault.RandomHex(6)
	}
	var keyEnc string
	if p.APIKey != "" && !strings.HasPrefix(p.APIKey, "••") {
		var err error
		keyEnc, err = s.st.Vault.Encrypt(p.APIKey)
		if err != nil {
			return p, err
		}
	} else {
		_ = s.st.DB.QueryRow(`SELECT api_key_enc FROM ai_providers WHERE id=?`, p.ID).Scan(&keyEnc)
	}
	if p.IsDefault {
		_, _ = s.st.DB.Exec(`UPDATE ai_providers SET is_default = 0`)
	}
	defInt := 0
	if p.IsDefault {
		defInt = 1
	}
	enInt := 1
	if !p.Enabled {
		enInt = 0
	}
	_, err := s.st.DB.Exec(`INSERT INTO ai_providers(id, name, base_url, api_key_enc, model, is_default, enabled, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, base_url=excluded.base_url, api_key_enc=excluded.api_key_enc, model=excluded.model, is_default=excluded.is_default, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		p.ID, p.Name, p.BaseURL, keyEnc, p.Model, defInt, enInt, now)
	p.APIKey = vault.Mask(keyEnc)
	return p, err
}

func (s *Service) DeleteProvider(id string) error {
	_, err := s.st.DB.Exec(`DELETE FROM ai_providers WHERE id=?`, id)
	return err
}

func (s *Service) activeCreds(providerID string) (baseURL, apiKey, model string, err error) {
	var keyEnc string
	if pid := strings.TrimSpace(providerID); pid != "" {
		err = s.st.DB.QueryRow(`SELECT base_url, api_key_enc, model FROM ai_providers WHERE id=? AND enabled=1 LIMIT 1`, pid).
			Scan(&baseURL, &keyEnc, &model)
		if err == nil {
			apiKey, _ = s.st.Vault.Decrypt(keyEnc)
			return strings.TrimRight(baseURL, "/"), apiKey, model, nil
		}
		// Fall back to the active default provider if a drawer held a stale/deleted provider ID.
	}
	err = s.st.DB.QueryRow(`SELECT base_url, api_key_enc, model FROM ai_providers WHERE enabled=1 ORDER BY is_default DESC, updated_at DESC LIMIT 1`).
		Scan(&baseURL, &keyEnc, &model)
	if err != nil {
		return "", "", "", errors.New("no enabled AI provider configured in Settings -> AI")
	}
	apiKey, _ = s.st.Vault.Decrypt(keyEnc)
	return strings.TrimRight(baseURL, "/"), apiKey, model, nil
}

func (s *Service) FetchModels() ([]string, error) {
	return s.FetchModelsContext(context.Background(), "")
}

func (s *Service) FetchModelsContext(ctx context.Context, providerID string) ([]string, error) {
	return s.FetchModelsWithCreds(ctx, providerID, "", "")
}

func sanitizeModelOverride(raw string) string {
	m := strings.TrimSpace(raw)
	if m == "" || len(m) > 128 {
		return ""
	}
	for _, r := range m {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return m
}

func (s *Service) FetchModelsWithCreds(ctx context.Context, providerID, draftBaseURL, draftAPIKey string) ([]string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(draftBaseURL), "/")
	apiKey := strings.TrimSpace(draftAPIKey)
	if strings.HasPrefix(apiKey, "••") {
		apiKey = ""
	}
	if baseURL == "" || apiKey == "" {
		if sBase, sKey, _, err := s.activeCreds(providerID); err == nil {
			if baseURL == "" {
				baseURL = sBase
			}
			if apiKey == "" && (strings.TrimSpace(draftBaseURL) == "" || strings.EqualFold(sBase, baseURL)) {
				apiKey = sKey
			}
		}
	}
	if baseURL == "" {
		return nil, errors.New("no enabled AI provider configured in Settings -> AI")
	}
	if searchURL, _, isCF := cloudflareModelsSearchURL(baseURL); isCF {
		if searchURL == "" || apiKey == "" {
			return cloudflareFreeModelsCopy(), nil
		}
		if err := validateProviderURL(searchURL); err != nil {
			return cloudflareFreeModelsCopy(), nil
		}
		req, err := http.NewRequestWithContext(ctx, "GET", searchURL, nil)
		if err != nil {
			return cloudflareFreeModelsCopy(), nil
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
		resp, err := proxyhttp.SafeClient(s.st, 12*time.Second).Do(req)
		if err != nil {
			return cloudflareFreeModelsCopy(), nil
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return cloudflareFreeModelsCopy(), nil
		}
		if models, perr := parseCloudflareModelsResponse(io.LimitReader(resp.Body, 1<<20)); perr == nil && len(models) > 0 {
			return models, nil
		}
		return cloudflareFreeModelsCopy(), nil
	}
	if err := validateProviderURL(baseURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := proxyhttp.SafeClient(s.st, 12*time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("upstream %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		out = append(out, m.ID)
	}
	return out, nil
}

// StreamChat proxies an OpenAI-compatible SSE stream to w, injecting module context.
func (s *Service) StreamChat(w http.ResponseWriter, scene, contextText string, messages []Message) {
	s.StreamChatWithModelContext(context.Background(), w, "", "", scene, contextText, messages)
}

func (s *Service) StreamChatContext(ctx context.Context, w http.ResponseWriter, providerID, scene, contextText string, messages []Message) {
	s.StreamChatWithModelContext(ctx, w, providerID, "", scene, contextText, messages)
}

func (s *Service) StreamChatWithModelContext(ctx context.Context, w http.ResponseWriter, providerID, modelOverride, scene, contextText string, messages []Message) {
	baseURL, apiKey, model, err := s.activeCreds(providerID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if override := sanitizeModelOverride(modelOverride); override != "" {
		model = override
	}
	if err := validateProviderURL(baseURL); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	sysPrompt := "你是 Panel 极简运维面板内置的 AI 运维助手。\n" +
		"工作模式：面板支持自动执行你给出的纯只读 ` ```bash ` 诊断命令（单条命令或简单管道，不要用 for 循环或 $(...) / 反引号命令替换），并把真实输出自动回传给你继续分析；修改/高危命令会暂停等待用户批准。\n" +
		"规则：\n" +
		"1. 需要收集信息时，每次只给出 **1 个精简的只读 ` ```bash ` 代码块**，不要让用户手动执行或复制输出。\n" +
		"2. 收到命令输出后，直接给出根因判断、关键指标表格和可执行修复方案；结论已充分时不要继续输出多余诊断命令。\n" +
		"3. 输出简洁、结构清晰，不写废话。"
	if scene != "" {
		sysPrompt += "\n当前模块场景: " + scene
	}
	if contextText != "" {
		sysPrompt += "\n当前实时上下文:\n" + RedactSecrets(contextText)
	}
	redactedMsgs := make([]Message, 0, len(messages))
	for _, m := range messages {
		redactedMsgs = append(redactedMsgs, Message{Role: m.Role, Content: RedactSecrets(m.Content)})
	}
	fullMsgs := append([]Message{{Role: "system", Content: sysPrompt}}, redactedMsgs...)
	payload, _ := json.Marshal(map[string]any{
		"model":    model,
		"messages": fullMsgs,
		"stream":   true,
	})

	req, err := http.NewRequestWithContext(ctx, "POST", baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := proxyhttp.SafeClient(s.st, 90*time.Second).Do(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		http.Error(w, fmt.Sprintf("upstream %d: %s", resp.StatusCode, string(b)), resp.StatusCode)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		_, _ = fmt.Fprintln(w, line)
		if flusher != nil {
			flusher.Flush()
		}
	}
}
