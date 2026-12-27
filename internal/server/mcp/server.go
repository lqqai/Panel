package mcp

import (
	"context"
	"encoding/json"
	"fmt"
)

// ToolDef defines a single MCP tool exposed over JSON-RPC 2.0.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	ReadOnly    bool           `json:"-"`
	Module      string         `json:"-"`
}

// ResourceDef defines a read-only MCP resource.
type ResourceDef struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MimeType    string `json:"mimeType,omitempty"`
}

// JSONRPCRequest represents a standard JSON-RPC 2.0 request.
type JSONRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// JSONRPCResponse represents a standard JSON-RPC 2.0 response.
type JSONRPCResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Handlers supplies tool/resource callbacks filtered by caller permissions.
type Handlers struct {
	Tools        []ToolDef
	Resources    []ResourceDef
	CallTool     func(ctx context.Context, name string, args map[string]any) (any, error)
	ReadResource func(ctx context.Context, uri string) (string, error)
}

func rpcErr(id any, code int, msg string) JSONRPCResponse {
	return JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{Code: code, Message: msg},
	}
}

// Handle dispatches a single MCP JSON-RPC 2.0 request.
func Handle(ctx context.Context, req JSONRPCRequest, h Handlers) JSONRPCResponse {
	switch req.Method {
	case "initialize":
		return JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"serverInfo":      map[string]string{"name": "panel-mcp", "version": "1.1.0"},
				"capabilities": map[string]any{
					"tools":     map[string]any{},
					"resources": map[string]any{},
				},
			},
		}
	case "notifications/initialized":
		return JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "ping":
		return JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": h.Tools}}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcErr(req.ID, -32602, "invalid params: "+err.Error())
		}
		if h.CallTool == nil {
			return rpcErr(req.ID, -32601, "tool handler unavailable")
		}
		res, err := h.CallTool(ctx, p.Name, p.Arguments)
		if err != nil {
			return JSONRPCResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]string{{"type": "text", "text": err.Error()}},
				},
			}
		}
		txt, _ := json.MarshalIndent(res, "", "  ")
		return JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]string{{"type": "text", "text": string(txt)}},
			},
		}
	case "resources/list":
		return JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"resources": h.Resources}}
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcErr(req.ID, -32602, "invalid params")
		}
		if h.ReadResource == nil {
			return rpcErr(req.ID, -32601, "resource handler unavailable")
		}
		txt, err := h.ReadResource(ctx, p.URI)
		if err != nil {
			return rpcErr(req.ID, -32000, err.Error())
		}
		return JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"contents": []map[string]string{{"uri": p.URI, "mimeType": "application/json", "text": txt}},
			},
		}
	default:
		return rpcErr(req.ID, -32601, fmt.Sprintf("method not found: %s", req.Method))
	}
}
