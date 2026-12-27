package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
)

// ToolSpec defines an OpenAI-compatible function calling tool schema.
type ToolSpec struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

// ToolCall describes a function call returned by the LLM.
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// ToolMessage captures a single round of tool invocation for UI transparency.
type ToolTrace struct {
	Name   string `json:"name"`
	Args   string `json:"args"`
	Result string `json:"result"`
}

// BuiltinReadOnlyTools returns the standard read-only diagnostics tool schemas.
func BuiltinReadOnlyTools() []ToolSpec {
	mk := func(name, desc string, props map[string]any) ToolSpec {
		var ts ToolSpec
		ts.Type = "function"
		ts.Function.Name = name
		ts.Function.Description = desc
		ts.Function.Parameters = map[string]any{"type": "object", "properties": props}
		return ts
	}
	return []ToolSpec{
		mk("get_fleet_overview", "List accessible cluster nodes and online status", map[string]any{}),
		mk("get_node_metrics", "Get local CPU, memory, disk, load, and hardware metrics", map[string]any{}),
		mk("list_containers", "List Docker containers on the current node", map[string]any{}),
		mk("list_websites", "List websites and SSL status", map[string]any{}),
		mk("list_alerts", "List recent alert events", map[string]any{"limit": map[string]any{"type": "integer"}}),
		mk("search_logs", "Search unified logs by keyword", map[string]any{"q": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}}),
	}
}

// CompleteWithTools runs an OpenAI-compatible multi-round read-only tool calling loop (max 5 rounds).
func (s *Service) CompleteWithTools(ctx context.Context, providerID, sysPrompt, userPrompt string, execFn func(name string, args map[string]any) (string, error)) (string, []ToolTrace, error) {
	baseURL, apiKey, model, err := s.activeCreds(providerID)
	if err != nil {
		return "", nil, err
	}
	if err := validateProviderURL(baseURL); err != nil {
		return "", nil, err
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"
	messages := []map[string]any{
		{"role": "system", "content": sysPrompt},
		{"role": "user", "content": userPrompt},
	}
	tools := BuiltinReadOnlyTools()
	var traces []ToolTrace
	client := proxyhttp.SafeClient(s.st, 45*time.Second)

	for round := 0; round < 5; round++ {
		payload, _ := json.Marshal(map[string]any{
			"model":    model,
			"messages": messages,
			"tools":    tools,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return "", traces, err
		}
		req.Header.Set("Content-Type", "application/json")
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", traces, err
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 {
			// Graceful fallback if provider does not support native tools
			if round == 0 {
				txt, cerr := s.Complete(ctx, providerID, sysPrompt, userPrompt)
				return txt, traces, cerr
			}
			return "", traces, fmt.Errorf("AI HTTP %d: %s", resp.StatusCode, string(body))
		}
		var parsed struct {
			Choices []struct {
				Message struct {
					Content   string     `json:"content"`
					ToolCalls []ToolCall `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Choices) == 0 {
			return "", traces, fmt.Errorf("invalid AI response")
		}
		msg := parsed.Choices[0].Message
		if len(msg.ToolCalls) == 0 {
			return msg.Content, traces, nil
		}
		messages = append(messages, map[string]any{
			"role":       "assistant",
			"content":    msg.Content,
			"tool_calls": msg.ToolCalls,
		})
		for _, tc := range msg.ToolCalls {
			args := map[string]any{}
			_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
			resText := ""
			if execFn != nil {
				out, eerr := execFn(tc.Function.Name, args)
				if eerr != nil {
					resText = "error: " + eerr.Error()
				} else {
					resText = out
				}
			}
			if len(resText) > 8192 {
				resText = resText[:8192] + "...(truncated)"
			}
			traces = append(traces, ToolTrace{Name: tc.Function.Name, Args: tc.Function.Arguments, Result: resText})
			messages = append(messages, map[string]any{
				"role":         "tool",
				"tool_call_id": tc.ID,
				"content":      resText,
			})
		}
	}
	return "已完成最多 5 轮只读工具诊断，请查看调用记录。", traces, nil
}
