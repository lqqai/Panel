package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

func TestMCPDispatch(t *testing.T) {
	h := Handlers{
		Tools:     []ToolDef{{Name: "ping_tool", Description: "test", ReadOnly: true}},
		Resources: []ResourceDef{{URI: "panel://nodes", Name: "nodes"}},
		CallTool: func(_ context.Context, name string, _ map[string]any) (any, error) {
			return map[string]string{"tool": name}, nil
		},
		ReadResource: func(_ context.Context, uri string) (string, error) {
			return `{"uri":"` + uri + `"}`, nil
		},
	}
	initResp := Handle(context.Background(), JSONRPCRequest{JSONRPC: "2.0", ID: 1, Method: "initialize"}, h)
	if initResp.Error != nil {
		t.Fatalf("initialize error: %+v", initResp.Error)
	}
	listResp := Handle(context.Background(), JSONRPCRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list"}, h)
	b, _ := json.Marshal(listResp.Result)
	if len(b) == 0 {
		t.Fatal("empty tools/list result")
	}
	callResp := Handle(context.Background(), JSONRPCRequest{JSONRPC: "2.0", ID: 3, Method: "tools/call", Params: json.RawMessage(`{"name":"ping_tool","arguments":{}}`)}, h)
	if callResp.Error != nil {
		t.Fatalf("tools/call error: %+v", callResp.Error)
	}
	resResp := Handle(context.Background(), JSONRPCRequest{JSONRPC: "2.0", ID: 4, Method: "resources/read", Params: json.RawMessage(`{"uri":"panel://nodes"}`)}, h)
	if resResp.Error != nil {
		t.Fatalf("resources/read error: %+v", resResp.Error)
	}
}
