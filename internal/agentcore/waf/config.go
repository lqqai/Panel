package waf

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// SettingStore is the tiny subset of *store.Store the kernel needs (settings KV).
type SettingStore interface {
	GetSetting(key string) string
	SetSetting(key, val string, encrypt bool) error
}

const (
	settingGlobal      = "waf_global_json"
	settingManual      = "waf_manual_bans_json"
	settingRenderState = "waf_render_global" // "1" when site vhosts currently contain the global deny line
)

// GlobalConfig is the node-wide IP allow/deny list enforced by Nginx for every managed site.
type GlobalConfig struct {
	Allow     []string `json:"allow"`
	Deny      []string `json:"deny"`
	UpdatedAt int64    `json:"updated_at"`
}

// ManualBan is a panel-issued temporary or permanent ban that is enforced as a global Nginx deny entry.
type ManualBan struct {
	IP        string `json:"ip"`
	Reason    string `json:"reason"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"` // 0 = permanent
	Actor     string `json:"actor,omitempty"`
}

var cfgMu sync.Mutex

// LoadGlobal reads the persisted global lists (never nil slices).
func LoadGlobal(st SettingStore) GlobalConfig {
	g := GlobalConfig{Allow: []string{}, Deny: []string{}}
	if st == nil {
		return g
	}
	if raw := strings.TrimSpace(st.GetSetting(settingGlobal)); raw != "" {
		_ = json.Unmarshal([]byte(raw), &g)
	}
	if g.Allow == nil {
		g.Allow = []string{}
	}
	if g.Deny == nil {
		g.Deny = []string{}
	}
	return g
}

// ValidateGlobal normalizes both lists and enforces the anti-lockout rules against the requesting IP.
func ValidateGlobal(g GlobalConfig, requesterIP string) (GlobalConfig, error) {
	allow, err := NormalizeList(g.Allow, false)
	if err != nil {
		return g, fmt.Errorf("allow list: %w", err)
	}
	deny, err := NormalizeList(g.Deny, true)
	if err != nil {
		return g, fmt.Errorf("deny list: %w", err)
	}
	if err := CheckSelfLock(requesterIP, deny, allow); err != nil {
		return g, err
	}
	return GlobalConfig{Allow: allow, Deny: deny}, nil
}

// SaveGlobal persists an already validated global config.
func SaveGlobal(st SettingStore, g GlobalConfig) (GlobalConfig, error) {
	if st == nil {
		return g, errors.New("no settings store")
	}
	g.UpdatedAt = time.Now().Unix()
	b, _ := json.Marshal(g)
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return g, st.SetSetting(settingGlobal, string(b), false)
}

// LoadManual returns all stored manual bans (including expired ones).
func LoadManual(st SettingStore) []ManualBan {
	out := []ManualBan{}
	if st == nil {
		return out
	}
	if raw := strings.TrimSpace(st.GetSetting(settingManual)); raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

// SaveManual persists the manual ban list.
func SaveManual(st SettingStore, list []ManualBan) error {
	if st == nil {
		return errors.New("no settings store")
	}
	if list == nil {
		list = []ManualBan{}
	}
	b, _ := json.Marshal(list)
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return st.SetSetting(settingManual, string(b), false)
}

// ActiveManual filters out expired manual bans.
func ActiveManual(list []ManualBan, now time.Time) []ManualBan {
	out := make([]ManualBan, 0, len(list))
	for _, b := range list {
		if b.ExpiresAt > 0 && b.ExpiresAt <= now.Unix() {
			continue
		}
		out = append(out, b)
	}
	return out
}

// AddManual validates and upserts a manual ban, returning the new full list. It enforces the anti-lockout rule.
func AddManual(list []ManualBan, ip, reason string, hours int, actor, requesterIP string, allow []string, now time.Time) ([]ManualBan, ManualBan, error) {
	e, err := NormalizeDenyEntry(ip)
	if err != nil {
		return list, ManualBan{}, err
	}
	if err := CheckSelfLock(requesterIP, []string{e}, allow); err != nil {
		return list, ManualBan{}, err
	}
	if hours < 0 || hours > 24*365 {
		return list, ManualBan{}, errors.New("hours must be 0 (permanent) .. 8760")
	}
	reason = CleanReason(reason)
	if reason == "" {
		reason = "manual"
	}
	b := ManualBan{IP: e, Reason: reason, CreatedAt: now.Unix(), Actor: CleanReason(actor)}
	if hours > 0 {
		b.ExpiresAt = now.Add(time.Duration(hours) * time.Hour).Unix()
	}
	out := make([]ManualBan, 0, len(list)+1)
	for _, x := range ActiveManual(list, now) {
		if x.IP != e {
			out = append(out, x)
		}
	}
	out = append(out, b)
	if len(out) > MaxListEntries {
		return list, ManualBan{}, fmt.Errorf("too many manual bans (max %d)", MaxListEntries)
	}
	return out, b, nil
}

// RemoveManual drops the entry for ip, reporting whether anything was removed.
func RemoveManual(list []ManualBan, ip string) ([]ManualBan, bool) {
	e, err := NormalizeEntry(ip)
	if err != nil {
		return list, false
	}
	out := make([]ManualBan, 0, len(list))
	removed := false
	for _, x := range list {
		if x.IP == e {
			removed = true
			continue
		}
		out = append(out, x)
	}
	return out, removed
}

// EffectiveDeny merges the global deny list with active manual bans (sorted, unique).
func EffectiveDeny(g GlobalConfig, manual []ManualBan, now time.Time) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, e := range g.Deny {
		if _, ok := seen[e]; !ok {
			seen[e] = struct{}{}
			out = append(out, e)
		}
	}
	for _, m := range ActiveManual(manual, now) {
		if _, ok := seen[m.IP]; !ok {
			seen[m.IP] = struct{}{}
			out = append(out, m.IP)
		}
	}
	sort.Strings(out)
	return out
}

// GlobalActive reports whether anything is denied globally (decides if vhosts carry the global deny line).
func GlobalActive(st SettingStore, now time.Time) bool {
	return len(EffectiveDeny(LoadGlobal(st), LoadManual(st), now)) > 0
}

// RenderedGlobal / SetRenderedGlobal track the global-deny state currently baked into the site vhosts.
func RenderedGlobal(st SettingStore) bool {
	return st != nil && st.GetSetting(settingRenderState) == "1"
}

func SetRenderedGlobal(st SettingStore, on bool) {
	if st == nil {
		return
	}
	v := "0"
	if on {
		v = "1"
	}
	_ = st.SetSetting(settingRenderState, v, false)
}

// CleanReason strips control characters / quotes and bounds the length so a reason is safe to log and to pass as
// an exec argument or UI text.
func CleanReason(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\'' || r == '`' || r == '\\' {
			continue
		}
		b.WriteRune(r)
		if b.Len() >= 120 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// ---------------------------------------------------------------------------------------------------------------

// CountryCache stores per-country CIDR lists on disk (<dir>/<cc>.json) so Nginx rendering never needs the network.
type CountryCache struct{ Dir string }

// CountryData is one cached country list.
type CountryData struct {
	Country   string   `json:"country"`
	FetchedAt int64    `json:"fetched_at"`
	Source    string   `json:"source"`
	CIDRs     []string `json:"cidrs"`
}

func (c CountryCache) path(cc string) string {
	return filepath.Join(c.Dir, strings.ToLower(cc)+".json")
}

// Load returns the cached list for cc.
func (c CountryCache) Load(cc string) (CountryData, error) {
	var d CountryData
	if !ValidCountryCode(cc) {
		return d, fmt.Errorf("invalid country code %q", cc)
	}
	b, err := os.ReadFile(c.path(cc))
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return d, err
	}
	return d, nil
}

// Save writes the cache atomically.
func (c CountryCache) Save(d CountryData) error {
	if !ValidCountryCode(d.Country) {
		return fmt.Errorf("invalid country code %q", d.Country)
	}
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(d)
	tmp := c.path(d.Country) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path(d.Country))
}

// Collect loads the CIDRs for every requested country; missing ones are returned in missing.
func (c CountryCache) Collect(countries []string) (data map[string][]string, missing []string) {
	data = map[string][]string{}
	for _, cc := range countries {
		d, err := c.Load(cc)
		if err != nil || len(d.CIDRs) == 0 {
			missing = append(missing, cc)
			continue
		}
		data[cc] = d.CIDRs
	}
	sort.Strings(missing)
	return data, missing
}

// Status lists every cached country (code, size, age) for the UI.
func (c CountryCache) Status() []CountryStatus {
	out := []CountryStatus{}
	entries, err := os.ReadDir(c.Dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		cc := strings.ToUpper(strings.TrimSuffix(name, ".json"))
		if d, err := c.Load(cc); err == nil {
			out = append(out, CountryStatus{Country: cc, Count: len(d.CIDRs), FetchedAt: d.FetchedAt, Source: d.Source})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Country < out[j].Country })
	return out
}

// CountryStatus describes one cached country list.
type CountryStatus struct {
	Country   string `json:"country"`
	Count     int    `json:"count"`
	FetchedAt int64  `json:"fetched_at"`
	Source    string `json:"source"`
}
