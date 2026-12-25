package cve

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestSanitizePackages(t *testing.T) {
	got, err := SanitizePackages([]string{"curl", "curl", " openssl ", "", "libssl3:amd64", "g++"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"curl", "g++", "libssl3:amd64", "openssl"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	bad := [][]string{
		{"-bad"},
		{"curl;rm"},
		{"a b"},
		{"../etc"},
		{"$(id)"},
	}
	for _, tc := range bad {
		if _, err := SanitizePackages(tc); err == nil {
			t.Fatalf("expected error for %v", tc)
		}
	}
}

func TestParseAptUpgradable(t *testing.T) {
	sample := `Listing...
apt-utils/stable,stable-security 3.0.4 amd64 [upgradable from: 3.0.3]
base-files/stable 13.8+deb13u8 amd64 [upgradable from: 13.8+deb13u6]
dbus-daemon/stable-security 1.16.6-0+deb13u1 amd64 [upgradable from: 1.16.2-2]
libc6/stable-security 2.41-12+deb13u6 amd64 [upgradable from: 2.41-12+deb13u3]
`
	sec, total := ParseAptUpgradable(sample)
	if total != 4 {
		t.Fatalf("expected total=4, got %d", total)
	}
	if len(sec) != 3 {
		t.Fatalf("expected 3 security updates, got %d (%+v)", len(sec), sec)
	}
	if sec[0].Package != "apt-utils" || sec[0].CurrentVersion != "3.0.3" || sec[0].CandidateVersion != "3.0.4" {
		t.Fatalf("unexpected first security update: %+v", sec[0])
	}
	if sec[1].Package != "dbus-daemon" || sec[2].Package != "libc6" {
		t.Fatalf("unexpected security update order: %+v", sec)
	}
}

func TestParseAptPolicy(t *testing.T) {
	sample := `curl:
  Installed: 8.14.1-2+deb13u7
  Candidate: 8.14.1-2+deb13u7
  Version table:
 *** 8.14.1-2+deb13u7 500
libc6:
  Installed: 2.41-12+deb13u3
  Candidate: 2.41-12+deb13u6
`
	pol := ParseAptPolicy(sample)
	if pol["curl"] != [2]string{"8.14.1-2+deb13u7", "8.14.1-2+deb13u7"} {
		t.Fatalf("unexpected curl policy: %v", pol["curl"])
	}
	if pol["libc6"] != [2]string{"2.41-12+deb13u3", "2.41-12+deb13u6"} {
		t.Fatalf("unexpected libc6 policy: %v", pol["libc6"])
	}
}

func TestMapOSVSeverity(t *testing.T) {
	if got := MapOSVSeverity("unimportant", "HIGH"); got != "UNIMPORTANT" {
		t.Fatalf("expected UNIMPORTANT, got %s", got)
	}
	if got := MapOSVSeverity("medium", ""); got != "MEDIUM" {
		t.Fatalf("expected MEDIUM, got %s", got)
	}
	if got := MapOSVSeverity("", "CRITICAL"); got != "CRITICAL" {
		t.Fatalf("expected CRITICAL, got %s", got)
	}
	if got := MapOSVSeverity("", "MODERATE"); got != "MEDIUM" {
		t.Fatalf("expected MEDIUM for MODERATE, got %s", got)
	}
	if got := MapOSVSeverity("", ""); got != "UNKNOWN" {
		t.Fatalf("expected UNKNOWN, got %s", got)
	}
}

func TestFilterPatchableFindings(t *testing.T) {
	in := []Finding{
		{ID: "CVE-1", Package: "curl", Upgradable: false, FixedVersion: ""},
		{ID: "CVE-2", Package: "openssl", Upgradable: true, FixedVersion: ""},
		{ID: "CVE-3", Package: "zlib", Upgradable: false, FixedVersion: "1.3.1"},
		{ID: "CVE-4", Package: "bash", Upgradable: false, FixedVersion: "   "},
	}
	got := FilterPatchableFindings(in)
	if len(got) != 2 || got[0].ID != "CVE-2" || got[1].ID != "CVE-3" {
		t.Fatalf("unexpected filtered findings: %+v", got)
	}
}

func TestParseCVSSV3Score(t *testing.T) {
	cases := []struct {
		vec  string
		want float64
		ok   bool
	}{
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", 9.8, true},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H", 7.5, true},
		{"CVSS:3.1/AV:N/AC:L/PR:L/UI:R/S:C/C:L/I:L/A:N", 5.4, true},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:L", 5.3, true},
		{"CVSS:3.0/AV:P/AC:H/PR:H/UI:R/S:U/C:L/I:N/A:N", 1.6, true},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:N", 0.0, true},
		{"INVALID", 0.0, false},
	}
	for _, tc := range cases {
		got, ok := ParseCVSSV3Score(tc.vec)
		if ok != tc.ok {
			t.Fatalf("%s: ok=%v want %v", tc.vec, ok, tc.ok)
		}
		if ok && math.Abs(got-tc.want) > 0.001 {
			t.Fatalf("%s: got %.1f want %.1f", tc.vec, got, tc.want)
		}
	}
}

func TestParseOSEcosystem(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"debian12", "ID=debian\nVERSION_ID=\"12\"\n", "Debian:12"},
		{"debian13_minor", "ID=debian\nVERSION_ID=\"13.1\"\n", "Debian:13"},
		{"debian_codename", "ID=debian\nVERSION_CODENAME=trixie\n", "Debian:13"},
		{"ubuntu2404", "ID=ubuntu\nVERSION_ID=\"24.04\"\n", "Ubuntu:24.04"},
		{"alpine320", "ID=alpine\nVERSION_ID=3.20.3\n", "Alpine:v3.20"},
		{"almalinux9", "ID=almalinux\nVERSION_ID=\"9.4\"\n", "AlmaLinux:9"},
		{"rocky9", "ID=rocky\nVERSION_ID=\"9.3\"\n", "Rocky Linux:9"},
		{"rhel9", "ID=rhel\nVERSION_ID=\"9.4\"\n", "Red Hat:enterprise_linux:9::baseos"},
	}
	for _, tc := range cases {
		if got := parseOSEcosystem(tc.raw); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestParseDpkgInstalled(t *testing.T) {
	raw := strings.Join([]string{
		"install ok installed\tlibssl3t64\topenssl\t3.5.0-1\t3.5.0-1",
		"install ok installed\topenssl\topenssl\t3.5.0-1\t3.5.0-1",
		"deinstall ok config-files\told-pkg\told-pkg\t1.0\t1.0",
		"install ok installed\tlinux-image-6.12.27-amd64\tlinux-signed-amd64\t6.12.27+1\t6.12.27-1",
		"install ok installed\tlibc6\tglibc\t2.41-6\t2.41-6",
		"install ok installed\tpython3.13\tpython3.13\t3.13.2-1\t3.13.2-1",
		"install ok installed\tredis-server\tredis\t5:7.2.4-1\t5:7.2.4-1",
		"install ok installed\tnginx\tnginx\t1.26.3-1\t1.26.3-1",
	}, "\n")
	groups, total := ParseDpkgInstalled(raw, "Debian:13")
	if total != 7 {
		t.Fatalf("expected total=7 installed packages (excluding deinstall), got %d", total)
	}
	byName := make(map[string]osPkgGroup, len(groups))
	for _, g := range groups {
		byName[g.OSVName] = g
	}
	if len(groups) != 6 {
		t.Fatalf("expected 6 deduplicated source groups, got %d (%+v)", len(groups), groups)
	}
	if g, ok := byName["openssl"]; !ok || !reflect.DeepEqual(g.BinPkgs, []string{"libssl3t64", "openssl"}) {
		t.Fatalf("unexpected openssl group: %+v", g)
	}
	if g, ok := byName["linux"]; !ok || g.OSVVer != "6.12.27-1" {
		t.Fatalf("expected linux-signed-amd64 normalized to linux with binary version 6.12.27-1, got %+v", g)
	}
	for _, must := range []string{"glibc", "python3.13", "redis", "nginx"} {
		if _, ok := byName[must]; !ok {
			t.Fatalf("expected non-whitelisted package %s to be scanned", must)
		}
	}
}

func TestBuildFindingFromOSV(t *testing.T) {
	// 1. Ubuntu:24.04 must match Ubuntu:24.04:LTS and ignore Ubuntu:Pro:14.04:LTS
	ubuntuRaw := `{
		"id": "USN-9466-1",
		"published": "2026-12-10T00:00:00Z",
		"summary": "openssl - security update",
		"affected": [
			{
				"package": {"name": "openssl", "ecosystem": "Ubuntu:Pro:14.04:LTS"},
				"ranges": [{"type": "ECOSYSTEM", "events": [{"introduced": "0"}]}]
			},
			{
				"package": {"name": "openssl", "ecosystem": "Ubuntu:24.04:LTS"},
				"ranges": [{"type": "ECOSYSTEM", "events": [{"introduced": "0"}, {"fixed": "3.0.13-0ubuntu3.18"}]}],
				"database_specific": {"cves_map": {"ecosystem": "Ubuntu:24.04:LTS", "cves": [{"id": "CVE-2026-84786", "severity": [{"type": "Ubuntu", "score": "medium"}]}]}}
			}
		]
	}`
	var uv osvVuln
	if err := json.Unmarshal([]byte(ubuntuRaw), &uv); err != nil {
		t.Fatal(err)
	}
	uf := buildFindingFromOSV("os", "openssl", "openssl", "3.0.13-0ubuntu3.1", "Ubuntu:24.04", uv)
	if uf.FixedVersion != "3.0.13-0ubuntu3.18" {
		t.Fatalf("expected Ubuntu 24.04 LTS fixed version, got %q", uf.FixedVersion)
	}
	if uf.Published != "2026-12-10" || len(uf.Aliases) != 1 || uf.Aliases[0] != "CVE-2026-84786" {
		t.Fatalf("unexpected published/aliases: %+v", uf)
	}
	if uf.Severity != "MEDIUM" {
		t.Fatalf("expected Ubuntu medium severity, got %q", uf.Severity)
	}

	// 2. Go multi-package advisory & branch-specific fixed version
	goRaw := `{
		"id": "GO-2026-7052",
		"published": "2026-12-01T10:00:00Z",
		"aliases": ["CVE-2026-99999"],
		"summary": "HTTP/2 trailer handling bug",
		"affected": [
			{
				"package": {"name": "stdlib", "ecosystem": "Go"},
				"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.24.11"}, {"introduced": "1.25.0"}, {"fixed": "1.25.5"}, {"introduced": "1.26.0"}, {"fixed": "1.26.1"}]}]
			},
			{
				"package": {"name": "golang.org/x/net", "ecosystem": "Go"},
				"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "0.64.0"}]}]
			}
		]
	}`
	var gv osvVuln
	if err := json.Unmarshal([]byte(goRaw), &gv); err != nil {
		t.Fatal(err)
	}
	gfStd := buildFindingFromOSV("panel", "stdlib", "stdlib", "1.26.0", "Go", gv)
	if gfStd.FixedVersion != "1.26.1" {
		t.Fatalf("expected Go 1.26 branch fixed version 1.26.1, got %q", gfStd.FixedVersion)
	}
	gfNet := buildFindingFromOSV("panel", "golang.org/x/net", "golang.org/x/net", "0.60.0", "Go", gv)
	if gfNet.FixedVersion != "0.64.0" {
		t.Fatalf("expected golang.org/x/net fixed version 0.64.0, got %q", gfNet.FixedVersion)
	}

	// 3. Brand-new Debian CVE with "not yet assigned" urgency and CVSS v3 vector
	debRaw := `{
		"id": "DEBIAN-CVE-2026-120664",
		"published": "2026-12-22T14:19:24Z",
		"severity": [{"type": "CVSS_V3", "score": "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H"}],
		"affected": [
			{
				"package": {"name": "openssl", "ecosystem": "Debian:13"},
				"ecosystem_specific": {"urgency": "not yet assigned"},
				"ranges": [{"type": "ECOSYSTEM", "events": [{"introduced": "0"}]}]
			}
		]
	}`
	var dv osvVuln
	if err := json.Unmarshal([]byte(debRaw), &dv); err != nil {
		t.Fatal(err)
	}
	df := buildFindingFromOSV("os", "openssl", "openssl", "3.5.0-1", "Debian:13", dv)
	if df.Severity != "HIGH" {
		t.Fatalf("expected HIGH from CVSS v3 7.5 when urgency=not yet assigned, got %q", df.Severity)
	}

	// 4. Distro advisory defaults to HIGH when severity fields are absent
	dsaRaw := `{"id": "DSA-6682-1", "published": "2026-12-04T00:00:00Z", "summary": "openssl - security update", "affected": [{"package": {"name": "openssl", "ecosystem": "Debian:13"}, "ranges": [{"type": "ECOSYSTEM", "events": [{"introduced": "0"}, {"fixed": "3.5.10-1~deb13u1"}]}]}]}`
	var dsa osvVuln
	if err := json.Unmarshal([]byte(dsaRaw), &dsa); err != nil {
		t.Fatal(err)
	}
	dsaf := buildFindingFromOSV("os", "openssl", "openssl", "3.5.0-1", "Debian:13", dsa)
	if dsaf.Severity != "HIGH" || dsaf.FixedVersion != "3.5.10-1~deb13u1" {
		t.Fatalf("unexpected DSA finding: %+v", dsaf)
	}
}

func TestMergeSecurityUpdateFindings(t *testing.T) {
	base := []Finding{
		{ID: "DSA-1", Scope: "os", Package: "openssl", Upgradable: true, FixedVersion: "3.5.10"},
		{ID: "DSA-2", Scope: "os", Package: "curl", Upgradable: false, FixedVersion: "8.14.2"},
	}
	updates := []SecurityUpdate{
		{Package: "openssl", CurrentVersion: "3.5.0", CandidateVersion: "3.5.10", Suite: "stable-security"},
		{Package: "curl", CurrentVersion: "8.14.1", CandidateVersion: "8.14.2", Suite: "stable-security"},
		{Package: "sudo", CurrentVersion: "1.9.16", CandidateVersion: "1.9.17", Suite: "stable-security"},
	}
	merged := MergeSecurityUpdateFindings(base, updates)
	if len(merged) != 4 {
		t.Fatalf("expected 4 findings (curl + sudo added, openssl skipped), got %d: %+v", len(merged), merged)
	}
	if merged[2].ID != "SEC-UPDATE-curl" || merged[3].ID != "SEC-UPDATE-sudo" {
		t.Fatalf("unexpected merged IDs: %+v", merged[2:])
	}
}

func TestScanWithMockOSV(t *testing.T) {
	// Build a mock OSV server that exercises:
	// - paginated /v1/querybatch (next_page_token)
	// - normal package via POST /v1/query
	// - mega-package (>250 vulns) selecting DSA + newest 2026 CVEs via GET /v1/vulns/{id}
	// - unpatched HIGH CVE separation and SQLite Latest() round-trip
	vulnDB := make(map[string]osvVuln)
	var page1, page2 []osvBatchVuln
	for i := 1; i <= 260; i++ {
		id := fmt.Sprintf("DEBIAN-CVE-2020-%04d", i)
		page1 = append(page1, osvBatchVuln{ID: id, Modified: "2020-01-01T00:00:00Z"})
		var v osvVuln
		v.ID = id
		v.Published = "2020-01-01T00:00:00Z"
		v.Summary = "old kernel issue"
		vulnDB[id] = v
	}
	newestID := "DEBIAN-CVE-2026-157519"
	dsaID := "DSA-6682-1"
	unpatchedID := "DEBIAN-CVE-2026-120664"
	page2 = append(page2,
		osvBatchVuln{ID: newestID, Modified: "2026-12-22T14:20:54Z"},
		osvBatchVuln{ID: dsaID, Modified: "2026-12-04T06:29:02Z"},
		osvBatchVuln{ID: unpatchedID, Modified: "2026-12-22T14:19:24Z"},
	)
	vulnDB[newestID] = osvVuln{
		ID:        newestID,
		Published: "2026-12-22T14:20:54Z",
		Summary:   "latest 2026 kernel vulnerability",
		Severity:  []osvSeverity{{Type: "CVSS_V3", Score: "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"}},
		Affected: []osvAffected{{
			Package: struct {
				Name      string `json:"name"`
				Ecosystem string `json:"ecosystem"`
			}{Name: "linux", Ecosystem: "Debian:13"},
			Ranges: []osvRange{{Type: "ECOSYSTEM", Events: []osvRangeEvent{{Introduced: "0"}, {Fixed: "6.12.99-1"}}}},
		}},
	}
	vulnDB[dsaID] = osvVuln{
		ID:        dsaID,
		Published: "2026-12-04T00:00:00Z",
		Summary:   "linux - security update",
		Affected: []osvAffected{{
			Package: struct {
				Name      string `json:"name"`
				Ecosystem string `json:"ecosystem"`
			}{Name: "linux", Ecosystem: "Debian:13"},
			Ranges: []osvRange{{Type: "ECOSYSTEM", Events: []osvRangeEvent{{Introduced: "0"}, {Fixed: "6.12.90-1"}}}},
		}},
	}
	vulnDB[unpatchedID] = osvVuln{
		ID:        unpatchedID,
		Published: "2026-12-22T14:19:24Z",
		Summary:   "zero-day unpatched high severity issue",
		Severity:  []osvSeverity{{Type: "CVSS_V3", Score: "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H"}},
		Affected: []osvAffected{{
			Package: struct {
				Name      string `json:"name"`
				Ecosystem string `json:"ecosystem"`
			}{Name: "linux", Ecosystem: "Debian:13"},
			Ranges: []osvRange{{Type: "ECOSYSTEM", Events: []osvRangeEvent{{Introduced: "0"}}}},
		}},
	}

	opensslVuln := osvVuln{
		ID:        "DSA-9999-1",
		Published: "2026-12-20T00:00:00Z",
		Summary:   "openssl security fix",
		Affected: []osvAffected{{
			Package: struct {
				Name      string `json:"name"`
				Ecosystem string `json:"ecosystem"`
			}{Name: "openssl", Ecosystem: "Debian:13"},
			Ranges: []osvRange{{Type: "ECOSYSTEM", Events: []osvRangeEvent{{Introduced: "0"}, {Fixed: "3.5.10-1~deb13u1"}}}},
		}},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/querybatch":
			var req struct {
				Queries []osvQuery `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			type resItem struct {
				Vulns         []osvBatchVuln `json:"vulns"`
				NextPageToken string         `json:"next_page_token,omitempty"`
			}
			resp := struct {
				Results []resItem `json:"results"`
			}{}
			for _, q := range req.Queries {
				switch q.Package.Name {
				case "linux":
					if q.PageToken == "" {
						resp.Results = append(resp.Results, resItem{Vulns: page1, NextPageToken: "page2"})
					} else {
						resp.Results = append(resp.Results, resItem{Vulns: page2})
					}
				case "openssl":
					resp.Results = append(resp.Results, resItem{Vulns: []osvBatchVuln{{ID: opensslVuln.ID, Modified: opensslVuln.Published}}})
				default:
					resp.Results = append(resp.Results, resItem{})
				}
			}
			_ = json.NewEncoder(w).Encode(resp)
		case "/v1/query":
			var q osvQuery
			_ = json.NewDecoder(r.Body).Decode(&q)
			if q.Package.Name == "openssl" {
				_ = json.NewEncoder(w).Encode(map[string]any{"vulns": []osvVuln{opensslVuln}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"vulns": []osvVuln{}})
		default:
			if strings.HasPrefix(r.URL.Path, "/v1/vulns/") {
				id := strings.TrimPrefix(r.URL.Path, "/v1/vulns/")
				if v, ok := vulnDB[id]; ok {
					_ = json.NewEncoder(w).Encode(v)
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	svc := NewService(st)
	svc.osvBaseURL = srv.URL

	groups := []osPkgGroup{
		{OSVName: "linux", OSVVer: "6.12.27-1", Ecosystem: "Debian:13", BinPkgs: []string{"linux-image-6.12.27-amd64"}, BinVers: map[string]string{"linux-image-6.12.27-amd64": "6.12.27-1"}},
		{OSVName: "openssl", OSVVer: "3.5.0-1", Ecosystem: "Debian:13", BinPkgs: []string{"openssl"}, BinVers: map[string]string{"openssl": "3.5.0-1"}},
	}
	rawOS, err := svc.scanOSGroups(groups)
	if err != nil {
		t.Fatalf("scanOSGroups failed: %v", err)
	}
	patched := FilterPatchableFindings(rawOS)
	unpatched := FilterHighUnpatchedFindings(rawOS)

	foundIDs := make(map[string]Finding)
	for _, f := range patched {
		foundIDs[f.ID] = f
	}
	for _, wantID := range []string{newestID, dsaID, opensslVuln.ID} {
		if _, ok := foundIDs[wantID]; !ok {
			t.Fatalf("missing expected latest finding %s in %+v", wantID, patched)
		}
	}
	if foundIDs[newestID].Severity != "CRITICAL" {
		t.Fatalf("expected %s to be CRITICAL, got %s", newestID, foundIDs[newestID].Severity)
	}
	if len(unpatched) != 1 || unpatched[0].ID != unpatchedID {
		t.Fatalf("expected unpatched high finding %s, got %+v", unpatchedID, unpatched)
	}

	// Verify DB round-trip for scope='unpatched' in Latest()
	uJSON, _ := json.Marshal(unpatched)
	_, err = st.DB.Exec(`INSERT INTO cve_scans(id, node_id, scope, total_packages, vuln_count, high_count, findings_json, scanned_at) VALUES ('cve_u1', 'local', 'unpatched', 2, 1, 0, ?, 1700000000)`, string(uJSON))
	if err != nil {
		t.Fatal(err)
	}
	latest := svc.Latest()
	if len(latest.UnpatchedFindings) != 1 || latest.UnpatchedFindings[0].ID != unpatchedID {
		t.Fatalf("Latest() failed to restore unpatched findings: %+v", latest.UnpatchedFindings)
	}
}
