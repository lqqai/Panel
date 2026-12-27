package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// LocalEngineStatus describes a detected local LLM runtime (Ollama / vLLM).
type LocalEngineStatus struct {
	Engine    string   `json:"engine"` // ollama | vllm
	Endpoint  string   `json:"endpoint"`
	Online    bool     `json:"online"`
	Models    []string `json:"models"`
	Error     string   `json:"error,omitempty"`
}

// DetectLocalAI probes Ollama (:11434) and vLLM (:8000) endpoints cleanly.
func DetectLocalAI(ctx context.Context, ollamaURL, vllmURL string) []LocalEngineStatus {
	if strings.TrimSpace(ollamaURL) == "" {
		ollamaURL = "http://127.0.0.1:11434"
	}
	if strings.TrimSpace(vllmURL) == "" {
		vllmURL = "http://127.0.0.1:8000"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	out := make([]LocalEngineStatus, 0, 2)

	// Probe Ollama
	os := LocalEngineStatus{Engine: "ollama", Endpoint: ollamaURL, Models: []string{}}
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(ollamaURL, "/")+"/api/tags", nil); err == nil {
		if resp, derr := client.Do(req); derr == nil {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			_ = resp.Body.Close()
			if resp.StatusCode < 400 {
				os.Online = true
				var parsed struct {
					Models []struct {
						Name string `json:"name"`
					} `json:"models"`
				}
				if json.Unmarshal(b, &parsed) == nil {
					for _, m := range parsed.Models {
						os.Models = append(os.Models, m.Name)
					}
				}
			}
		} else {
			os.Error = derr.Error()
		}
	}
	out = append(out, os)

	// Probe vLLM (OpenAI-compatible /v1/models)
	vs := LocalEngineStatus{Engine: "vllm", Endpoint: vllmURL, Models: []string{}}
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(vllmURL, "/")+"/v1/models", nil); err == nil {
		if resp, derr := client.Do(req); derr == nil {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			_ = resp.Body.Close()
			if resp.StatusCode < 400 {
				vs.Online = true
				var parsed struct {
					Data []struct {
						ID string `json:"id"`
					} `json:"data"`
				}
				if json.Unmarshal(b, &parsed) == nil {
					for _, m := range parsed.Data {
						vs.Models = append(vs.Models, m.ID)
					}
				}
			}
		} else {
			vs.Error = derr.Error()
		}
	}
	out = append(out, vs)
	return out
}

// CheckGatewayQuota verifies daily limit and model allowlist for a virtual gateway key.
func CheckGatewayQuota(allowedModels []string, requestedModel string, dailyLimit, reqToday int) error {
	if dailyLimit > 0 && reqToday >= dailyLimit {
		return fmt.Errorf("daily request quota exceeded (%d/%d)", reqToday, dailyLimit)
	}
	if len(allowedModels) == 0 {
		return nil
	}
	for _, m := range allowedModels {
		if m == "*" || strings.EqualFold(strings.TrimSpace(m), strings.TrimSpace(requestedModel)) {
			return nil
		}
	}
	return fmt.Errorf("model %q not allowed by gateway key", requestedModel)
}
