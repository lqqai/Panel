package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/cloudflare"
	"panel/internal/server/proxyhttp"
)

// cfClientFactory builds the Cloudflare API client. All outbound traffic goes through proxyhttp.SafeClient.
// Tests replace it to point the client at an httptest server.
var cfClientFactory = func(s *Server, accountID, token string) *cloudflare.Client {
	return cloudflare.New(token, accountID, cloudflare.WithHTTPClient(proxyhttp.SafeClient(s.st, 30*time.Second)))
}

// registerCloudflareRoutes registers the master-level Cloudflare integration routes.
// Credentials live on the master, so these are NOT node routes (see isNodeProxyBypass for "/api/v1/cloudflare").
// Every mutating route requires X-Confirm-Action and is audited by the RequireAuth middleware.
func (s *Server) registerCloudflareRoutes(reg func(string, http.HandlerFunc)) {
	const p = "/api/v1/cloudflare"
	reg("GET "+p+"/permissions", s.handleCFPermissions)

	// Accounts (API token + account id, token sealed in the Vault)
	reg("GET "+p+"/accounts", s.handleCFListAccounts)
	reg("POST "+p+"/accounts", s.handleCFCreateAccount)
	reg("PUT "+p+"/accounts/{id}", s.handleCFUpdateAccount)
	reg("DELETE "+p+"/accounts/{id}", s.handleCFDeleteAccount)
	reg("POST "+p+"/accounts/{id}/verify", s.handleCFVerifyAccount)
	reg("GET "+p+"/accounts/{id}/zones", s.handleCFListZones)

	// Tunnels
	reg("GET "+p+"/accounts/{id}/tunnels", s.handleCFListTunnels)
	reg("POST "+p+"/accounts/{id}/tunnels", s.handleCFCreateTunnel)
	reg("DELETE "+p+"/accounts/{id}/tunnels/{tid}", s.handleCFDeleteTunnel)
	reg("GET "+p+"/accounts/{id}/tunnels/{tid}/config", s.handleCFGetTunnelConfig)
	reg("PUT "+p+"/accounts/{id}/tunnels/{tid}/config", s.handleCFPutTunnelConfig)
	reg("POST "+p+"/accounts/{id}/tunnels/{tid}/hostnames", s.handleCFAddHostname)
	reg("DELETE "+p+"/accounts/{id}/tunnels/{tid}/hostnames", s.handleCFRemoveHostname)
	reg("POST "+p+"/accounts/{id}/tunnels/{tid}/deploy", s.handleCFDeployTunnel)
	reg("POST "+p+"/accounts/{id}/expose", s.handleCFExpose)

	// DNS
	reg("GET "+p+"/accounts/{id}/zones/{zid}/dns", s.handleCFListDNS)
	reg("POST "+p+"/accounts/{id}/zones/{zid}/dns", s.handleCFCreateDNS)
	reg("POST "+p+"/accounts/{id}/zones/{zid}/dns/batch", s.handleCFBatchDNS)
	reg("PUT "+p+"/accounts/{id}/zones/{zid}/dns/{rid}", s.handleCFUpdateDNS)
	reg("DELETE "+p+"/accounts/{id}/zones/{zid}/dns/{rid}", s.handleCFDeleteDNS)

	// Cache
	reg("POST "+p+"/accounts/{id}/zones/{zid}/purge", s.handleCFPurge)
	reg("GET "+p+"/purge-hooks", s.handleCFListPurgeHooks)
	reg("POST "+p+"/purge-hooks", s.handleCFSavePurgeHook)
	reg("DELETE "+p+"/purge-hooks/{hid}", s.handleCFDeletePurgeHook)

	// WAF custom rules (Rulesets API)
	reg("GET "+p+"/waf/sources", s.handleCFWAFSources)
	reg("GET "+p+"/waf/local-rules", s.handleCFListLocalRules)
	reg("POST "+p+"/waf/local-rules", s.handleCFSaveLocalRule)
	reg("PUT "+p+"/waf/local-rules/{rid}", s.handleCFSaveLocalRule)
	reg("DELETE "+p+"/waf/local-rules/{rid}", s.handleCFDeleteLocalRule)
	reg("GET "+p+"/accounts/{id}/zones/{zid}/waf/rules", s.handleCFListWAFRules)
	reg("POST "+p+"/accounts/{id}/zones/{zid}/waf/rules", s.handleCFCreateWAFRule)
	reg("PUT "+p+"/accounts/{id}/zones/{zid}/waf/rules/{rid}", s.handleCFUpdateWAFRule)
	reg("DELETE "+p+"/accounts/{id}/zones/{zid}/waf/rules/{rid}", s.handleCFDeleteWAFRule)
	reg("POST "+p+"/accounts/{id}/zones/{zid}/waf/diff", s.handleCFWAFDiff)
	reg("POST "+p+"/accounts/{id}/zones/{zid}/waf/sync", s.handleCFWAFSync)
}

// ---- shared helpers ----

func cfCtx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 120*time.Second)
}

// cfFail maps a Cloudflare / validation / storage error to a panel API response.
// Cloudflare 401/403 are never forwarded as HTTP 401/403 because the SPA treats 401 as "session expired".
func cfFail(w http.ResponseWriter, err error) {
	var ae *cloudflare.APIError
	switch {
	case errors.Is(err, cloudflare.ErrNotFound):
		auth.WriteJSON(w, http.StatusNotFound, 40404, nil, "not found")
	case errors.As(err, &ae):
		msg := "Cloudflare: " + ae.Message()
		switch {
		case ae.Status == http.StatusTooManyRequests:
			auth.WriteJSON(w, http.StatusTooManyRequests, 42901, nil, msg+" (rate limited, retry later)")
		case ae.Status == http.StatusUnauthorized || ae.Status == http.StatusForbidden:
			auth.WriteJSON(w, http.StatusBadRequest, 40001, nil, msg+" — check the API token permissions (see /api/v1/cloudflare/permissions)")
		case ae.Status == http.StatusNotFound:
			auth.WriteJSON(w, http.StatusNotFound, 40404, nil, msg)
		case ae.Status >= 500:
			auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, msg)
		default:
			auth.WriteJSON(w, http.StatusBadRequest, 40001, nil, msg)
		}
	default:
		auth.WriteJSON(w, http.StatusBadRequest, 40001, nil, err.Error())
	}
}

// cfLoad resolves {id} to an account + ready-to-use client. It writes the error response itself.
func (s *Server) cfLoad(w http.ResponseWriter, r *http.Request) (*cloudflare.Client, cloudflare.Account, bool) {
	acc, tok, err := cloudflare.LoadAccount(s.st, r.PathValue("id"))
	if err != nil {
		cfFail(w, err)
		return nil, acc, false
	}
	return cfClientFactory(s, acc.AccountID, tok), acc, true
}

// cfWrite enforces X-Confirm-Action on mutating routes.
func cfWrite(w http.ResponseWriter, r *http.Request) bool { return auth.RequireConfirm(w, r) }

func cfAudit(r *http.Request, kv map[string]any) { auth.SetAuditDetail(r, kv) }

// ---- permissions hint ----

type cfPermission struct {
	Feature string `json:"feature"`
	Scope   string `json:"scope"`
	Needed  bool   `json:"required"`
}

func (s *Server) handleCFPermissions(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, map[string]any{
		"token_type": "Create an API Token (My Profile → API Tokens → Custom token); never use the Global API Key.",
		"permissions": []cfPermission{
			{"zones", "Zone · Zone · Read", true},
			{"dns", "Zone · DNS · Edit", true},
			{"tunnel", "Account · Cloudflare Tunnel · Edit", true},
			{"cache", "Zone · Cache Purge · Purge", true},
			{"waf", "Zone · Zone WAF · Edit", true},
			{"account", "Account · Account Settings · Read (optional: auto-detect the account id)", false},
		},
		"resources": "Limit the token to the accounts / zones you actually manage (Account Resources / Zone Resources).",
	}, "ok")
}

// ---- accounts ----

func (s *Server) handleCFListAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := cloudflare.ListAccounts(s.st)
	if err != nil {
		cfFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCFCreateAccount(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	var req struct {
		Name      string `json:"name"`
		AccountID string `json:"account_id"`
		APIToken  string `json:"api_token"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	req.AccountID = strings.TrimSpace(req.AccountID)
	cl := cfClientFactory(s, req.AccountID, req.APIToken)
	if _, err := cl.VerifyToken(ctx); err != nil {
		cfFail(w, err)
		return
	}
	if req.AccountID == "" {
		// Best effort: a token that can list accounts and sees exactly one lets us fill the id in.
		if accs, err := cl.ListAccounts(ctx); err == nil && len(accs) == 1 {
			req.AccountID = accs[0].ID
		}
	}
	acc, err := cloudflare.CreateAccount(s.st, req.Name, req.AccountID, req.APIToken)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "name": acc.Name, "cf_account_id": acc.AccountID})
	auth.WriteJSON(w, 200, 0, acc, "ok")
}

func (s *Server) handleCFUpdateAccount(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	var req struct {
		Name      string `json:"name"`
		AccountID string `json:"account_id"`
		APIToken  string `json:"api_token"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if strings.TrimSpace(req.APIToken) != "" {
		ctx, cancel := cfCtx(r)
		defer cancel()
		if _, err := cfClientFactory(s, req.AccountID, req.APIToken).VerifyToken(ctx); err != nil {
			cfFail(w, err)
			return
		}
	}
	acc, err := cloudflare.UpdateAccount(s.st, r.PathValue("id"), req.Name, req.AccountID, req.APIToken)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "name": acc.Name, "token_replaced": strings.TrimSpace(req.APIToken) != ""})
	auth.WriteJSON(w, 200, 0, acc, "ok")
}

func (s *Server) handleCFDeleteAccount(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	id := r.PathValue("id")
	if err := cloudflare.DeleteAccount(s.st, id); err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": id})
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleCFVerifyAccount(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	info, err := cl.VerifyToken(ctx)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID})
	auth.WriteJSON(w, 200, 0, info, "ok")
}

func (s *Server) handleCFListZones(w http.ResponseWriter, r *http.Request) {
	cl, _, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	zones, err := cl.ListZones(ctx)
	if err != nil {
		cfFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, zones, "ok")
}

// ---- DNS ----

func (s *Server) handleCFListDNS(w http.ResponseWriter, r *http.Request) {
	cl, _, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	q := r.URL.Query()
	recs, err := cl.ListDNSRecords(ctx, r.PathValue("zid"), cloudflare.DNSFilter{Type: q.Get("type")})
	if err != nil {
		cfFail(w, err)
		return
	}
	filtered := cloudflare.FilterDNS(recs, cloudflare.DNSQuery{Search: q.Get("search"), Type: q.Get("type"), Proxied: q.Get("proxied")})
	auth.WriteJSON(w, 200, 0, map[string]any{"records": filtered, "total": len(recs), "matched": len(filtered)}, "ok")
}

func (s *Server) handleCFCreateDNS(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var in cloudflare.DNSInput
	if err := decodeBody(r, &in); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	rec, err := cl.CreateDNSRecord(ctx, r.PathValue("zid"), in)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "zone": r.PathValue("zid"), "type": rec.Type, "name": rec.Name, "proxied": rec.Proxied})
	auth.WriteJSON(w, 200, 0, rec, "ok")
}

func (s *Server) handleCFUpdateDNS(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var in cloudflare.DNSInput
	if err := decodeBody(r, &in); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	rec, err := cl.UpdateDNSRecord(ctx, r.PathValue("zid"), r.PathValue("rid"), in)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "zone": r.PathValue("zid"), "record": rec.ID, "name": rec.Name, "proxied": rec.Proxied})
	auth.WriteJSON(w, 200, 0, rec, "ok")
}

func (s *Server) handleCFDeleteDNS(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	if err := cl.DeleteDNSRecord(ctx, r.PathValue("zid"), r.PathValue("rid")); err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "zone": r.PathValue("zid"), "record": r.PathValue("rid")})
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

// handleCFBatchDNS applies one bulk operation to many records: delete | set_proxied | set_ttl | set_comment.
func (s *Server) handleCFBatchDNS(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var req struct {
		Action  string   `json:"action"`
		IDs     []string `json:"ids"`
		Proxied *bool    `json:"proxied"`
		TTL     *int     `json:"ttl"`
		Comment *string  `json:"comment"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 1000 {
		auth.WriteJSON(w, 400, 40001, nil, "ids must contain 1-1000 record ids")
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	zid := r.PathValue("zid")
	var err error
	switch req.Action {
	case "delete":
		err = cl.BatchDNS(ctx, zid, req.IDs, nil)
	case "set_proxied", "set_ttl", "set_comment":
		var in cloudflare.DNSInput
		switch req.Action {
		case "set_proxied":
			if req.Proxied == nil {
				auth.WriteJSON(w, 400, 40001, nil, "proxied is required")
				return
			}
			in.Proxied = req.Proxied
		case "set_ttl":
			if req.TTL == nil {
				auth.WriteJSON(w, 400, 40001, nil, "ttl is required")
				return
			}
			in.TTL = req.TTL
		case "set_comment":
			if req.Comment == nil {
				auth.WriteJSON(w, 400, 40001, nil, "comment is required")
				return
			}
			in.Comment = req.Comment
		}
		patches := make([]cloudflare.BatchPatch, 0, len(req.IDs))
		for _, id := range req.IDs {
			patches = append(patches, cloudflare.BatchPatch{ID: id, DNSInput: in})
		}
		err = cl.BatchDNS(ctx, zid, nil, patches)
	default:
		auth.WriteJSON(w, 400, 40001, nil, "action must be delete, set_proxied, set_ttl or set_comment")
		return
	}
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "zone": zid, "action": req.Action, "count": len(req.IDs)})
	auth.WriteJSON(w, 200, 0, map[string]any{"count": len(req.IDs)}, "ok")
}

// ---- cache purge ----

func (s *Server) handleCFPurge(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var req cloudflare.PurgeRequest
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	res, err := cl.PurgeCache(ctx, r.PathValue("zid"), req)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "zone": r.PathValue("zid"), "mode": res.Mode, "items": res.Items})
	auth.WriteJSON(w, 200, 0, res, "ok")
}

// ---- auto purge after Git deploy ----

func (s *Server) handleCFListPurgeHooks(w http.ResponseWriter, r *http.Request) {
	list, err := cloudflare.ListPurgeHooks(s.st, strings.TrimSpace(r.URL.Query().Get("project_id")))
	if err != nil {
		cfFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCFSavePurgeHook(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	var h cloudflare.PurgeHook
	if err := decodeBody(r, &h); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if _, _, err := cloudflare.LoadAccount(s.st, h.AccountRef); err != nil {
		cfFail(w, err)
		return
	}
	saved, err := cloudflare.SavePurgeHook(s.st, h)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"hook": saved.ID, "project": saved.ProjectID, "zone": saved.ZoneID, "mode": saved.Mode, "enabled": saved.Enabled})
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleCFDeletePurgeHook(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	if err := cloudflare.DeletePurgeHook(s.st, r.PathValue("hid")); err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"hook": r.PathValue("hid")})
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

// cloudflareAfterDeploy purges the Cloudflare cache after a successful Git deploy of project projectID.
// It is best effort: failures are logged into the deploy log and never fail the deployment.
func (s *Server) cloudflareAfterDeploy(projectID string, appendLog func(string)) {
	defer func() { _ = recover() }()
	hooks, err := cloudflare.ListPurgeHooks(s.st, projectID)
	if err != nil || len(hooks) == 0 {
		return
	}
	for _, h := range hooks {
		if !h.Enabled {
			continue
		}
		status := s.runPurgeHook(h)
		cloudflare.RecordPurgeRun(s.st, h.ID, status)
		if appendLog != nil {
			appendLog("[cloudflare] cache purge zone " + h.ZoneID + " (" + h.Mode + "): " + status + "\n")
		}
	}
}

func (s *Server) runPurgeHook(h cloudflare.PurgeHook) string {
	acc, tok, err := cloudflare.LoadAccount(s.st, h.AccountRef)
	if err != nil {
		return "failed: " + err.Error()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	req := cloudflare.PurgeRequest{Everything: h.Mode == "everything"}
	if h.Mode == "hosts" {
		req.Hosts = h.Hosts
	}
	if _, err := cfClientFactory(s, acc.AccountID, tok).PurgeCache(ctx, h.ZoneID, req); err != nil {
		var ae *cloudflare.APIError
		if errors.As(err, &ae) {
			return "failed: " + ae.Message()
		}
		return "failed: " + err.Error()
	}
	return "ok"
}
