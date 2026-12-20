package ai

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

// DefaultCloudflareModel is the default free-tier model on Cloudflare Workers AI.
const DefaultCloudflareModel = "@cf/openai/gpt-oss-20b"

// CloudflareFreeModels lists curated text-generation models usable within
// Cloudflare Workers AI's free daily neuron allowance (10,000 Neurons/day).
var CloudflareFreeModels = []string{
	"@cf/openai/gpt-oss-20b",
	"@cf/openai/gpt-oss-120b",
	"@cf/meta/llama-3.3-70b-instruct-fp8-fast",
	"@cf/meta/llama-4-scout-17b-16e-instruct",
	"@cf/qwen/qwen2.5-coder-32b-instruct",
	"@cf/qwen/qwq-32b",
	"@cf/deepseek-ai/deepseek-r1-distill-qwen-32b",
	"@cf/google/gemma-3-12b-it",
	"@cf/mistralai/mistral-small-3.1-24b-instruct",
	"@cf/meta/llama-3.1-8b-instruct-fast",
}

var reCloudflareAIBase = regexp.MustCompile(`(?i)^https://api\.cloudflare\.com/client/v4/accounts/([a-zA-Z0-9_-]+)/ai/v1/?$`)

func cloudflareFreeModelsCopy() []string {
	out := make([]string, len(CloudflareFreeModels))
	copy(out, CloudflareFreeModels)
	return out
}

// cloudflareModelsSearchURL detects Cloudflare Workers AI OpenAI-compatible URLs
// and converts them to the native /ai/models/search endpoint.
func cloudflareModelsSearchURL(baseURL string) (searchURL string, accountID string, isCF bool) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if m := reCloudflareAIBase.FindStringSubmatch(trimmed); m != nil {
		id := m[1]
		if strings.EqualFold(id, "account_id") {
			return "", "", true
		}
		return fmt.Sprintf("https://api.cloudflare.com/client/v4/accounts/%s/ai/models/search?task=Text+Generation&per_page=100", id), id, true
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "api.cloudflare.com/client/v4/accounts/") {
		return "", "", true
	}
	return "", "", false
}

func parseCloudflareModelsResponse(r io.Reader) ([]string, error) {
	var parsed struct {
		Success bool `json:"success"`
		Result  []struct {
			Name string `json:"name"`
		} `json:"result"`
	}
	if err := json.NewDecoder(r).Decode(&parsed); err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(parsed.Result))
	models := make([]string, 0, len(parsed.Result))
	hasDefault := false
	for _, item := range parsed.Result {
		nm := strings.TrimSpace(item.Name)
		if nm == "" || seen[nm] {
			continue
		}
		if !strings.HasPrefix(nm, "@cf/") && !strings.HasPrefix(nm, "@hf/") {
			continue
		}
		seen[nm] = true
		if nm == DefaultCloudflareModel {
			hasDefault = true
			continue
		}
		models = append(models, nm)
	}
	sort.Strings(models)
	if hasDefault {
		models = append([]string{DefaultCloudflareModel}, models...)
	}
	return models, nil
}

// SeedCloudflareFromEnv creates a default Cloudflare Workers AI provider when
// PANEL_CF_ACCOUNT_ID and PANEL_CF_API_TOKEN are set and no provider exists yet.
func (s *Service) SeedCloudflareFromEnv() {
	if s == nil || s.st == nil || s.st.DB == nil {
		return
	}
	accountID := strings.TrimSpace(os.Getenv("PANEL_CF_ACCOUNT_ID"))
	apiToken := strings.TrimSpace(os.Getenv("PANEL_CF_API_TOKEN"))
	if accountID == "" || apiToken == "" {
		return
	}
	var cnt int
	if err := s.st.DB.QueryRow(`SELECT COUNT(1) FROM ai_providers`).Scan(&cnt); err != nil || cnt > 0 {
		return
	}
	model := strings.TrimSpace(os.Getenv("PANEL_CF_AI_MODEL"))
	if model == "" {
		model = DefaultCloudflareModel
	}
	_, _ = s.SaveProvider(Provider{
		Name:      "Cloudflare Workers AI",
		BaseURL:   fmt.Sprintf("https://api.cloudflare.com/client/v4/accounts/%s/ai/v1", accountID),
		APIKey:    apiToken,
		Model:     model,
		IsDefault: true,
		Enabled:   true,
	})
}
