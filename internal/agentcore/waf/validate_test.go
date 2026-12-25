package waf

import (
	"net"
	"strings"
	"testing"
)

func TestNormalizeEntry(t *testing.T) {
	ok := map[string]string{
		"1.2.3.4":             "1.2.3.4",
		" 10.0.0.5/24 ":       "10.0.0.0/24",
		"2001:db8::1":         "2001:db8::1",
		"2001:DB8::/32":       "2001:db8::/32",
		"::ffff:1.2.3.4":      "1.2.3.4",
		"203.0.113.9/32":      "203.0.113.9/32",
		"fe80::1":             "fe80::1",
		"2001:db8:0:0:0::/48": "2001:db8::/48",
	}
	for in, want := range ok {
		got, err := NormalizeEntry(in)
		if err != nil || got != want {
			t.Errorf("NormalizeEntry(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"", "   ", "1.2.3", "1.2.3.4/33", "1.2.3.4/", "2001:db8::/129", "abc", "1.2.3.4;deny all", "1.2.3.4 5.6.7.8",
		"1.2.3.4\nallow all", "$(id)", "1.2.3.4/24/8", "fe80::1%eth0", "[::1]", "1.2.3.4:80", "-1.2.3.4", "1.2.3.4}",
		strings.Repeat("1", 60),
	}
	for _, in := range bad {
		if got, err := NormalizeEntry(in); err == nil {
			t.Errorf("NormalizeEntry(%q) accepted as %q", in, got)
		}
	}
}

func TestNormalizeDenyEntryGuards(t *testing.T) {
	for _, in := range []string{"0.0.0.0/0", "0.0.0.0", "::/0", "127.0.0.1", "127.0.0.0/8", "::1", "::", "4.0.0.0/7", "2000::/8", "::/16"} {
		if got, err := NormalizeDenyEntry(in); err == nil {
			t.Errorf("deny entry %q should be rejected, got %q", in, got)
		}
	}
	for _, in := range []string{"1.2.3.4", "8.0.0.0/8", "198.51.100.0/24", "2001:db8::/32", "2400:cb00::/32"} {
		if _, err := NormalizeDenyEntry(in); err != nil {
			t.Errorf("deny entry %q should be accepted: %v", in, err)
		}
	}
}

func TestNormalizeListDedupAndLimit(t *testing.T) {
	got, err := NormalizeList([]string{"1.2.3.4", " 1.2.3.4 ", "", "10.0.0.7/24", "10.0.0.0/24"}, false)
	if err != nil || len(got) != 2 || got[0] != "1.2.3.4" || got[1] != "10.0.0.0/24" {
		t.Fatalf("unexpected list %v err=%v", got, err)
	}
	if _, err := NormalizeList([]string{"1.2.3.4", "nope"}, false); err == nil {
		t.Fatal("expected error for invalid entry")
	}
	big := make([]string, MaxListEntries+1)
	for i := range big {
		big[i] = "1.2.3.4"
	}
	if _, err := NormalizeList(big, false); err == nil {
		t.Fatal("expected too-many-entries error")
	}
}

func TestParseIPStrict(t *testing.T) {
	if _, err := ParseIPStrict("1.2.3.4/32"); err == nil {
		t.Fatal("CIDR must be rejected by ParseIPStrict")
	}
	if ip, err := ParseIPStrict(" 2001:db8::5 "); err != nil || ip.String() != "2001:db8::5" {
		t.Fatalf("got %v %v", ip, err)
	}
	for _, in := range []string{"", "x", "-v", "1.2.3.4 -x", "1.2.3.4;ls"} {
		if _, err := ParseIPStrict(in); err == nil {
			t.Errorf("ParseIPStrict(%q) should fail", in)
		}
	}
}

func TestContainsIPAndSelfLock(t *testing.T) {
	deny := []string{"203.0.113.0/24", "2001:db8:abcd::/48", "198.51.100.7"}
	if !ContainsIP(deny, net.ParseIP("203.0.113.55")) || !ContainsIP(deny, net.ParseIP("2001:db8:abcd:1::9")) || !ContainsIP(deny, net.ParseIP("198.51.100.7")) {
		t.Fatal("expected matches")
	}
	if ContainsIP(deny, net.ParseIP("203.0.114.1")) || ContainsIP(deny, nil) {
		t.Fatal("unexpected match")
	}

	if err := CheckSelfLock("203.0.113.77", deny, nil); err == nil {
		t.Fatal("must refuse to deny requester inside CIDR")
	}
	if err := CheckSelfLock("2001:db8:abcd::1", deny, nil); err == nil {
		t.Fatal("must refuse to deny IPv6 requester inside CIDR")
	}
	if err := CheckSelfLock("203.0.113.77", deny, []string{"203.0.113.77"}); err != nil {
		t.Fatalf("explicit allow entry should permit: %v", err)
	}
	for _, unknown := range []string{"", "garbage", "127.0.0.1", "::1"} {
		if err := CheckSelfLock(unknown, []string{"0.0.0.0/0"}, nil); err != nil {
			t.Fatalf("requester %q should not be evaluated: %v", unknown, err)
		}
	}
	if err := CheckSelfLock("192.0.2.1", deny, nil); err != nil {
		t.Fatalf("unrelated requester must pass: %v", err)
	}
}

func TestNormalizeCountries(t *testing.T) {
	got, err := NormalizeCountries([]string{"cn", " us ", "CN", "", "ru"})
	if err != nil || strings.Join(got, ",") != "CN,RU,US" {
		t.Fatalf("got %v %v", got, err)
	}
	for _, bad := range []string{"C", "CHN", "1A", "ZZ", "XX", "LO", "c n"} {
		if _, err := NormalizeCountries([]string{bad}); err == nil {
			t.Errorf("country %q should be rejected", bad)
		}
	}
}
