package cloudflare

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"panel/internal/store"
	"panel/internal/vault"
)

// The Cloudflare tables are created lazily (CREATE TABLE IF NOT EXISTS) so this integration never has to
// compete for a version number in the shared migrations list.
const schemaSQL = `
CREATE TABLE IF NOT EXISTS cloudflare_accounts (
	id            TEXT PRIMARY KEY,
	name          TEXT NOT NULL,
	account_id    TEXT NOT NULL DEFAULT '',
	token_enc     TEXT NOT NULL,
	created_at    INTEGER NOT NULL,
	updated_at    INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS cloudflare_connectors (
	id             TEXT PRIMARY KEY,
	account_ref    TEXT NOT NULL,
	tunnel_id      TEXT NOT NULL,
	tunnel_name    TEXT NOT NULL DEFAULT '',
	node_id        TEXT NOT NULL,
	method         TEXT NOT NULL DEFAULT 'systemd',
	container_name TEXT NOT NULL DEFAULT '',
	deployed_at    INTEGER NOT NULL,
	UNIQUE(tunnel_id, node_id)
);
CREATE TABLE IF NOT EXISTS cloudflare_purge_hooks (
	id            TEXT PRIMARY KEY,
	project_id    TEXT NOT NULL,
	account_ref   TEXT NOT NULL,
	zone_id       TEXT NOT NULL,
	mode          TEXT NOT NULL DEFAULT 'hosts',
	hosts_json    TEXT NOT NULL DEFAULT '[]',
	enabled       INTEGER NOT NULL DEFAULT 1,
	last_run_at   INTEGER NOT NULL DEFAULT 0,
	last_status   TEXT NOT NULL DEFAULT '',
	created_at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_cf_purge_hooks_project ON cloudflare_purge_hooks(project_id);
CREATE TABLE IF NOT EXISTS cloudflare_waf_rules (
	id          TEXT PRIMARY KEY,
	action      TEXT NOT NULL,
	expression  TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	enabled     INTEGER NOT NULL DEFAULT 1,
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
);
`

var schemaDone sync.Map // *sql.DB -> struct{}

// EnsureSchema creates the Cloudflare tables once per database handle.
func EnsureSchema(st *store.Store) error {
	if st == nil || st.DB == nil {
		return errors.New("store not available")
	}
	if _, ok := schemaDone.Load(st.DB); ok {
		return nil
	}
	if _, err := st.DB.Exec(schemaSQL); err != nil {
		return fmt.Errorf("cloudflare schema: %w", err)
	}
	schemaDone.Store(st.DB, struct{}{})
	return nil
}

func newID(prefix string) string { return prefix + "_" + vault.RandomHex(6) }

// ---- accounts ----

// Account is a stored Cloudflare credential set. The token is only available through AccountToken.
type Account struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AccountID string `json:"account_id"`
	TokenHint string `json:"token_hint"` // masked, e.g. "••••abcd"
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// MaskToken returns a masked token hint that reveals at most the last four characters.
func MaskToken(tok string) string {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return ""
	}
	if len(tok) <= 12 {
		return "••••••••"
	}
	return "••••••••" + tok[len(tok)-4:]
}

func validateToken(tok string) error {
	tok = strings.TrimSpace(tok)
	if len(tok) < 20 || len(tok) > 512 || strings.ContainsAny(tok, " \t\r\n\"'") {
		return errors.New("api token looks invalid")
	}
	return nil
}

func validateAccountID(id string) error {
	if id == "" {
		return nil
	}
	if !reID.MatchString(id) {
		return errors.New("account id must be the 32-character hex id from the Cloudflare dashboard")
	}
	return nil
}

func sanitizeName(n string) (string, error) {
	n = strings.TrimSpace(n)
	if n == "" || len([]rune(n)) > 64 {
		return "", errors.New("name is required (max 64 characters)")
	}
	return n, nil
}

// CreateAccount stores a new credential set (token encrypted with the Vault, AES-256-GCM).
func CreateAccount(st *store.Store, name, accountID, token string) (Account, error) {
	if err := EnsureSchema(st); err != nil {
		return Account{}, err
	}
	name, err := sanitizeName(name)
	if err != nil {
		return Account{}, err
	}
	accountID = strings.TrimSpace(accountID)
	if err := validateAccountID(accountID); err != nil {
		return Account{}, err
	}
	if err := validateToken(token); err != nil {
		return Account{}, err
	}
	enc, err := st.Vault.Encrypt(strings.TrimSpace(token))
	if err != nil {
		return Account{}, err
	}
	now := time.Now().Unix()
	a := Account{ID: newID("cfa"), Name: name, AccountID: accountID, TokenHint: MaskToken(token), CreatedAt: now, UpdatedAt: now}
	_, err = st.DB.Exec(`INSERT INTO cloudflare_accounts(id,name,account_id,token_enc,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		a.ID, a.Name, a.AccountID, enc, now, now)
	return a, err
}

// UpdateAccount renames / re-targets an account and optionally replaces the token.
func UpdateAccount(st *store.Store, id string, name, accountID string, newToken string) (Account, error) {
	if err := EnsureSchema(st); err != nil {
		return Account{}, err
	}
	cur, tok, err := LoadAccount(st, id)
	if err != nil {
		return Account{}, err
	}
	if strings.TrimSpace(name) != "" {
		if cur.Name, err = sanitizeName(name); err != nil {
			return Account{}, err
		}
	}
	if accountID = strings.TrimSpace(accountID); accountID != "" {
		if err := validateAccountID(accountID); err != nil {
			return Account{}, err
		}
		cur.AccountID = accountID
	}
	if strings.TrimSpace(newToken) != "" {
		if err := validateToken(newToken); err != nil {
			return Account{}, err
		}
		tok = strings.TrimSpace(newToken)
	}
	enc, err := st.Vault.Encrypt(tok)
	if err != nil {
		return Account{}, err
	}
	cur.UpdatedAt = time.Now().Unix()
	cur.TokenHint = MaskToken(tok)
	_, err = st.DB.Exec(`UPDATE cloudflare_accounts SET name=?, account_id=?, token_enc=?, updated_at=? WHERE id=?`,
		cur.Name, cur.AccountID, enc, cur.UpdatedAt, id)
	return cur, err
}

// ErrNotFound is returned when a stored object does not exist.
var ErrNotFound = errors.New("not found")

// LoadAccount returns an account together with its decrypted token.
func LoadAccount(st *store.Store, id string) (Account, string, error) {
	if err := EnsureSchema(st); err != nil {
		return Account{}, "", err
	}
	var a Account
	var enc string
	err := st.DB.QueryRow(`SELECT id,name,account_id,token_enc,created_at,updated_at FROM cloudflare_accounts WHERE id=?`, id).
		Scan(&a.ID, &a.Name, &a.AccountID, &enc, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, "", ErrNotFound
	}
	if err != nil {
		return Account{}, "", err
	}
	tok, err := st.Vault.Decrypt(enc)
	if err != nil {
		return Account{}, "", fmt.Errorf("decrypt cloudflare token: %w", err)
	}
	a.TokenHint = MaskToken(tok)
	return a, tok, nil
}

// ListAccounts returns every account with a masked token hint (never the token itself).
func ListAccounts(st *store.Store) ([]Account, error) {
	if err := EnsureSchema(st); err != nil {
		return nil, err
	}
	rows, err := st.DB.Query(`SELECT id,name,account_id,token_enc,created_at,updated_at FROM cloudflare_accounts ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
		var enc string
		if err := rows.Scan(&a.ID, &a.Name, &a.AccountID, &enc, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		if tok, derr := st.Vault.Decrypt(enc); derr == nil {
			a.TokenHint = MaskToken(tok)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteAccount removes an account and everything that references it.
func DeleteAccount(st *store.Store, id string) error {
	if err := EnsureSchema(st); err != nil {
		return err
	}
	res, err := st.DB.Exec(`DELETE FROM cloudflare_accounts WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	_, _ = st.DB.Exec(`DELETE FROM cloudflare_connectors WHERE account_ref=?`, id)
	_, _ = st.DB.Exec(`DELETE FROM cloudflare_purge_hooks WHERE account_ref=?`, id)
	return nil
}

// ---- connectors (cloudflared deployments) ----

// Connector records where a tunnel's cloudflared runs.
type Connector struct {
	ID            string `json:"id"`
	AccountRef    string `json:"account_ref"`
	TunnelID      string `json:"tunnel_id"`
	TunnelName    string `json:"tunnel_name"`
	NodeID        string `json:"node_id"`
	Method        string `json:"method"` // systemd | docker
	ContainerName string `json:"container_name,omitempty"`
	DeployedAt    int64  `json:"deployed_at"`
}

// SaveConnector upserts a connector record for (tunnel, node).
func SaveConnector(st *store.Store, c Connector) error {
	if err := EnsureSchema(st); err != nil {
		return err
	}
	if c.ID == "" {
		c.ID = newID("cfc")
	}
	if c.DeployedAt == 0 {
		c.DeployedAt = time.Now().Unix()
	}
	_, err := st.DB.Exec(`INSERT INTO cloudflare_connectors(id,account_ref,tunnel_id,tunnel_name,node_id,method,container_name,deployed_at)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(tunnel_id,node_id) DO UPDATE SET account_ref=excluded.account_ref, tunnel_name=excluded.tunnel_name,
		method=excluded.method, container_name=excluded.container_name, deployed_at=excluded.deployed_at`,
		c.ID, c.AccountRef, c.TunnelID, c.TunnelName, c.NodeID, c.Method, c.ContainerName, c.DeployedAt)
	return err
}

// ListConnectors returns connectors of an account (optionally one tunnel).
func ListConnectors(st *store.Store, accountRef, tunnelID string) ([]Connector, error) {
	if err := EnsureSchema(st); err != nil {
		return nil, err
	}
	q := `SELECT id,account_ref,tunnel_id,tunnel_name,node_id,method,container_name,deployed_at FROM cloudflare_connectors WHERE account_ref=?`
	args := []any{accountRef}
	if tunnelID != "" {
		q += ` AND tunnel_id=?`
		args = append(args, tunnelID)
	}
	rows, err := st.DB.Query(q+` ORDER BY deployed_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connector{}
	for rows.Next() {
		var c Connector
		if err := rows.Scan(&c.ID, &c.AccountRef, &c.TunnelID, &c.TunnelName, &c.NodeID, &c.Method, &c.ContainerName, &c.DeployedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteConnectors forgets all connector records of a tunnel.
func DeleteConnectors(st *store.Store, tunnelID string) {
	if EnsureSchema(st) == nil {
		_, _ = st.DB.Exec(`DELETE FROM cloudflare_connectors WHERE tunnel_id=?`, tunnelID)
	}
}

// ---- purge hooks (auto purge after Git deploy) ----

// PurgeHook purges the Cloudflare cache after a successful deploy of a project.
type PurgeHook struct {
	ID         string   `json:"id"`
	ProjectID  string   `json:"project_id"`
	AccountRef string   `json:"account_ref"`
	ZoneID     string   `json:"zone_id"`
	Mode       string   `json:"mode"` // everything | hosts
	Hosts      []string `json:"hosts"`
	Enabled    bool     `json:"enabled"`
	LastRunAt  int64    `json:"last_run_at"`
	LastStatus string   `json:"last_status"`
	CreatedAt  int64    `json:"created_at"`
}

// ValidatePurgeHook checks and normalises a hook definition.
func ValidatePurgeHook(h *PurgeHook) error {
	h.ProjectID = strings.TrimSpace(h.ProjectID)
	h.AccountRef = strings.TrimSpace(h.AccountRef)
	h.ZoneID = strings.TrimSpace(h.ZoneID)
	if h.ProjectID == "" || h.AccountRef == "" || h.ZoneID == "" {
		return errors.New("project_id, account_ref and zone_id are required")
	}
	if err := validID(h.ZoneID); err != nil {
		return errors.New("invalid zone id")
	}
	switch h.Mode {
	case "everything":
		h.Hosts = nil
	case "hosts":
		req := PurgeRequest{Hosts: h.Hosts}
		if err := req.Validate(); err != nil {
			return err
		}
		h.Hosts = req.Hosts
	default:
		return errors.New("mode must be everything or hosts")
	}
	return nil
}

// SavePurgeHook inserts or updates a hook.
func SavePurgeHook(st *store.Store, h PurgeHook) (PurgeHook, error) {
	if err := EnsureSchema(st); err != nil {
		return h, err
	}
	if err := ValidatePurgeHook(&h); err != nil {
		return h, err
	}
	hosts, _ := json.Marshal(h.Hosts)
	if h.Hosts == nil {
		hosts = []byte("[]")
	}
	en := 0
	if h.Enabled {
		en = 1
	}
	if h.ID == "" {
		h.ID = newID("cfh")
		h.CreatedAt = time.Now().Unix()
		_, err := st.DB.Exec(`INSERT INTO cloudflare_purge_hooks(id,project_id,account_ref,zone_id,mode,hosts_json,enabled,created_at) VALUES(?,?,?,?,?,?,?,?)`,
			h.ID, h.ProjectID, h.AccountRef, h.ZoneID, h.Mode, string(hosts), en, h.CreatedAt)
		return h, err
	}
	res, err := st.DB.Exec(`UPDATE cloudflare_purge_hooks SET project_id=?,account_ref=?,zone_id=?,mode=?,hosts_json=?,enabled=? WHERE id=?`,
		h.ProjectID, h.AccountRef, h.ZoneID, h.Mode, string(hosts), en, h.ID)
	if err != nil {
		return h, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return h, ErrNotFound
	}
	return h, nil
}

// ListPurgeHooks lists hooks, optionally for one project.
func ListPurgeHooks(st *store.Store, projectID string) ([]PurgeHook, error) {
	if err := EnsureSchema(st); err != nil {
		return nil, err
	}
	q := `SELECT id,project_id,account_ref,zone_id,mode,hosts_json,enabled,last_run_at,last_status,created_at FROM cloudflare_purge_hooks`
	var args []any
	if projectID != "" {
		q += ` WHERE project_id=?`
		args = append(args, projectID)
	}
	rows, err := st.DB.Query(q+` ORDER BY created_at ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PurgeHook{}
	for rows.Next() {
		var h PurgeHook
		var hosts string
		var en int
		if err := rows.Scan(&h.ID, &h.ProjectID, &h.AccountRef, &h.ZoneID, &h.Mode, &hosts, &en, &h.LastRunAt, &h.LastStatus, &h.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(hosts), &h.Hosts)
		h.Enabled = en == 1
		out = append(out, h)
	}
	return out, rows.Err()
}

// DeletePurgeHook removes a hook.
func DeletePurgeHook(st *store.Store, id string) error {
	if err := EnsureSchema(st); err != nil {
		return err
	}
	res, err := st.DB.Exec(`DELETE FROM cloudflare_purge_hooks WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RecordPurgeRun stores the outcome of the last hook execution.
func RecordPurgeRun(st *store.Store, id, status string) {
	if EnsureSchema(st) == nil {
		if len(status) > 300 {
			status = status[:300]
		}
		_, _ = st.DB.Exec(`UPDATE cloudflare_purge_hooks SET last_run_at=?, last_status=? WHERE id=?`, time.Now().Unix(), status, id)
	}
}

// ---- local WAF rules (panel-maintained fallback rule model) ----

// LocalRule is a panel-maintained Cloudflare rule definition.
type LocalRule struct {
	ID          string `json:"id"`
	Action      string `json:"action"`
	Expression  string `json:"expression"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// LocalRuleRef is the stable Cloudflare `ref` used for a local rule.
func LocalRuleRef(id string) string { return ManagedRefPrefix + "local_" + id }

// ToRule converts a local rule into the syncable model.
func (l LocalRule) ToRule() Rule {
	return Rule{Ref: LocalRuleRef(l.ID), Action: l.Action, Expression: l.Expression, Description: l.Description, Enabled: l.Enabled}
}

// SaveLocalRule inserts (empty ID) or updates a local rule.
func SaveLocalRule(st *store.Store, l LocalRule) (LocalRule, error) {
	if err := EnsureSchema(st); err != nil {
		return l, err
	}
	l.Description = strings.TrimSpace(l.Description)
	l.Expression = strings.TrimSpace(l.Expression)
	if err := ValidateRule(l.ToRule()); err != nil {
		return l, err
	}
	en := 0
	if l.Enabled {
		en = 1
	}
	now := time.Now().Unix()
	if l.ID == "" {
		l.ID = newID("cfw")
		l.CreatedAt, l.UpdatedAt = now, now
		_, err := st.DB.Exec(`INSERT INTO cloudflare_waf_rules(id,action,expression,description,enabled,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`,
			l.ID, l.Action, l.Expression, l.Description, en, now, now)
		return l, err
	}
	l.UpdatedAt = now
	res, err := st.DB.Exec(`UPDATE cloudflare_waf_rules SET action=?,expression=?,description=?,enabled=?,updated_at=? WHERE id=?`,
		l.Action, l.Expression, l.Description, en, now, l.ID)
	if err != nil {
		return l, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return l, ErrNotFound
	}
	return l, nil
}

// ListLocalRules returns all local rules.
func ListLocalRules(st *store.Store) ([]LocalRule, error) {
	if err := EnsureSchema(st); err != nil {
		return nil, err
	}
	rows, err := st.DB.Query(`SELECT id,action,expression,description,enabled,created_at,updated_at FROM cloudflare_waf_rules ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LocalRule{}
	for rows.Next() {
		var l LocalRule
		var en int
		if err := rows.Scan(&l.ID, &l.Action, &l.Expression, &l.Description, &en, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		l.Enabled = en == 1
		out = append(out, l)
	}
	return out, rows.Err()
}

// DeleteLocalRule removes a local rule.
func DeleteLocalRule(st *store.Store, id string) error {
	if err := EnsureSchema(st); err != nil {
		return err
	}
	res, err := st.DB.Exec(`DELETE FROM cloudflare_waf_rules WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
