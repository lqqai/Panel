package cloudflare

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func rule(ref, desc, expr, action string, enabled bool) Rule {
	return Rule{Ref: ref, Description: desc, Expression: expr, Action: action, Enabled: enabled}
}

func TestRuleUnmarshalDefaultsEnabled(t *testing.T) {
	var r Rule
	if err := json.Unmarshal([]byte(`{"id":"r1","action":"block","expression":"true"}`), &r); err != nil || !r.Enabled {
		t.Fatalf("%+v %v", r, err)
	}
	if err := json.Unmarshal([]byte(`{"id":"r1","action":"block","expression":"true","enabled":false}`), &r); err != nil || r.Enabled {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestValidateRule(t *testing.T) {
	if err := ValidateRule(rule("", "d", "ip.src eq 1.1.1.1", "block", true)); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"challenge", "js_challenge", "managed_challenge"} {
		if err := ValidateRule(rule("", "d", "true", a, true)); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
	if err := ValidateRule(rule("", "d", "true", "skip", true)); err == nil {
		t.Error("skip must be rejected")
	}
	if err := ValidateRule(rule("", "d", "  ", "block", true)); err == nil {
		t.Error("empty expression must be rejected")
	}
	if err := ValidateRule(rule("", "d", strings.Repeat("a", 4097), "block", true)); err == nil {
		t.Error("oversized expression must be rejected")
	}
}

func TestDiffRulesCreateUpdateDeleteNoop(t *testing.T) {
	desired := []Rule{
		rule("panel_a", "A", "ip.src eq 1.1.1.1", "block", true),                    // unchanged (whitespace differs)
		rule("panel_b", "B", `ip.src.country in {"CN"}`, "managed_challenge", true), // update action
		rule("panel_c", "C", "ip.src eq 3.3.3.3", "block", true),                    // create
		rule("panel_d", "Legacy desc", "ip.src eq 4.4.4.4", "block", false),         // adopt by description, enable flag differs
	}
	remote := []Rule{
		{ID: "id1", Ref: "panel_a", Description: "A", Expression: "ip.src   eq  1.1.1.1", Action: "block", Enabled: true},
		{ID: "id2", Ref: "panel_b", Description: "B", Expression: `ip.src.country in {"CN"}`, Action: "block", Enabled: true},
		{ID: "id3", Ref: "panel_gone", Description: "gone", Expression: "true", Action: "block", Enabled: true},
		{ID: "id4", Ref: "user_rule", Description: "user's own rule", Expression: "true", Action: "block", Enabled: true},
		{ID: "id5", Ref: "abc123", Description: "Legacy desc", Expression: "ip.src eq 4.4.4.4", Action: "block", Enabled: true},
	}
	plan := DiffRules(desired, remote, DiffOptions{Prune: true})
	if plan.Summary != (PlanSummary{Create: 1, Update: 2, Delete: 1, Unchanged: 1}) {
		t.Fatalf("summary = %+v", plan.Summary)
	}
	ops := map[string]string{}
	for _, ch := range plan.Changes {
		switch ch.Op {
		case OpDelete:
			ops[ch.Remote.Ref] = ch.Op
		default:
			ops[ch.Desired.Ref] = ch.Op
		}
	}
	want := map[string]string{"panel_a": OpNoop, "panel_b": OpUpdate, "panel_c": OpCreate, "panel_d": OpUpdate, "panel_gone": OpDelete}
	for k, v := range want {
		if ops[k] != v {
			t.Errorf("%s: got %q want %q (all=%v)", k, ops[k], v, ops)
		}
	}
	if _, deleted := ops["user_rule"]; deleted {
		t.Error("unmanaged remote rule must never be deleted")
	}
	for _, ch := range plan.Changes {
		if ch.Op == OpUpdate && ch.Desired.Ref == "panel_b" && strings.Join(ch.Fields, ",") != "action" {
			t.Errorf("fields = %v", ch.Fields)
		}
	}

	noPrune := DiffRules(desired, remote, DiffOptions{})
	if noPrune.Summary.Delete != 0 {
		t.Fatalf("prune=false must not delete: %+v", noPrune.Summary)
	}
	if noPrune.Hash == plan.Hash {
		t.Fatal("hash must differ when changes differ")
	}
	again := DiffRules(desired, remote, DiffOptions{Prune: true})
	if again.Hash != plan.Hash {
		t.Fatal("hash must be deterministic")
	}
	if !plan.HasChanges() || DiffRules(desired[:1], remote[:1], DiffOptions{}).HasChanges() {
		t.Fatal("HasChanges mismatch")
	}
}

func TestDiffRulesDescriptionMatchDoesNotStealManagedRule(t *testing.T) {
	desired := []Rule{rule("panel_x", "same", "true", "block", true)}
	remote := []Rule{{ID: "r1", Ref: "panel_other", Description: "same", Expression: "true", Action: "block", Enabled: true}}
	plan := DiffRules(desired, remote, DiffOptions{})
	if plan.Summary.Create != 1 {
		t.Fatalf("%+v", plan.Summary)
	}
}

func TestBuildExpressions(t *testing.T) {
	exprs, err := BuildIPExpressions([]string{"1.2.3.4", " 10.0.0.5/8 ", "1.2.3.4", "2001:db8::1"})
	if err != nil || len(exprs) != 1 {
		t.Fatalf("%v %v", exprs, err)
	}
	if exprs[0] != "ip.src in {1.2.3.4 10.0.0.0/8 2001:db8::1}" {
		t.Fatalf("expr = %s", exprs[0])
	}
	if _, err := BuildIPExpressions([]string{"not-an-ip"}); err == nil {
		t.Fatal("invalid IP must fail")
	}
	var many []string
	for i := 0; i < 1000; i++ {
		many = append(many, "10."+itoa(i/250)+"."+itoa(i%250)+".1")
	}
	parts, err := BuildIPExpressions(many)
	if err != nil || len(parts) < 2 {
		t.Fatalf("expected chunking, got %d parts (%v)", len(parts), err)
	}
	for _, p := range parts {
		if len(p) > 4096 {
			t.Fatalf("part too long: %d", len(p))
		}
	}
	ce, err := BuildCountryExpression([]string{"ru", "CN", "cn"})
	if err != nil || ce != `ip.src.country in {"CN" "RU"}` {
		t.Fatalf("%s %v", ce, err)
	}
	if _, err := BuildCountryExpression([]string{"CHN"}); err == nil {
		t.Fatal("invalid code")
	}
	if _, err := BuildCountryExpression(nil); err == nil {
		t.Fatal("empty list")
	}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

func TestCreateRuleBootstrapsEntrypoint(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch {
		case r.Method == "GET":
			fail(w, 404, 10003, "could not find entrypoint ruleset")
		case r.Method == "PUT" && strings.HasSuffix(r.URL.Path, "/phases/http_request_firewall_custom/entrypoint"):
			var req struct {
				Rules []Rule `json:"rules"`
				Phase string `json:"phase"`
			}
			_ = json.Unmarshal([]byte(body), &req)
			if req.Phase != PhaseFirewallCustom || len(req.Rules) != 1 || !strings.HasPrefix(req.Rules[0].Ref, ManagedRefPrefix) {
				t.Errorf("bad body %s", body)
			}
			req.Rules[0].ID = "new-id"
			ok(w, map[string]any{"id": "rs1", "phase": PhaseFirewallCustom, "rules": req.Rules})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	got, err := c.CreateRule(context.Background(), "z1", PhaseFirewallCustom, rule("", "block bad ip", "ip.src eq 1.2.3.4", "block", true))
	if err != nil || got.ID != "new-id" || !strings.HasPrefix(got.Ref, ManagedRefPrefix) {
		t.Fatalf("%+v %v", got, err)
	}
	if m.count() != 2 {
		t.Fatalf("calls=%d", m.count())
	}
}

func TestRuleCRUDOnExistingEntrypoint(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch {
		case r.Method == "GET":
			ok(w, map[string]any{"id": "rs1", "phase": PhaseFirewallCustom, "rules": []map[string]any{{"id": "r1", "ref": "panel_a", "action": "block", "expression": "true", "description": "d", "enabled": true}}})
		case r.Method == "POST" && r.URL.Path == "/zones/z1/rulesets/rs1/rules":
			ok(w, map[string]any{"id": "rs1", "rules": []map[string]any{{"id": "r1", "ref": "panel_a"}, {"id": "r2", "ref": "panel_new", "action": "challenge", "expression": "x", "enabled": true}}})
		case r.Method == "PATCH" && r.URL.Path == "/zones/z1/rulesets/rs1/rules/r1":
			if !strings.Contains(body, `"enabled":false`) {
				t.Errorf("patch body %s", body)
			}
			ok(w, map[string]any{"id": "rs1", "rules": []map[string]any{{"id": "r1", "ref": "panel_a", "action": "block", "expression": "true", "enabled": false}}})
		case r.Method == "DELETE" && r.URL.Path == "/zones/z1/rulesets/rs1/rules/r1":
			ok(w, map[string]any{"id": "rs1", "rules": []any{}})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	ctx := context.Background()
	rs, err := c.ListRules(ctx, "z1", PhaseFirewallCustom)
	if err != nil || len(rs.Rules) != 1 || rs.Rules[0].Ref != "panel_a" {
		t.Fatalf("%+v %v", rs, err)
	}
	created, err := c.CreateRule(ctx, "z1", PhaseFirewallCustom, rule("panel_new", "n", "x", "challenge", true))
	if err != nil || created.ID != "r2" {
		t.Fatalf("%+v %v", created, err)
	}
	upd, err := c.UpdateRule(ctx, "z1", PhaseFirewallCustom, "r1", rule("panel_a", "d", "true", "block", false))
	if err != nil || upd.Enabled {
		t.Fatalf("%+v %v", upd, err)
	}
	if err := c.DeleteRule(ctx, "z1", PhaseFirewallCustom, "r1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetEntrypoint(ctx, "z1", "http_request_waf"); err == nil {
		t.Fatal("unsupported phase must be rejected")
	}
	_ = m
}

func TestListRulesWhenNoEntrypoint(t *testing.T) {
	_, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) { fail(w, 404, 10003, "not found") })
	rs, err := c.ListRules(context.Background(), "z1", PhaseFirewallCustom)
	if err != nil || len(rs.Rules) != 0 || rs.ID != "" {
		t.Fatalf("%+v %v", rs, err)
	}
}

func TestApplyPlanStopsOnFirstError(t *testing.T) {
	calls := 0
	_, c := newMock(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch r.Method {
		case "GET":
			ok(w, map[string]any{"id": "rs1", "rules": []any{}})
		case "POST":
			calls++
			if calls == 2 {
				fail(w, 400, 20120, "invalid expression")
				return
			}
			var rr Rule
			_ = json.Unmarshal([]byte(body), &rr)
			rr.ID = "id" + itoa(calls)
			ok(w, map[string]any{"id": "rs1", "rules": []Rule{rr}})
		}
	})
	desired := []Rule{rule("panel_1", "1", "a", "block", true), rule("panel_2", "2", "b", "block", true), rule("panel_3", "3", "c", "block", true)}
	plan := DiffRules(desired, nil, DiffOptions{})
	res, err := c.ApplyPlan(context.Background(), "z1", PhaseFirewallCustom, plan)
	if err == nil || len(res) != 2 || res[0].ID != "id1" || res[1].Error == "" || calls != 2 {
		t.Fatalf("res=%+v err=%v calls=%d", res, err, calls)
	}
}

// ---- sources registry ----

func TestRuleSourceRegistry(t *testing.T) {
	RegisterRuleSource(FuncSource{SourceName: "test_src", Fn: func(context.Context) ([]Rule, error) {
		return []Rule{rule("panel_t", "t", "true", "block", true)}, nil
	}})
	defer UnregisterRuleSource("test_src")
	s, ok := GetRuleSource("test_src")
	if !ok || s.Label() != "test_src" {
		t.Fatal("source not registered")
	}
	rules, err := s.Rules(context.Background())
	if err != nil || len(rules) != 1 {
		t.Fatal(err)
	}
	found := false
	for _, x := range RuleSources() {
		found = found || x.Name() == "test_src"
	}
	if !found {
		t.Fatal("RuleSources missing test_src")
	}
}

// ---- persistence ----

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestAccountVaultAndMasking(t *testing.T) {
	st := openTestStore(t)
	const token = "cfut_SuperSecretTokenValue1234567890"
	acc, err := CreateAccount(st, "main", "0123456789abcdef0123456789abcdef", token)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(acc.TokenHint, "Secret") || !strings.HasSuffix(acc.TokenHint, "7890") {
		t.Fatalf("hint = %q", acc.TokenHint)
	}
	var enc string
	if err := st.DB.QueryRow(`SELECT token_enc FROM cloudflare_accounts WHERE id=?`, acc.ID).Scan(&enc); err != nil {
		t.Fatal(err)
	}
	if enc == "" || strings.Contains(enc, "SuperSecret") {
		t.Fatalf("token must be encrypted at rest, got %q", enc)
	}
	list, err := ListAccounts(st)
	if err != nil || len(list) != 1 {
		t.Fatal(err)
	}
	b, _ := json.Marshal(list)
	if strings.Contains(string(b), "SuperSecret") {
		t.Fatalf("list leaks the token: %s", b)
	}
	loaded, tok, err := LoadAccount(st, acc.ID)
	if err != nil || tok != token || loaded.Name != "main" {
		t.Fatalf("%+v %q %v", loaded, tok, err)
	}
	// Rename without touching the token.
	if _, err := UpdateAccount(st, acc.ID, "renamed", "", ""); err != nil {
		t.Fatal(err)
	}
	_, tok, _ = LoadAccount(st, acc.ID)
	if tok != token {
		t.Fatal("token changed on rename")
	}
	if _, err := UpdateAccount(st, acc.ID, "", "", "cfut_AnotherTokenValue123456789000"); err != nil {
		t.Fatal(err)
	}
	if _, tok, _ = LoadAccount(st, acc.ID); !strings.HasPrefix(tok, "cfut_Another") {
		t.Fatal("token not replaced")
	}
	if _, err := CreateAccount(st, "x", "", "short"); err == nil {
		t.Fatal("short token must be rejected")
	}
	if err := SaveConnector(st, Connector{AccountRef: acc.ID, TunnelID: "t1", NodeID: "local", Method: "docker"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveConnector(st, Connector{AccountRef: acc.ID, TunnelID: "t1", NodeID: "local", Method: "systemd"}); err != nil {
		t.Fatal(err)
	}
	cons, _ := ListConnectors(st, acc.ID, "t1")
	if len(cons) != 1 || cons[0].Method != "systemd" {
		t.Fatalf("upsert failed: %+v", cons)
	}
	if err := DeleteAccount(st, acc.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadAccount(st, acc.ID); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if cons, _ = ListConnectors(st, acc.ID, ""); len(cons) != 0 {
		t.Fatal("connectors must be removed with the account")
	}
}

func TestPurgeHooksAndLocalRules(t *testing.T) {
	st := openTestStore(t)
	h, err := SavePurgeHook(st, PurgeHook{ProjectID: "dep_1", AccountRef: "cfa_1", ZoneID: "z1", Mode: "hosts", Hosts: []string{"a.example.com", "a.example.com"}, Enabled: true})
	if err != nil || len(h.Hosts) != 1 {
		t.Fatalf("%+v %v", h, err)
	}
	if _, err := SavePurgeHook(st, PurgeHook{ProjectID: "dep_1", AccountRef: "cfa_1", ZoneID: "z1", Mode: "hosts"}); err == nil {
		t.Fatal("hosts mode needs hosts")
	}
	if _, err := SavePurgeHook(st, PurgeHook{ProjectID: "dep_1", AccountRef: "cfa_1", ZoneID: "z1", Mode: "weird"}); err == nil {
		t.Fatal("invalid mode")
	}
	h.Enabled = false
	if _, err := SavePurgeHook(st, h); err != nil {
		t.Fatal(err)
	}
	RecordPurgeRun(st, h.ID, "ok")
	hooks, _ := ListPurgeHooks(st, "dep_1")
	if len(hooks) != 1 || hooks[0].Enabled || hooks[0].LastStatus != "ok" || hooks[0].LastRunAt == 0 {
		t.Fatalf("%+v", hooks)
	}
	if list, _ := ListPurgeHooks(st, "other"); len(list) != 0 {
		t.Fatal("project filter broken")
	}
	if err := DeletePurgeHook(st, h.ID); err != nil {
		t.Fatal(err)
	}

	lr, err := SaveLocalRule(st, LocalRule{Action: "block", Expression: "ip.src eq 1.1.1.1", Description: "bad", Enabled: true})
	if err != nil || lr.ID == "" {
		t.Fatal(err)
	}
	if _, err := SaveLocalRule(st, LocalRule{Action: "nope", Expression: "x"}); err == nil {
		t.Fatal("invalid action")
	}
	lr.Enabled = false
	if _, err := SaveLocalRule(st, lr); err != nil {
		t.Fatal(err)
	}
	rules, _ := ListLocalRules(st)
	if len(rules) != 1 || rules[0].Enabled || rules[0].ToRule().Ref != LocalRuleRef(lr.ID) || !strings.HasPrefix(rules[0].ToRule().Ref, ManagedRefPrefix) {
		t.Fatalf("%+v", rules)
	}
	if err := DeleteLocalRule(st, lr.ID); err != nil {
		t.Fatal(err)
	}
	if err := DeleteLocalRule(st, lr.ID); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
