package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"panel/internal/agentcore/hostsys"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestReorderNodesAndRBAC(t *testing.T) {
	hostsys.ForceMock = true
	defer func() { hostsys.ForceMock = false }()

	t.Setenv("PANEL_INIT_PASS", "ReorderPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatalf("vault init: %v", err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	login := func(user, pass string) *http.Cookie {
		res, lerr := srv.authSvc.Login(user, pass, "127.0.0.1", "test")
		if lerr != nil {
			t.Fatalf("login %s: %v", user, lerr)
		}
		return &http.Cookie{Name: auth.SessionCookieName, Value: res.Token}
	}
	doReq := func(method, path string, ck *http.Cookie, body any) *httptest.ResponseRecorder {
		var rdr *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Confirm-Action", "true")
		req.AddCookie(ck)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}
	extractIDs := func(path string, ck *http.Cookie) []string {
		rr := doReq(http.MethodGet, path, ck, nil)
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", path, rr.Code, rr.Body.String())
		}
		var env struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		ids := make([]string, len(env.Data))
		for i, item := range env.Data {
			ids[i] = item.ID
		}
		return ids
	}

	adminCk := login("admin", "ReorderPass123!")
	if rr := doReq(http.MethodPost, "/api/v1/auth/users", adminCk, map[string]string{
		"username": "viewer_sort",
		"password": "ViewerPass123!",
		"role":     "viewer",
	}); rr.Code != http.StatusOK {
		t.Fatalf("create viewer: %d %s", rr.Code, rr.Body.String())
	}
	viewerCk := login("viewer_sort", "ViewerPass123!")

	n1, _, err := srv.hub.CreatePendingNode("n1", "203.0.113.11")
	if err != nil {
		t.Fatalf("create n1: %v", err)
	}
	n2, _, err := srv.hub.CreatePendingNode("n2", "203.0.113.12")
	if err != nil {
		t.Fatalf("create n2: %v", err)
	}

	// Default order: local, n1, n2
	wantInit := []string{"local", n1, n2}
	if got := extractIDs("/api/v1/nodes", adminCk); !reflect.DeepEqual(got, wantInit) {
		t.Fatalf("initial /nodes order=%v, want %v", got, wantInit)
	}
	if got := extractIDs("/api/v1/nodes/overview", adminCk); !reflect.DeepEqual(got, wantInit) {
		t.Fatalf("initial /nodes/overview order=%v, want %v", got, wantInit)
	}

	// Viewer cannot reorder
	if rr := doReq(http.MethodPut, "/api/v1/nodes/reorder", viewerCk, map[string]any{"ids": []string{n2, "local", n1}}); rr.Code != http.StatusForbidden {
		t.Fatalf("viewer reorder expected 403, got %d body=%s", rr.Code, rr.Body.String())
	}

	// Admin reorders to [n2, local, n1]
	wantReordered := []string{n2, "local", n1}
	if rr := doReq(http.MethodPut, "/api/v1/nodes/reorder", adminCk, map[string]any{"ids": wantReordered}); rr.Code != http.StatusOK {
		t.Fatalf("admin reorder status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := extractIDs("/api/v1/nodes", adminCk); !reflect.DeepEqual(got, wantReordered) {
		t.Fatalf("reordered /nodes=%v, want %v", got, wantReordered)
	}
	if got := extractIDs("/api/v1/nodes/overview", adminCk); !reflect.DeepEqual(got, wantReordered) {
		t.Fatalf("reordered /nodes/overview=%v, want %v", got, wantReordered)
	}

	// Newly created node appends to the end
	n3, _, err := srv.hub.CreatePendingNode("n3", "203.0.113.13")
	if err != nil {
		t.Fatalf("create n3: %v", err)
	}
	wantAppended := []string{n2, "local", n1, n3}
	if got := extractIDs("/api/v1/nodes", adminCk); !reflect.DeepEqual(got, wantAppended) {
		t.Fatalf("after append /nodes=%v, want %v", got, wantAppended)
	}
}
