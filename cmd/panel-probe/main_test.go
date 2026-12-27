package main

import (
	"net/http"
	"testing"
)

func TestProbeStatsAndRPC(t *testing.T) {
	ov := buildOverview()
	if ov["probe_mode"] != true {
		t.Fatalf("expected probe_mode=true, got %+v", ov)
	}
	resp := handleRPC(rpcReq{ReqID: "r1", Method: http.MethodGet, Path: "/api/v1/metrics/overview"}, false)
	if resp.Status != 200 || resp.ReqID != "r1" {
		t.Fatalf("unexpected overview rpc response: %+v", resp)
	}
	deny := handleRPC(rpcReq{ReqID: "r2", Method: http.MethodPost, Path: "/api/v1/host/exec"}, false)
	if deny.Status != 403 {
		t.Fatalf("expected 403 when allowExec=false, got %d", deny.Status)
	}
}
