package waf

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type memSettings map[string]string

func (m memSettings) GetSetting(k string) string { return m[k] }
func (m memSettings) SetSetting(k, v string, _ bool) error {
	m[k] = v
	return nil
}

func TestValidateGlobalSelfLock(t *testing.T) {
	g := GlobalConfig{Deny: []string{"203.0.113.0/24"}}
	if _, err := ValidateGlobal(g, "203.0.113.20"); err == nil {
		t.Fatal("must refuse to deny the requester")
	}
	g.Allow = []string{"203.0.113.20"}
	out, err := ValidateGlobal(g, "203.0.113.20")
	if err != nil || len(out.Allow) != 1 || len(out.Deny) != 1 {
		t.Fatalf("allow entry should unlock: %v %+v", err, out)
	}
	if _, err := ValidateGlobal(GlobalConfig{Deny: []string{"0.0.0.0/0"}}, "198.51.100.1"); err == nil {
		t.Fatal("global deny-all must be rejected")
	}
	if _, err := ValidateGlobal(GlobalConfig{Allow: []string{"bad"}}, ""); err == nil {
		t.Fatal("invalid allow entry must be rejected")
	}
	if _, err := ValidateGlobal(GlobalConfig{Deny: []string{"2001:db8::/32"}}, "2001:db8::55"); err == nil {
		t.Fatal("IPv6 requester inside deny CIDR must be rejected")
	}
}

func TestManualBans(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	var list []ManualBan
	list, b, err := AddManual(list, "203.0.113.5", "scanner", 2, "alice", "198.51.100.1", nil, now)
	if err != nil || b.ExpiresAt != now.Add(2*time.Hour).Unix() || b.Reason != "scanner" || b.Actor != "alice" {
		t.Fatalf("add: %v %+v", err, b)
	}
	list, _, err = AddManual(list, "198.51.100.0/24", "range", 0, "alice", "198.51.100.1", nil, now)
	if err == nil {
		t.Fatalf("must refuse banning own range, list=%v", list)
	}
	list, _, err = AddManual(list, "203.0.113.5", "again", 0, "bob", "198.51.100.1", nil, now)
	if err != nil || len(list) != 1 || list[0].ExpiresAt != 0 || list[0].Reason != "again" {
		t.Fatalf("upsert: %v %+v", err, list)
	}
	if _, _, err := AddManual(list, "1.2.3.4", "x", -1, "a", "", nil, now); err == nil {
		t.Fatal("negative hours must fail")
	}
	if _, _, err := AddManual(list, "127.0.0.1", "x", 1, "a", "", nil, now); err == nil {
		t.Fatal("loopback must fail")
	}
	list = append(list, ManualBan{IP: "192.0.2.9", ExpiresAt: now.Unix() - 1})
	if act := ActiveManual(list, now); len(act) != 1 {
		t.Fatalf("expired entry must be filtered: %+v", act)
	}
	g := GlobalConfig{Deny: []string{"198.51.100.0/24", "203.0.113.5"}}
	eff := EffectiveDeny(g, list, now)
	if strings.Join(eff, ",") != "198.51.100.0/24,203.0.113.5" {
		t.Fatalf("effective deny dedup/sort: %v", eff)
	}
	rest, removed := RemoveManual(list, "203.0.113.5")
	if !removed || len(rest) != 1 {
		t.Fatalf("remove: %v %v", removed, rest)
	}
}

func TestPersistenceAndRenderState(t *testing.T) {
	st := memSettings{}
	if g := LoadGlobal(st); g.Allow == nil || g.Deny == nil {
		t.Fatal("LoadGlobal must never return nil slices")
	}
	if _, err := SaveGlobal(st, GlobalConfig{Deny: []string{"203.0.113.0/24"}}); err != nil {
		t.Fatal(err)
	}
	if g := LoadGlobal(st); len(g.Deny) != 1 || g.UpdatedAt == 0 {
		t.Fatalf("%+v", g)
	}
	now := time.Now()
	if !GlobalActive(st, now) {
		t.Fatal("global deny should be active")
	}
	SetRenderedGlobal(st, true)
	if !RenderedGlobal(st) {
		t.Fatal("render flag")
	}
	SetRenderedGlobal(st, false)
	if RenderedGlobal(st) {
		t.Fatal("render flag off")
	}
	if err := SaveManual(st, []ManualBan{{IP: "198.51.100.2", CreatedAt: 1}}); err != nil || len(LoadManual(st)) != 1 {
		t.Fatalf("manual persistence: %v", err)
	}
}

func TestCleanReason(t *testing.T) {
	if got := CleanReason(" he said \"hi\"\n`x`\\ "); got != "he said hix" {
		t.Fatalf("got %q", got)
	}
	if got := CleanReason(strings.Repeat("a", 500)); len(got) > 125 {
		t.Fatalf("not bounded: %d", len(got))
	}
}

func TestCountryCacheRoundTrip(t *testing.T) {
	c := CountryCache{Dir: filepath.Join(t.TempDir(), "geo")}
	if _, err := c.Load("CN"); err == nil {
		t.Fatal("missing cache must error")
	}
	if err := c.Save(CountryData{Country: "CN", FetchedAt: 100, Source: "test", CIDRs: []string{"1.0.0.0/24"}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Save(CountryData{Country: "../x"}); err == nil {
		t.Fatal("invalid country must not create files")
	}
	data, missing := c.Collect([]string{"CN", "RU"})
	if len(data["CN"]) != 1 || len(missing) != 1 || missing[0] != "RU" {
		t.Fatalf("collect: %v %v", data, missing)
	}
	st := c.Status()
	if len(st) != 1 || st[0].Country != "CN" || st[0].Count != 1 {
		t.Fatalf("status: %+v", st)
	}
	now := time.Unix(100, 0).Add(CountryStaleAfter + time.Hour)
	if stale := StaleCountries(c, []string{"CN", "RU"}, now); len(stale) != 2 {
		t.Fatalf("stale: %v", stale)
	}
	if stale := StaleCountries(c, []string{"CN"}, time.Unix(200, 0)); len(stale) != 0 {
		t.Fatalf("fresh must not be stale: %v", stale)
	}
}

func TestParseCIDRLines(t *testing.T) {
	got := ParseCIDRLines([]byte("# header\n1.0.0.0/24\n1.0.0.0/24\n  2400:3200::/32 # cn\nnot-a-cidr\n999.1.1.1/8\n\n10.1.2.3/8\n"))
	if strings.Join(got, ",") != "1.0.0.0/24,2400:3200::/32,10.0.0.0/8" {
		t.Fatalf("got %v", got)
	}
}

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func resp(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewBufferString(body)), Header: http.Header{}}
}

func TestFetchCountryFallbackAndCache(t *testing.T) {
	var hits []string
	client := &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
		hits = append(hits, r.URL.String())
		switch {
		case strings.Contains(r.URL.Host, "ipdeny.com") && strings.Contains(r.URL.Path, "/ipblocks/"):
			return resp(503, "down"), nil
		case strings.Contains(r.URL.Host, "githubusercontent.com") && strings.Contains(r.URL.Path, "/ipv4/"):
			return resp(200, "1.0.0.0/24\n1.0.1.0/24\n"), nil
		case strings.Contains(r.URL.Host, "githubusercontent.com") && strings.Contains(r.URL.Path, "/ipv6/"):
			return resp(200, "2400:3200::/32\n"), nil
		}
		return resp(404, ""), nil
	})}
	cache := CountryCache{Dir: t.TempDir()}
	d, err := FetchCountry(context.Background(), client, cache, "CN", time.Unix(1000, 0))
	if err != nil {
		t.Fatalf("fetch: %v (hits %v)", err, hits)
	}
	if d.Source != "country-ip-blocks" || len(d.CIDRs) != 3 {
		t.Fatalf("data: %+v", d)
	}
	if got, err := cache.Load("CN"); err != nil || len(got.CIDRs) != 3 {
		t.Fatalf("cache not persisted: %v", err)
	}
	if _, err := FetchCountry(context.Background(), client, cache, "ZZ", time.Now()); err == nil {
		t.Fatal("invalid country must fail before any request")
	}
	bad := &http.Client{Transport: rtFunc(func(r *http.Request) (*http.Response, error) { return resp(200, "<html>oops</html>"), nil })}
	if _, err := FetchCountry(context.Background(), bad, cache, "RU", time.Now()); err == nil {
		t.Fatal("garbage body must not be cached as success")
	}
	if _, err := cache.Load("RU"); err == nil {
		t.Fatal("failed fetch must not leave cache")
	}
}
