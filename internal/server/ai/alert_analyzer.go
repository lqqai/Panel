package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"panel/internal/server/proxyhttp"
)

// Complete executes a non-streaming OpenAI-compatible chat completion and returns the assistant text.
func (s *Service) Complete(ctx context.Context, providerID, sysPrompt, userPrompt string) (string, error) {
	baseURL, apiKey, model, err := s.activeCreds(providerID)
	if err != nil {
		return "", err
	}
	if err := validateProviderURL(baseURL); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	payload, _ := json.Marshal(map[string]any{
		"model": model,
		"messages": []Message{
			{Role: "system", Content: RedactSecrets(sysPrompt)},
			{Role: "user", Content: RedactSecrets(userPrompt)},
		},
		"stream": false,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := proxyhttp.SafeClient(s.st, 25*time.Second).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("upstream %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("empty AI completion choices")
	}
	txt := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if txt == "" {
		txt = strings.TrimSpace(parsed.Choices[0].Message.ReasoningContent)
	}
	if len(txt) > 16384 {
		txt = txt[:16384] + "\n…(truncated)"
	}
	return txt, nil
}

// AlertRateLimiter enforces hourly cap and per-signature deduplication for automated AI alert analyses.
type AlertRateLimiter struct {
	mu       sync.Mutex
	maxHour  int
	dedupe   time.Duration
	history  []time.Time
	seen     map[string]time.Time
	nowFn    func() time.Time
}

func NewAlertRateLimiter(maxPerHour int, dedupeWindow time.Duration) *AlertRateLimiter {
	if maxPerHour <= 0 {
		maxPerHour = 12
	}
	if dedupeWindow <= 0 {
		dedupeWindow = 30 * time.Minute
	}
	return &AlertRateLimiter{
		maxHour: maxPerHour,
		dedupe:  dedupeWindow,
		seen:    make(map[string]time.Time),
		nowFn:   time.Now,
	}
}

// Allow returns true if an alert signature may trigger an AI analysis right now.
func (l *AlertRateLimiter) Allow(sig string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.nowFn()
	// Prune hourly history
	kept := l.history[:0]
	for _, ts := range l.history {
		if now.Sub(ts) < time.Hour {
			kept = append(kept, ts)
		}
	}
	l.history = kept
	for k, ts := range l.seen {
		if now.Sub(ts) >= l.dedupe {
			delete(l.seen, k)
		}
	}
	if last, ok := l.seen[sig]; ok && now.Sub(last) < l.dedupe {
		return false
	}
	if len(l.history) >= l.maxHour {
		return false
	}
	l.history = append(l.history, now)
	l.seen[sig] = now
	return true
}
