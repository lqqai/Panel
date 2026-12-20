package appstore

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
)

//go:embed builtin_index.json
var builtinIndexJSON []byte

// DefaultSourceURL points to this repository's community-maintained app store index.
const DefaultSourceURL = "https://raw.githubusercontent.com/hugqq/Panel/main/appstore/index.json"

// Service manages built-in offline templates and remote template repository synchronization.
type Service struct {
	st     *store.Store
	stopCh chan struct{}
	once   sync.Once
}

func NewService(st *store.Store) *Service {
	s := &Service{st: st, stopCh: make(chan struct{})}
	if err := s.SeedBuiltin(); err != nil {
		log.Printf("[appstore] seed builtin templates failed: %v", err)
	}
	return s
}

// BuiltinTemplates parses the embedded offline catalog.
func BuiltinTemplates() ([]Template, error) {
	return ParseIndex(builtinIndexJSON)
}

// SeedBuiltin upserts embedded templates without overwriting user-created custom templates.
func (s *Service) SeedBuiltin() error {
	items, err := BuiltinTemplates()
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, t := range items {
		if err := ValidateTemplate(t); err != nil {
			continue
		}
		s.upsertTemplate(t, true, "builtin", now)
	}
	return nil
}

func (s *Service) upsertTemplate(t Template, isBuiltin bool, sourceURL string, now int64) bool {
	fieldsJSON, _ := json.Marshal(t.Fields)
	tagsJSON, _ := json.Marshal(t.Tags)
	backupJSON, _ := json.Marshal(t.BackupPaths)
	strategy := strings.TrimSpace(t.UpgradeStrategy)
	if strategy == "" {
		strategy = "recreate"
	}
	bFlag := 0
	if isBuiltin {
		bFlag = 1
	}
	var existed int
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM app_templates WHERE slug=?`, t.Slug).Scan(&existed)
	_, err := s.st.DB.Exec(`INSERT INTO app_templates(
		id, slug, name, category, version, compose_yaml, env_schema_json,
		description, icon, homepage, tags_json, post_install, backup_paths_json, upgrade_strategy,
		is_builtin, source_url, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(slug) DO UPDATE SET
		name=excluded.name,
		category=excluded.category,
		version=excluded.version,
		compose_yaml=excluded.compose_yaml,
		env_schema_json=excluded.env_schema_json,
		description=excluded.description,
		icon=excluded.icon,
		homepage=excluded.homepage,
		tags_json=excluded.tags_json,
		post_install=excluded.post_install,
		backup_paths_json=excluded.backup_paths_json,
		upgrade_strategy=excluded.upgrade_strategy,
		source_url=excluded.source_url,
		updated_at=excluded.updated_at
	WHERE app_templates.source_url != 'custom'`,
		"tpl_"+t.Slug, t.Slug, t.Name, t.Category, t.Version, t.ComposeYAML, string(fieldsJSON),
		t.Description, t.Icon, t.Homepage, string(tagsJSON), t.PostInstall, string(backupJSON), strategy,
		bFlag, sourceURL, now, now)
	if err != nil {
		return false
	}
	return existed > 0
}

// Sources returns the configured remote app store index URLs.
func (s *Service) Sources() []string {
	raw := strings.TrimSpace(s.st.GetSetting("appstore_sources"))
	if raw == "" {
		return []string{DefaultSourceURL}
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return []string{DefaultSourceURL}
	}
	out := make([]string, 0, len(list))
	for _, u := range list {
		if u = strings.TrimSpace(u); u != "" {
			out = append(out, u)
		}
	}
	return out
}

// SetSources validates and persists remote app store index URLs.
func (s *Service) SetSources(urls []string) ([]string, error) {
	seen := make(map[string]bool)
	cleaned := make([]string, 0, len(urls))
	for _, raw := range urls {
		u := strings.TrimSpace(raw)
		if u == "" || seen[u] {
			continue
		}
		parsed, err := url.Parse(u)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, fmt.Errorf("invalid source URL: %s", u)
		}
		seen[u] = true
		cleaned = append(cleaned, u)
	}
	b, _ := json.Marshal(cleaned)
	if err := s.st.SetSetting("appstore_sources", string(b), false); err != nil {
		return nil, err
	}
	return cleaned, nil
}

// SyncResult summarizes one remote synchronization pass.
type SyncResult struct {
	Imported int      `json:"imported"`
	Updated  int      `json:"updated"`
	Rejected int      `json:"rejected"`
	Errors   []string `json:"errors,omitempty"`
}

// SyncURL fetches, validates, and merges templates from a single remote index URL.
func (s *Service) SyncURL(ctx context.Context, rawURL string) (SyncResult, error) {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return SyncResult{}, fmt.Errorf("valid http(s) URL required: %s", rawURL)
	}
	if err := proxyhttp.ValidateOutboundHost(parsed.Hostname(), proxyhttp.BlockPrivateOutbound(s.st)); err != nil {
		return SyncResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return SyncResult{}, err
	}
	resp, err := proxyhttp.SafeClient(s.st, 20*time.Second).Do(req)
	if err != nil {
		return SyncResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return SyncResult{}, fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	const maxBytes = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return SyncResult{}, err
	}
	if len(body) > maxBytes {
		return SyncResult{}, fmt.Errorf("index exceeds 4 MiB limit")
	}
	items, err := ParseIndex(body)
	if err != nil {
		return SyncResult{}, err
	}
	var res SyncResult
	now := time.Now().Unix()
	for _, it := range items {
		if verr := ValidateTemplate(it); verr != nil {
			res.Rejected++
			res.Errors = append(res.Errors, verr.Error())
			continue
		}
		if s.upsertTemplate(it, false, rawURL, now) {
			res.Updated++
		} else {
			res.Imported++
		}
	}
	return res, nil
}

// SyncAll synchronizes all configured remote sources.
func (s *Service) SyncAll(ctx context.Context) SyncResult {
	var total SyncResult
	for _, u := range s.Sources() {
		r, err := s.SyncURL(ctx, u)
		if err != nil {
			total.Errors = append(total.Errors, u+": "+err.Error())
			continue
		}
		total.Imported += r.Imported
		total.Updated += r.Updated
		total.Rejected += r.Rejected
		total.Errors = append(total.Errors, r.Errors...)
	}
	return total
}

// StartPeriodicRefresh refreshes remote sources once every 24h.
func (s *Service) StartPeriodicRefresh() {
	go func() {
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-s.stopCh:
				return
			case <-t.C:
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				_ = s.SyncAll(ctx)
				cancel()
			}
		}
	}()
}

func (s *Service) Stop() {
	s.once.Do(func() { close(s.stopCh) })
}

// GetTemplate loads a template by slug from SQLite.
func (s *Service) GetTemplate(slug string) (Template, error) {
	var t Template
	var fieldsJSON, tagsJSON, bakJSON string
	err := s.st.DB.QueryRow(`SELECT slug, name, category, version, compose_yaml, COALESCE(env_schema_json,'[]'),
		COALESCE(description,''), COALESCE(icon,''), COALESCE(homepage,''), COALESCE(tags_json,'[]'),
		COALESCE(post_install,''), COALESCE(backup_paths_json,'[]'), COALESCE(upgrade_strategy,'recreate')
		FROM app_templates WHERE slug=?`, slug).
		Scan(&t.Slug, &t.Name, &t.Category, &t.Version, &t.ComposeYAML, &fieldsJSON,
			&t.Description, &t.Icon, &t.Homepage, &tagsJSON, &t.PostInstall, &bakJSON, &t.UpgradeStrategy)
	if err != nil {
		return Template{}, err
	}
	_ = json.Unmarshal([]byte(fieldsJSON), &t.Fields)
	_ = json.Unmarshal([]byte(tagsJSON), &t.Tags)
	_ = json.Unmarshal([]byte(bakJSON), &t.BackupPaths)
	return t, nil
}
