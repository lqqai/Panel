package waf

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// countrySources are tried in order; every source is a plain-text "one CIDR per line" file per country.
// ipdeny.com publishes aggregated zone files (IPv4 + IPv6); the GitHub mirror is a fallback for IPv4.
var countrySources = []struct {
	name string
	v4   string
	v6   string
}{
	{
		name: "ipdeny.com",
		v4:   "https://www.ipdeny.com/ipblocks/data/aggregated/%s-aggregated.zone",
		v6:   "https://www.ipdeny.com/ipv6/ipaddresses/aggregated/%s-aggregated.zone",
	},
	{
		name: "country-ip-blocks",
		v4:   "https://raw.githubusercontent.com/herrbischoff/country-ip-blocks/master/ipv4/%s.cidr",
		v6:   "https://raw.githubusercontent.com/herrbischoff/country-ip-blocks/master/ipv6/%s.cidr",
	},
}

// CountryStaleAfter is the age after which a cached list should be refreshed.
const CountryStaleAfter = 7 * 24 * time.Hour

const maxCountryBody = 8 << 20

// ParseCIDRLines extracts valid, canonical CIDRs from a text body (comments and junk lines are dropped).
func ParseCIDRLines(body []byte) []string {
	seen := map[string]struct{}{}
	out := []string{}
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		if i := strings.IndexAny(ln, " \t#"); i > 0 {
			ln = ln[:i]
		}
		e, err := NormalizeEntry(ln)
		if err != nil {
			continue
		}
		if _, dup := seen[e]; dup {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	return out
}

func fetchText(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Panel-WAF/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxCountryBody))
	if err != nil {
		return nil, err
	}
	return b, nil
}

// FetchCountry downloads the IPv4 (required) and IPv6 (best effort) CIDR lists of a country and stores them in the
// cache. It never returns an empty list as success.
func FetchCountry(ctx context.Context, client *http.Client, cache CountryCache, cc string, now time.Time) (CountryData, error) {
	var d CountryData
	if !ValidCountryCode(cc) {
		return d, fmt.Errorf("invalid country code %q", cc)
	}
	if client == nil {
		return d, fmt.Errorf("no HTTP client")
	}
	low := strings.ToLower(cc)
	var lastErr error
	for _, src := range countrySources {
		v4, err := fetchText(ctx, client, fmt.Sprintf(src.v4, low))
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", src.name, err)
			continue
		}
		list := ParseCIDRLines(v4)
		if len(list) == 0 {
			lastErr = fmt.Errorf("%s: empty IPv4 list for %s", src.name, cc)
			continue
		}
		if v6, err6 := fetchText(ctx, client, fmt.Sprintf(src.v6, low)); err6 == nil {
			list = append(list, ParseCIDRLines(v6)...)
		}
		d = CountryData{Country: cc, FetchedAt: now.Unix(), Source: src.name, CIDRs: list}
		if err := cache.Save(d); err != nil {
			return d, err
		}
		return d, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no source available")
	}
	return d, lastErr
}

// StaleCountries returns the subset of countries whose cache is missing or older than CountryStaleAfter.
func StaleCountries(cache CountryCache, countries []string, now time.Time) []string {
	var out []string
	for _, cc := range countries {
		d, err := cache.Load(cc)
		if err != nil || len(d.CIDRs) == 0 || now.Sub(time.Unix(d.FetchedAt, 0)) > CountryStaleAfter {
			out = append(out, cc)
		}
	}
	return out
}
