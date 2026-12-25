// Package waf implements Panel's access-protection kernel: strict IP/CIDR validation, anti-lockout checks,
// Nginx rate-limit / geo / global allow-deny rendering, GeoIP country CIDR caching, fail2ban / CrowdSec
// integration, unified ban-list modelling and Nginx access-log hit statistics.
//
// The package is deliberately free of any dependency on the website manager or the HTTP layer so that all of its
// logic is unit-testable on every platform. Linux-only pieces (external binaries, log locations) degrade to
// "not installed" on other platforms.
package waf

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
)

const (
	// MinDenyPrefixV4 / MinDenyPrefixV6 bound how broad a deny entry may be so one typo cannot blackhole the Internet.
	MinDenyPrefixV4 = 8
	MinDenyPrefixV6 = 16
	// MaxListEntries caps every user-supplied list.
	MaxListEntries = 5000
)

func entryChars(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F', c == '.', c == ':', c == '/':
		default:
			return false
		}
	}
	return true
}

// ParseIPStrict parses a single textual IP address (v4 or v6, no zone, no port, no brackets).
func ParseIPStrict(raw string) (net.IP, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("empty IP")
	}
	if len(s) > 45 || !entryChars(s) || strings.Contains(s, "/") {
		return nil, fmt.Errorf("invalid IP %q", raw)
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return nil, fmt.Errorf("invalid IP %q", raw)
	}
	return ip, nil
}

// NormalizeEntry validates one IP or CIDR (IPv4 / IPv6) and returns its canonical form: single hosts keep their
// plain address, CIDRs are masked to the network address (so Nginx never warns about "meaningless low bits").
func NormalizeEntry(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("empty entry")
	}
	if len(s) > 49 || !entryChars(s) {
		return "", fmt.Errorf("invalid IP or CIDR %q", raw)
	}
	if strings.Contains(s, "/") {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			return "", fmt.Errorf("invalid CIDR %q", raw)
		}
		return n.String(), nil
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return "", fmt.Errorf("invalid IP %q", raw)
	}
	return ip.String(), nil
}

func entryNet(entry string) *net.IPNet {
	if strings.Contains(entry, "/") {
		if _, n, err := net.ParseCIDR(entry); err == nil {
			return n
		}
		return nil
	}
	ip := net.ParseIP(entry)
	if ip == nil {
		return nil
	}
	if v4 := ip.To4(); v4 != nil {
		return &net.IPNet{IP: v4, Mask: net.CIDRMask(32, 32)}
	}
	return &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)}
}

// NormalizeDenyEntry is NormalizeEntry plus the guard rails that apply only to deny rules: the entry must not be
// absurdly broad and must never cover loopback / unspecified addresses.
func NormalizeDenyEntry(raw string) (string, error) {
	e, err := NormalizeEntry(raw)
	if err != nil {
		return "", err
	}
	n := entryNet(e)
	if n == nil {
		return "", fmt.Errorf("invalid IP or CIDR %q", raw)
	}
	ones, bits := n.Mask.Size()
	if bits == 32 && ones < MinDenyPrefixV4 {
		return "", fmt.Errorf("deny entry %q is too broad (IPv4 prefix must be /%d or longer)", e, MinDenyPrefixV4)
	}
	if bits == 128 && ones < MinDenyPrefixV6 {
		return "", fmt.Errorf("deny entry %q is too broad (IPv6 prefix must be /%d or longer)", e, MinDenyPrefixV6)
	}
	if n.IP.IsUnspecified() || n.IP.IsLoopback() || n.Contains(net.IPv4(127, 0, 0, 1)) || n.Contains(net.IPv6loopback) {
		return "", fmt.Errorf("deny entry %q covers loopback/unspecified addresses", e)
	}
	return e, nil
}

// NormalizeList normalizes + de-duplicates a list. When deny is true the stricter deny guard rails apply.
func NormalizeList(in []string, deny bool) ([]string, error) {
	if len(in) > MaxListEntries {
		return nil, fmt.Errorf("too many entries (max %d)", MaxListEntries)
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var e string
		var err error
		if deny {
			e, err = NormalizeDenyEntry(raw)
		} else {
			e, err = NormalizeEntry(raw)
		}
		if err != nil {
			return nil, err
		}
		if _, dup := seen[e]; dup {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	return out, nil
}

// ContainsIP reports whether ip is matched by any entry (IP or CIDR) of the list.
func ContainsIP(entries []string, ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, e := range entries {
		if n := entryNet(strings.TrimSpace(e)); n != nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

// CheckSelfLock refuses a deny list that would cut off the administrator performing the change.
// requester is the effective client IP of the current request ("" / unparsable means "unknown", which passes);
// allow is the whitelist that would still let the requester through.
func CheckSelfLock(requester string, deny, allow []string) error {
	ip := net.ParseIP(strings.TrimSpace(requester))
	if ip == nil || ip.IsLoopback() {
		return nil
	}
	if ContainsIP(allow, ip) {
		return nil
	}
	if ContainsIP(deny, ip) {
		return fmt.Errorf("refusing to deny your own IP %s (add it to the allow list first if this is intentional)", ip.String())
	}
	return nil
}

// ValidCountryCode reports whether cc is an uppercase ISO-3166 alpha-2 style code usable for geo rules.
func ValidCountryCode(cc string) bool {
	if len(cc) != 2 {
		return false
	}
	for i := 0; i < 2; i++ {
		if cc[i] < 'A' || cc[i] > 'Z' {
			return false
		}
	}
	switch cc {
	case "XX", "ZZ", "T1", "LO":
		return false
	}
	return true
}

// NormalizeCountries upper-cases, validates, de-duplicates and sorts a country code list.
func NormalizeCountries(in []string) ([]string, error) {
	if len(in) > 300 {
		return nil, errors.New("too many countries")
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		cc := strings.ToUpper(strings.TrimSpace(raw))
		if cc == "" {
			continue
		}
		if !ValidCountryCode(cc) {
			return nil, fmt.Errorf("invalid country code %q", raw)
		}
		if _, dup := seen[cc]; dup {
			continue
		}
		seen[cc] = struct{}{}
		out = append(out, cc)
	}
	sort.Strings(out)
	return out, nil
}
