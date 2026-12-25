package cve

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"panel/internal/agentcore/hostsys"
	"panel/internal/server/proxyhttp"
	"panel/internal/server/tasks"
	"panel/internal/store"
	"panel/internal/vault"
)

const defaultOSVBaseURL = "https://api.osv.dev"

type Finding struct {
	ID               string   `json:"id"`
	Scope            string   `json:"scope"`
	Package          string   `json:"package"`
	Version          string   `json:"version"`
	FixedVersion     string   `json:"fixed_version,omitempty"`
	CandidateVersion string   `json:"candidate_version,omitempty"`
	Upgradable       bool     `json:"upgradable"`
	Urgency          string   `json:"urgency,omitempty"`
	Summary          string   `json:"summary"`
	Severity         string   `json:"severity"`
	Published        string   `json:"published,omitempty"`
	Aliases          []string `json:"aliases,omitempty"`
}

type SecurityUpdate struct {
	Package          string `json:"package"`
	CurrentVersion   string `json:"current_version"`
	CandidateVersion string `json:"candidate_version"`
	Suite            string `json:"suite"`
}

type ScanReport struct {
	PanelGoVersion    string           `json:"panel_go_version"`
	PanelModules      int              `json:"panel_modules"`
	PanelFindings     []Finding        `json:"panel_findings"`
	OSPackageCount    int              `json:"os_package_count"`
	OSFindings        []Finding        `json:"os_findings"`
	UnpatchedFindings []Finding        `json:"unpatched_findings,omitempty"`
	SecurityUpdates   []SecurityUpdate `json:"security_updates"`
	UpgradableTotal   int              `json:"upgradable_total"`
	ScannedAt         int64            `json:"scanned_at"`
}

type osvSeverity struct {
	Type  string `json:"type"`
	Score string `json:"score"`
}

type osvRangeEvent struct {
	Introduced string `json:"introduced"`
	Fixed      string `json:"fixed"`
}

type osvRange struct {
	Type   string          `json:"type"`
	Events []osvRangeEvent `json:"events"`
}

type osvAffected struct {
	Package struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	} `json:"package"`
	EcosystemSpecific struct {
		Urgency string `json:"urgency"`
	} `json:"ecosystem_specific"`
	DatabaseSpecific struct {
		CVEsMap struct {
			Ecosystem string `json:"ecosystem"`
			CVEs      []struct {
				ID       string        `json:"id"`
				Severity []osvSeverity `json:"severity"`
			} `json:"cves"`
		} `json:"cves_map"`
	} `json:"database_specific"`
	Ranges []osvRange `json:"ranges"`
}

type osvVuln struct {
	ID               string        `json:"id"`
	Summary          string        `json:"summary"`
	Details          string        `json:"details"`
	Published        string        `json:"published"`
	Modified         string        `json:"modified"`
	Aliases          []string      `json:"aliases"`
	Related          []string      `json:"related"`
	Severity         []osvSeverity `json:"severity"`
	DatabaseSpecific struct {
		Severity string `json:"severity"`
	} `json:"database_specific"`
	Affected []osvAffected `json:"affected"`
}

type osvQuery struct {
	Package struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	} `json:"package"`
	Version   string `json:"version"`
	PageToken string `json:"page_token,omitempty"`
}

type osvBatchVuln struct {
	ID       string `json:"id"`
	Modified string `json:"modified"`
}

type osPkgGroup struct {
	OSVName   string
	OSVVer    string
	Ecosystem string
	BinPkgs   []string
	BinVers   map[string]string
}

type cachedVuln struct {
	Modified  string
	Vuln      osvVuln
	FetchedAt time.Time
}

type Service struct {
	st         *store.Store
	osvBaseURL string
	cacheMu    sync.RWMutex
	vulnCache  map[string]cachedVuln
}

func NewService(st *store.Store) *Service {
	return &Service{
		st:        st,
		vulnCache: make(map[string]cachedVuln),
	}
}

func (s *Service) osvBase() string {
	if s != nil && strings.TrimSpace(s.osvBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(s.osvBaseURL), "/")
	}
	return defaultOSVBaseURL
}

var (
	reDebPkg = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.+:-]{0,127}$`)
	reCVENum = regexp.MustCompile(`CVE-(\d{4})-(\d+)`)
)

// SanitizePackages validates Debian package names, deduplicates them, and returns a sorted slice.
func SanitizePackages(pkgs []string) ([]string, error) {
	seen := make(map[string]struct{}, len(pkgs))
	out := make([]string, 0, len(pkgs))
	for _, raw := range pkgs {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if !reDebPkg.MatchString(p) {
			return nil, fmt.Errorf("invalid package name: %q", p)
		}
		if _, ok := seen[p]; !ok {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

// MapOSVSeverity maps OSV ecosystem urgency and database severity into normalized severity labels.
func MapOSVSeverity(urgency, dbSeverity string) string {
	switch strings.ToLower(strings.TrimSpace(urgency)) {
	case "unimportant":
		return "UNIMPORTANT"
	case "high", "end-of-life":
		return "HIGH"
	case "medium":
		return "MEDIUM"
	case "low":
		return "LOW"
	}
	switch strings.ToUpper(strings.TrimSpace(dbSeverity)) {
	case "CRITICAL", "HIGH", "MEDIUM", "LOW":
		return strings.ToUpper(strings.TrimSpace(dbSeverity))
	case "MODERATE":
		return "MEDIUM"
	}
	return "UNKNOWN"
}

func cvssRoundup(val float64) float64 {
	intInput := int64(math.Round(val * 100000))
	if intInput%10000 == 0 {
		return float64(intInput) / 100000.0
	}
	return (math.Floor(float64(intInput)/10000.0) + 1) / 10.0
}

// ParseCVSSV3Score calculates the base score for a CVSS v3.0 / v3.1 vector string per FIRST spec.
func ParseCVSSV3Score(vector string) (float64, bool) {
	v := strings.TrimSpace(vector)
	if !strings.HasPrefix(v, "CVSS:3.0/") && !strings.HasPrefix(v, "CVSS:3.1/") {
		return 0, false
	}
	parts := strings.Split(v, "/")
	metrics := make(map[string]string, len(parts))
	for _, p := range parts[1:] {
		k, val, ok := strings.Cut(p, ":")
		if ok {
			metrics[k] = val
		}
	}

	var av, ac, pr, ui, c, i, a float64
	var ok bool

	switch metrics["AV"] {
	case "N":
		av = 0.85
	case "A":
		av = 0.62
	case "L":
		av = 0.55
	case "P":
		av = 0.20
	default:
		return 0, false
	}

	switch metrics["AC"] {
	case "L":
		ac = 0.77
	case "H":
		ac = 0.44
	default:
		return 0, false
	}

	scopeChanged := false
	switch metrics["S"] {
	case "U":
		scopeChanged = false
	case "C":
		scopeChanged = true
	default:
		return 0, false
	}

	switch metrics["PR"] {
	case "N":
		pr = 0.85
	case "L":
		if scopeChanged {
			pr = 0.68
		} else {
			pr = 0.62
		}
	case "H":
		if scopeChanged {
			pr = 0.50
		} else {
			pr = 0.27
		}
	default:
		return 0, false
	}

	switch metrics["UI"] {
	case "N":
		ui = 0.85
	case "R":
		ui = 0.62
	default:
		return 0, false
	}

	ciaWeight := func(m string) (float64, bool) {
		switch m {
		case "N":
			return 0.0, true
		case "L":
			return 0.22, true
		case "H":
			return 0.56, true
		default:
			return 0, false
		}
	}
	if c, ok = ciaWeight(metrics["C"]); !ok {
		return 0, false
	}
	if i, ok = ciaWeight(metrics["I"]); !ok {
		return 0, false
	}
	if a, ok = ciaWeight(metrics["A"]); !ok {
		return 0, false
	}

	iss := 1.0 - (1.0-c)*(1.0-i)*(1.0-a)
	var impact float64
	if !scopeChanged {
		impact = 6.42 * iss
	} else {
		impact = 7.52*(iss-0.029) - 3.25*math.Pow(iss-0.02, 15)
	}
	if impact <= 0 {
		return 0.0, true
	}
	exploitability := 8.22 * av * ac * pr * ui
	if !scopeChanged {
		return cvssRoundup(math.Min(impact+exploitability, 10.0)), true
	}
	return cvssRoundup(math.Min(1.08*(impact+exploitability), 10.0)), true
}

func severityFromScore(score float64) string {
	switch {
	case score >= 9.0:
		return "CRITICAL"
	case score >= 7.0:
		return "HIGH"
	case score >= 4.0:
		return "MEDIUM"
	case score > 0:
		return "LOW"
	default:
		return "UNKNOWN"
	}
}

func parseCVSSV4ApproxSeverity(vector string) string {
	v := strings.TrimSpace(vector)
	if !strings.HasPrefix(v, "CVSS:4.0/") {
		return "UNKNOWN"
	}
	metrics := make(map[string]string)
	for _, p := range strings.Split(v, "/")[1:] {
		k, val, ok := strings.Cut(p, ":")
		if ok {
			metrics[k] = val
		}
	}
	highs := 0
	for _, k := range []string{"VC", "VI", "VA"} {
		if metrics[k] == "H" {
			highs++
		}
	}
	switch {
	case metrics["AV"] == "N" && metrics["AC"] == "L" && metrics["PR"] == "N" && highs >= 2:
		return "CRITICAL"
	case highs >= 1:
		return "HIGH"
	case metrics["VC"] == "L" || metrics["VI"] == "L" || metrics["VA"] == "L":
		return "MEDIUM"
	default:
		return "LOW"
	}
}

func isDistroSecurityAdvisory(id string) bool {
	return strings.HasPrefix(id, "DSA-") ||
		strings.HasPrefix(id, "DLA-") ||
		strings.HasPrefix(id, "USN-") ||
		strings.HasPrefix(id, "RHSA-") ||
		strings.HasPrefix(id, "ALSA-") ||
		strings.HasPrefix(id, "RLSA-")
}

func isPriorityAdvisoryID(id string) bool {
	return isDistroSecurityAdvisory(id) ||
		strings.HasPrefix(id, "GO-") ||
		strings.HasPrefix(id, "GHSA-")
}

func resolveOSVSeverity(id, urgency, dbSev string, sevs, cveMapSevs []osvSeverity) string {
	urg := strings.ToLower(strings.TrimSpace(urgency))
	switch urg {
	case "unimportant":
		return "UNIMPORTANT"
	case "high", "end-of-life":
		return "HIGH"
	case "medium":
		return "MEDIUM"
	case "low":
		return "LOW"
	}

	best := "UNKNOWN"
	pickBetter := func(cand string) {
		if cand == "" || cand == "UNKNOWN" {
			return
		}
		if best == "UNKNOWN" || severityRank(cand) < severityRank(best) {
			best = cand
		}
	}

	inspectList := func(list []osvSeverity) {
		for _, sv := range list {
			t := strings.ToUpper(strings.TrimSpace(sv.Type))
			sc := strings.TrimSpace(sv.Score)
			if sc == "" {
				continue
			}
			switch t {
			case "CVSS_V3":
				if score, ok := ParseCVSSV3Score(sc); ok {
					pickBetter(severityFromScore(score))
				}
			case "CVSS_V4":
				if f, err := strconv.ParseFloat(sc, 64); err == nil {
					pickBetter(severityFromScore(f))
				} else {
					pickBetter(parseCVSSV4ApproxSeverity(sc))
				}
			case "UBUNTU":
				switch strings.ToLower(sc) {
				case "critical":
					pickBetter("CRITICAL")
				case "high":
					pickBetter("HIGH")
				case "medium":
					pickBetter("MEDIUM")
				case "low":
					pickBetter("LOW")
				case "negligible":
					if best == "UNKNOWN" {
						best = "UNIMPORTANT"
					}
				}
			}
		}
	}

	inspectList(sevs)
	inspectList(cveMapSevs)
	if best != "UNKNOWN" {
		return best
	}

	if mapped := MapOSVSeverity("", dbSev); mapped != "UNKNOWN" {
		return mapped
	}
	if isDistroSecurityAdvisory(id) {
		return "HIGH"
	}
	return "UNKNOWN"
}

// ParseAptUpgradable extracts *-security updates and total upgradable count from `apt list --upgradable`.
func ParseAptUpgradable(output string) ([]SecurityUpdate, int) {
	updates := make([]SecurityUpdate, 0)
	total := 0
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "Listing") {
			continue
		}
		slash := strings.IndexByte(line, '/')
		if slash <= 0 {
			continue
		}
		pkg := strings.TrimSpace(line[:slash])
		rest := line[slash+1:]
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			continue
		}
		suites := fields[0]
		cand := fields[1]
		cur := ""
		if idx := strings.Index(rest, "[upgradable from:"); idx >= 0 {
			tail := strings.TrimSpace(rest[idx+len("[upgradable from:"):])
			if end := strings.IndexByte(tail, ']'); end >= 0 {
				cur = strings.TrimSpace(tail[:end])
			}
		}
		total++
		isSec := false
		for _, s := range strings.Split(suites, ",") {
			s = strings.TrimSpace(s)
			if s == "security" || strings.HasSuffix(s, "-security") {
				isSec = true
				break
			}
		}
		if isSec {
			updates = append(updates, SecurityUpdate{
				Package:          pkg,
				CurrentVersion:   cur,
				CandidateVersion: cand,
				Suite:            suites,
			})
		}
	}
	sort.Slice(updates, func(i, j int) bool {
		return updates[i].Package < updates[j].Package
	})
	return updates, total
}

func parseDnfSecurityUpdates(output string) ([]SecurityUpdate, int) {
	updates := make([]SecurityUpdate, 0)
	seen := make(map[string]struct{})
	for _, raw := range strings.Split(output, "\n") {
		fields := strings.Fields(strings.TrimSpace(raw))
		if len(fields) < 3 {
			continue
		}
		advisory := fields[0]
		pkgArch := fields[2]
		if !strings.Contains(strings.ToLower(fields[1]), "sec") &&
			!strings.HasPrefix(advisory, "RHSA-") &&
			!strings.HasPrefix(advisory, "ALSA-") &&
			!strings.HasPrefix(advisory, "RLSA-") {
			continue
		}
		pkg := pkgArch
		if idx := strings.LastIndexByte(pkgArch, '.'); idx > 0 {
			pkg = pkgArch[:idx]
		}
		if idx := strings.LastIndexByte(pkg, '-'); idx > 0 {
			// trim release if format is name-ver-rel
			if prev := strings.LastIndexByte(pkg[:idx], '-'); prev > 0 {
				ver := pkg[prev+1:]
				pkg = pkg[:prev]
				if _, ok := seen[pkg]; !ok {
					seen[pkg] = struct{}{}
					updates = append(updates, SecurityUpdate{
						Package:          pkg,
						CandidateVersion: ver,
						Suite:            advisory,
					})
				}
				continue
			}
		}
		if _, ok := seen[pkg]; !ok {
			seen[pkg] = struct{}{}
			updates = append(updates, SecurityUpdate{
				Package: pkg,
				Suite:   advisory,
			})
		}
	}
	sort.Slice(updates, func(i, j int) bool { return updates[i].Package < updates[j].Package })
	return updates, len(updates)
}

func parseApkUpgradable(output string) ([]SecurityUpdate, int) {
	updates := make([]SecurityUpdate, 0)
	total := 0
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		// e.g. openssl-3.3.2-r0 x86_64 {openssl} (MIT) [upgradable from: openssl-3.3.0-r0]
		nameVer := fields[0]
		parts := strings.Split(nameVer, "-")
		if len(parts) < 3 {
			continue
		}
		pkg := strings.Join(parts[:len(parts)-2], "-")
		cand := strings.Join(parts[len(parts)-2:], "-")
		cur := ""
		if idx := strings.Index(line, "[upgradable from:"); idx >= 0 {
			tail := strings.TrimSpace(line[idx+len("[upgradable from:"):])
			if end := strings.IndexByte(tail, ']'); end >= 0 {
				curToken := strings.TrimSpace(tail[:end])
				cur = strings.TrimPrefix(curToken, pkg+"-")
			}
		}
		total++
		updates = append(updates, SecurityUpdate{
			Package:          pkg,
			CurrentVersion:   cur,
			CandidateVersion: cand,
			Suite:            "apk-upgradable",
		})
	}
	sort.Slice(updates, func(i, j int) bool { return updates[i].Package < updates[j].Package })
	return updates, total
}

// ParseAptPolicy parses `apt-cache policy` output into pkg -> [installed, candidate].
func ParseAptPolicy(output string) map[string][2]string {
	res := make(map[string][2]string)
	curPkg := ""
	for _, raw := range strings.Split(output, "\n") {
		if raw == "" {
			continue
		}
		if raw[0] != ' ' && raw[0] != '\t' {
			trimmed := strings.TrimSpace(raw)
			if strings.HasSuffix(trimmed, ":") {
				curPkg = strings.TrimSuffix(trimmed, ":")
				if _, ok := res[curPkg]; !ok {
					res[curPkg] = [2]string{}
				}
			}
			continue
		}
		if curPkg == "" {
			continue
		}
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "Installed:") {
			v := res[curPkg]
			v[0] = strings.TrimSpace(strings.TrimPrefix(trimmed, "Installed:"))
			res[curPkg] = v
		} else if strings.HasPrefix(trimmed, "Candidate:") {
			v := res[curPkg]
			v[1] = strings.TrimSpace(strings.TrimPrefix(trimmed, "Candidate:"))
			res[curPkg] = v
		}
	}
	return res
}

func majorVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	maj, _, _ := strings.Cut(v, ".")
	return strings.TrimSpace(maj)
}

func parseOSEcosystem(osRelease string) string {
	var id, ver, codename string
	for _, line := range strings.Split(osRelease, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"'`)
		switch k {
		case "ID":
			id = strings.ToLower(strings.TrimSpace(v))
		case "VERSION_ID":
			ver = strings.TrimSpace(v)
		case "VERSION_CODENAME":
			codename = strings.ToLower(strings.TrimSpace(v))
		}
	}
	switch id {
	case "debian":
		if maj := majorVersion(ver); maj != "" {
			return "Debian:" + maj
		}
		switch codename {
		case "bullseye":
			return "Debian:11"
		case "bookworm":
			return "Debian:12"
		case "trixie":
			return "Debian:13"
		case "forky":
			return "Debian:14"
		}
		return "Debian:13"
	case "ubuntu":
		if ver != "" {
			return "Ubuntu:" + ver
		}
		return "Ubuntu:24.04"
	case "alpine":
		if ver != "" {
			parts := strings.Split(ver, ".")
			if len(parts) >= 2 {
				return "Alpine:v" + parts[0] + "." + parts[1]
			}
		}
		return "Alpine:v3.20"
	case "almalinux":
		if maj := majorVersion(ver); maj != "" {
			return "AlmaLinux:" + maj
		}
		return "AlmaLinux"
	case "rocky":
		if maj := majorVersion(ver); maj != "" {
			return "Rocky Linux:" + maj
		}
		return "Rocky Linux"
	case "centos", "rhel":
		if maj := majorVersion(ver); maj != "" {
			return "Red Hat:enterprise_linux:" + maj + "::baseos"
		}
		return "Red Hat"
	}
	return "Debian:13"
}

func detectOSEcosystem() string {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "Debian:13"
	}
	return parseOSEcosystem(string(b))
}

func refreshPkgIndex() {
	if runtime.GOOS != "linux" {
		return
	}
	if _, err := exec.LookPath("dpkg-query"); err == nil {
		if fi, serr := os.Stat("/var/cache/apt/pkgcache.bin"); serr == nil && time.Since(fi.ModTime()) < 60*time.Second {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "-o", "DPkg::Lock::Timeout=10", "-qq", "update").Run()
		return
	}
	if _, err := exec.LookPath("apk"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "apk", "update", "-q").Run()
		return
	}
	if _, err := exec.LookPath("dnf"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "dnf", "-q", "makecache", "--timer").Run()
	}
}

func (s *Service) ListSecurityUpdates() ([]SecurityUpdate, int) {
	if runtime.GOOS != "linux" {
		return []SecurityUpdate{}, 0
	}
	if _, err := exec.LookPath("apt"); err == nil {
		out, err := exec.Command("env", "LC_ALL=C", "apt", "list", "--upgradable").Output()
		if err == nil {
			return ParseAptUpgradable(string(out))
		}
	}
	if _, err := exec.LookPath("dnf"); err == nil {
		out, err := exec.Command("dnf", "-q", "updateinfo", "list", "--updates", "security").Output()
		if err == nil {
			return parseDnfSecurityUpdates(string(out))
		}
	}
	if _, err := exec.LookPath("apk"); err == nil {
		out, err := exec.Command("apk", "list", "-u").Output()
		if err == nil {
			return parseApkUpgradable(string(out))
		}
	}
	return []SecurityUpdate{}, 0
}

// ParseDpkgInstalled parses `dpkg-query -W -f=${Status}\t${Package}\t${source:Package}\t${source:Version}\t${Version}\n`.
func ParseDpkgInstalled(output, osEco string) ([]osPkgGroup, int) {
	groupMap := make(map[string]*osPkgGroup)
	var order []string
	total := 0
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		p := strings.SplitN(line, "\t", 5)
		if len(p) < 5 {
			continue
		}
		status := strings.TrimSpace(p[0])
		if !strings.Contains(status, "install ok installed") {
			continue
		}
		binPkg := strings.TrimSpace(p[1])
		if binPkg == "" {
			continue
		}
		total++
		srcPkg := binPkg
		if fields := strings.Fields(p[2]); len(fields) > 0 && fields[0] != "" {
			srcPkg = fields[0]
		}
		srcVer := strings.TrimSpace(p[3])
		binVer := strings.TrimSpace(p[4])
		osvName := srcPkg
		osvVer := srcVer
		if osvVer == "" {
			osvVer = binVer
		}
		// Debian/Ubuntu signed kernel images report linux-signed-* which has no direct OSV entries.
		if srcPkg == "linux-signed" || strings.HasPrefix(srcPkg, "linux-signed-") {
			osvName = "linux"
			if binVer != "" {
				osvVer = binVer
			}
		}
		if osvVer == "" {
			continue
		}
		key := osvName + "\x00" + osvVer
		g, ok := groupMap[key]
		if !ok {
			g = &osPkgGroup{
				OSVName:   osvName,
				OSVVer:    osvVer,
				Ecosystem: osEco,
				BinVers:   make(map[string]string),
			}
			groupMap[key] = g
			order = append(order, key)
		}
		if _, exists := g.BinVers[binPkg]; !exists {
			g.BinPkgs = append(g.BinPkgs, binPkg)
		}
		g.BinVers[binPkg] = binVer
	}
	groups := make([]osPkgGroup, 0, len(order))
	for _, k := range order {
		g := groupMap[k]
		sort.Strings(g.BinPkgs)
		groups = append(groups, *g)
	}
	return groups, total
}

// ParseRpmInstalled parses `rpm -qa --qf %{NAME}\t%{EPOCHNUM}\t%{VERSION}-%{RELEASE}\n`.
func ParseRpmInstalled(output, osEco string) ([]osPkgGroup, int) {
	groupMap := make(map[string]*osPkgGroup)
	var order []string
	total := 0
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		p := strings.SplitN(line, "\t", 3)
		if len(p) < 3 {
			continue
		}
		name := strings.TrimSpace(p[0])
		epoch := strings.TrimSpace(p[1])
		ver := strings.TrimSpace(p[2])
		if name == "" || ver == "" {
			continue
		}
		total++
		if epoch != "" && epoch != "0" && epoch != "(none)" {
			ver = epoch + ":" + ver
		}
		key := name + "\x00" + ver
		if _, ok := groupMap[key]; !ok {
			groupMap[key] = &osPkgGroup{
				OSVName:   name,
				OSVVer:    ver,
				Ecosystem: osEco,
				BinPkgs:   []string{name},
				BinVers:   map[string]string{name: ver},
			}
			order = append(order, key)
		}
	}
	groups := make([]osPkgGroup, 0, len(order))
	for _, k := range order {
		groups = append(groups, *groupMap[k])
	}
	return groups, total
}

// ParseApkInstalled parses /lib/apk/db/installed (preferred) or falls back to `apk info -v`.
func ParseApkInstalled(dbContent, fallbackList, osEco string) ([]osPkgGroup, int) {
	groupMap := make(map[string]*osPkgGroup)
	var order []string
	total := 0
	add := func(osvName, binPkg, ver string) {
		if osvName == "" {
			osvName = binPkg
		}
		if binPkg == "" || ver == "" {
			return
		}
		total++
		key := osvName + "\x00" + ver
		g, ok := groupMap[key]
		if !ok {
			g = &osPkgGroup{
				OSVName:   osvName,
				OSVVer:    ver,
				Ecosystem: osEco,
				BinVers:   make(map[string]string),
			}
			groupMap[key] = g
			order = append(order, key)
		}
		if _, exists := g.BinVers[binPkg]; !exists {
			g.BinPkgs = append(g.BinPkgs, binPkg)
		}
		g.BinVers[binPkg] = ver
	}

	if strings.TrimSpace(dbContent) != "" {
		var pkg, ver, origin string
		flush := func() {
			if pkg != "" && ver != "" {
				add(origin, pkg, ver)
			}
			pkg, ver, origin = "", "", ""
		}
		for _, raw := range strings.Split(dbContent, "\n") {
			line := strings.TrimRight(raw, "\r")
			if line == "" {
				flush()
				continue
			}
			switch {
			case strings.HasPrefix(line, "P:"):
				pkg = strings.TrimSpace(line[2:])
			case strings.HasPrefix(line, "V:"):
				ver = strings.TrimSpace(line[2:])
			case strings.HasPrefix(line, "o:"):
				origin = strings.TrimSpace(line[2:])
			}
		}
		flush()
	} else {
		for _, raw := range strings.Split(fallbackList, "\n") {
			ln := strings.TrimSpace(raw)
			if ln == "" {
				continue
			}
			parts := strings.Split(ln, "-")
			if len(parts) >= 3 {
				binPkg := strings.Join(parts[:len(parts)-2], "-")
				ver := strings.Join(parts[len(parts)-2:], "-")
				add(binPkg, binPkg, ver)
			}
		}
	}

	groups := make([]osPkgGroup, 0, len(order))
	for _, k := range order {
		g := groupMap[k]
		sort.Strings(g.BinPkgs)
		groups = append(groups, *g)
	}
	return groups, total
}

func isAuxBinPkg(name string) bool {
	return strings.HasSuffix(name, "-dev") ||
		strings.HasSuffix(name, "-doc") ||
		strings.HasSuffix(name, "-dbg") ||
		strings.HasSuffix(name, "-dbgsym") ||
		strings.HasSuffix(name, "-man") ||
		strings.HasSuffix(name, "-common")
}

func isPolUpgradable(pair [2]string) bool {
	inst, cand := pair[0], pair[1]
	return inst != "" && inst != "(none)" && cand != "" && cand != "(none)" && cand != inst
}

func pickRepresentativeBinPkg(g osPkgGroup, pol map[string][2]string) string {
	if len(g.BinPkgs) == 0 {
		return g.OSVName
	}
	// 1. Upgradable binary matching source name
	if p, ok := pol[g.OSVName]; ok && isPolUpgradable(p) {
		return g.OSVName
	}
	// 2. Any upgradable non-aux binary
	for _, b := range g.BinPkgs {
		if !isAuxBinPkg(b) {
			if p, ok := pol[b]; ok && isPolUpgradable(p) {
				return b
			}
		}
	}
	// 3. Any upgradable binary
	for _, b := range g.BinPkgs {
		if p, ok := pol[b]; ok && isPolUpgradable(p) {
			return b
		}
	}
	// 4. Installed binary matching source name
	if _, ok := g.BinVers[g.OSVName]; ok {
		return g.OSVName
	}
	// 5. First non-aux binary
	for _, b := range g.BinPkgs {
		if !isAuxBinPkg(b) {
			return b
		}
	}
	// 6. First binary
	return g.BinPkgs[0]
}

func fetchAptPolicyMap(rawPkgs []string) map[string][2]string {
	res := make(map[string][2]string)
	if runtime.GOOS != "linux" || len(rawPkgs) == 0 {
		return res
	}
	if _, err := exec.LookPath("apt-cache"); err != nil {
		return res
	}
	pkgs, err := SanitizePackages(rawPkgs)
	if err != nil || len(pkgs) == 0 {
		return res
	}
	const chunkSize = 150
	for i := 0; i < len(pkgs); i += chunkSize {
		end := i + chunkSize
		if end > len(pkgs) {
			end = len(pkgs)
		}
		args := make([]string, 0, 4+end-i)
		args = append(args, "LC_ALL=C", "apt-cache", "policy", "--")
		args = append(args, pkgs[i:end]...)
		out, oerr := exec.Command("env", args...).Output()
		if oerr != nil {
			continue
		}
		for k, v := range ParseAptPolicy(string(out)) {
			res[k] = v
		}
	}
	return res
}

func (s *Service) enrichAptCandidates(findings []Finding) {
	if runtime.GOOS != "linux" || len(findings) == 0 {
		return
	}
	var rawPkgs []string
	for _, f := range findings {
		if f.Scope == "os" && f.Package != "" {
			rawPkgs = append(rawPkgs, f.Package)
		}
	}
	pol := fetchAptPolicyMap(rawPkgs)
	applyAptPolicy(findings, pol)
}

func applyAptPolicy(findings []Finding, pol map[string][2]string) {
	for i := range findings {
		if findings[i].Scope != "os" {
			continue
		}
		pair, ok := pol[findings[i].Package]
		if !ok {
			continue
		}
		findings[i].CandidateVersion = pair[1]
		findings[i].Upgradable = isPolUpgradable(pair)
	}
}

func matchEcosystem(affectedEco, targetEco string) int {
	aLow := strings.ToLower(strings.TrimSpace(affectedEco))
	tLow := strings.ToLower(strings.TrimSpace(targetEco))
	if aLow == "" || tLow == "" {
		return 0
	}
	if aLow == tLow {
		return 3
	}
	if strings.HasPrefix(aLow, tLow+":") {
		if strings.Contains(tLow, ":") {
			return 2
		}
		return 1
	}
	return 0
}

func majorMinorPrefix(ver string) string {
	v := strings.TrimPrefix(strings.TrimSpace(ver), "v")
	v = strings.TrimPrefix(v, "go")
	parts := strings.Split(v, ".")
	if len(parts) >= 2 {
		return parts[0] + "." + parts[1]
	}
	return ""
}

func selectFixedVersion(ranges []osvRange, installedVer string) string {
	wantMM := majorMinorPrefix(installedVer)
	preferred := func(rs []osvRange, filterType func(string) bool) string {
		var allFixed []string
		var branchFixed []string
		for _, r := range rs {
			if !filterType(strings.ToUpper(strings.TrimSpace(r.Type))) {
				continue
			}
			for _, ev := range r.Events {
				fx := strings.TrimSpace(ev.Fixed)
				if fx == "" {
					continue
				}
				allFixed = append(allFixed, fx)
				if wantMM != "" && majorMinorPrefix(fx) == wantMM {
					branchFixed = append(branchFixed, fx)
				}
			}
		}
		if len(branchFixed) > 0 {
			return branchFixed[len(branchFixed)-1]
		}
		if len(allFixed) > 0 {
			return allFixed[len(allFixed)-1]
		}
		return ""
	}
	if fx := preferred(ranges, func(t string) bool { return t == "ECOSYSTEM" || t == "SEMVER" }); fx != "" {
		return fx
	}
	return preferred(ranges, func(string) bool { return true })
}

func extractPublishedDate(v osvVuln) string {
	ts := strings.TrimSpace(v.Published)
	if ts == "" {
		ts = strings.TrimSpace(v.Modified)
	}
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

func extractCVEAliases(v osvVuln, matched *osvAffected) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || id == v.ID {
			return
		}
		if !strings.HasPrefix(id, "CVE-") {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, a := range v.Aliases {
		add(a)
	}
	for _, r := range v.Related {
		add(r)
	}
	if matched != nil {
		for _, c := range matched.DatabaseSpecific.CVEsMap.CVEs {
			add(c.ID)
		}
	}
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

func buildFindingFromOSV(scope, queryPkg, displayPkg, installedVer, targetEco string, v osvVuln) Finding {
	var bestAff *osvAffected
	bestScore := 0
	bestFixed := ""
	for i := range v.Affected {
		a := &v.Affected[i]
		if !strings.EqualFold(strings.TrimSpace(a.Package.Name), strings.TrimSpace(queryPkg)) {
			continue
		}
		sc := matchEcosystem(a.Package.Ecosystem, targetEco)
		if sc == 0 {
			continue
		}
		fx := selectFixedVersion(a.Ranges, installedVer)
		if sc > bestScore || (sc == bestScore && bestFixed == "" && fx != "") {
			bestScore = sc
			bestAff = a
			bestFixed = fx
		}
	}

	urgency := ""
	var cveMapSevs []osvSeverity
	if bestAff != nil {
		urgency = strings.TrimSpace(bestAff.EcosystemSpecific.Urgency)
		for _, c := range bestAff.DatabaseSpecific.CVEsMap.CVEs {
			cveMapSevs = append(cveMapSevs, c.Severity...)
		}
	}

	sum := strings.TrimSpace(v.Summary)
	if sum == "" && strings.TrimSpace(v.Details) != "" {
		oneLine := strings.Join(strings.Fields(v.Details), " ")
		if len(oneLine) > 180 {
			oneLine = oneLine[:177] + "..."
		}
		sum = oneLine
	}
	if sum == "" {
		sum = "Known advisory detected in OSV.dev"
	}

	return Finding{
		ID:           v.ID,
		Scope:        scope,
		Package:      displayPkg,
		Version:      installedVer,
		FixedVersion: bestFixed,
		Urgency:      urgency,
		Summary:      sum,
		Severity:     resolveOSVSeverity(v.ID, urgency, v.DatabaseSpecific.Severity, v.Severity, cveMapSevs),
		Published:    extractPublishedDate(v),
		Aliases:      extractCVEAliases(v, bestAff),
	}
}

func severityRank(sev string) int {
	switch sev {
	case "CRITICAL":
		return 0
	case "HIGH":
		return 1
	case "MEDIUM":
		return 2
	case "LOW":
		return 3
	case "UNKNOWN":
		return 4
	case "UNIMPORTANT":
		return 5
	default:
		return 4
	}
}

// FilterPatchableFindings drops CVE advisories that have neither an available upgrade nor a known fixed version.
func FilterPatchableFindings(list []Finding) []Finding {
	out := make([]Finding, 0, len(list))
	for _, f := range list {
		if f.Upgradable || strings.TrimSpace(f.FixedVersion) != "" {
			out = append(out, f)
		}
	}
	return out
}

// FilterHighUnpatchedFindings extracts brand-new CRITICAL/HIGH CVEs that do not yet have a patch.
func FilterHighUnpatchedFindings(list []Finding) []Finding {
	out := make([]Finding, 0)
	for _, f := range list {
		if f.Upgradable || strings.TrimSpace(f.FixedVersion) != "" {
			continue
		}
		if f.Severity == "CRITICAL" || f.Severity == "HIGH" {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Published != out[j].Published {
			return out[i].Published > out[j].Published
		}
		ri, rj := severityRank(out[i].Severity), severityRank(out[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if out[i].Package != out[j].Package {
			return out[i].Package < out[j].Package
		}
		return out[i].ID > out[j].ID
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

// MergeSecurityUpdateFindings surfaces host *-security repository updates that lack an upgradable OSV finding yet.
func MergeSecurityUpdateFindings(findings []Finding, updates []SecurityUpdate) []Finding {
	hasUpgradable := make(map[string]bool)
	for _, f := range findings {
		if f.Scope == "os" && f.Upgradable && f.Package != "" {
			hasUpgradable[f.Package] = true
		}
	}
	out := make([]Finding, len(findings), len(findings)+len(updates))
	copy(out, findings)
	today := time.Now().Format("2006-01-02")
	for _, u := range updates {
		if u.Package == "" || hasUpgradable[u.Package] {
			continue
		}
		sum := fmt.Sprintf("Security repository update available (%s)", u.Suite)
		if u.Suite == "" {
			sum = "Security repository update available"
		}
		out = append(out, Finding{
			ID:               "SEC-UPDATE-" + u.Package,
			Scope:            "os",
			Package:          u.Package,
			Version:          u.CurrentVersion,
			FixedVersion:     u.CandidateVersion,
			CandidateVersion: u.CandidateVersion,
			Upgradable:       true,
			Summary:          sum,
			Severity:         "HIGH",
			Published:        today,
		})
	}
	return out
}

func sortFindings(list []Finding) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Upgradable != list[j].Upgradable {
			return list[i].Upgradable
		}
		ri, rj := severityRank(list[i].Severity), severityRank(list[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if list[i].Published != list[j].Published {
			return list[i].Published > list[j].Published
		}
		if list[i].Package != list[j].Package {
			return list[i].Package < list[j].Package
		}
		return list[i].ID > list[j].ID
	})
}

func parseCVEOrderKey(id string) (year int, num int) {
	m := reCVENum.FindStringSubmatch(id)
	if len(m) != 3 {
		return 0, 0
	}
	y, _ := strconv.Atoi(m[1])
	n, _ := strconv.Atoi(m[2])
	return y, n
}

func selectMegaPackageVulns(vulns []osvBatchVuln) []osvBatchVuln {
	var priority []osvBatchVuln
	var rest []osvBatchVuln
	for _, v := range vulns {
		if isPriorityAdvisoryID(v.ID) {
			priority = append(priority, v)
		} else {
			rest = append(rest, v)
		}
	}
	sort.SliceStable(rest, func(i, j int) bool {
		if rest[i].Modified != rest[j].Modified {
			return rest[i].Modified > rest[j].Modified
		}
		yi, ni := parseCVEOrderKey(rest[i].ID)
		yj, nj := parseCVEOrderKey(rest[j].ID)
		if yi != yj {
			return yi > yj
		}
		if ni != nj {
			return ni > nj
		}
		return rest[i].ID > rest[j].ID
	})
	const maxRemaining = 120
	if len(rest) > maxRemaining {
		rest = rest[:maxRemaining]
	}
	return append(priority, rest...)
}

func (s *Service) queryOSVBatchPaginated(client *http.Client, queries []osvQuery) ([][]osvBatchVuln, error) {
	results := make([][]osvBatchVuln, len(queries))
	seenPerIdx := make([]map[string]string, len(queries))
	for i := range seenPerIdx {
		seenPerIdx[i] = make(map[string]string)
	}

	type pendingItem struct {
		idx int
		q   osvQuery
	}
	pending := make([]pendingItem, len(queries))
	for i, q := range queries {
		pending[i] = pendingItem{idx: i, q: q}
	}

	const chunkSize = 500
	const maxPages = 10
	var firstErr error
	anyOK := false

	for page := 0; page < maxPages && len(pending) > 0; page++ {
		var nextPending []pendingItem
		for start := 0; start < len(pending); start += chunkSize {
			end := start + chunkSize
			if end > len(pending) {
				end = len(pending)
			}
			chunk := pending[start:end]
			qSlice := make([]osvQuery, len(chunk))
			for i, item := range chunk {
				qSlice[i] = item.q
			}
			payload, _ := json.Marshal(map[string]any{"queries": qSlice})
			resp, err := client.Post(s.osvBase()+"/v1/querybatch", "application/json", bytes.NewReader(payload))
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if resp.StatusCode >= 400 {
				if firstErr == nil {
					firstErr = fmt.Errorf("osv querybatch status %d", resp.StatusCode)
				}
				resp.Body.Close()
				continue
			}
			var batchResp struct {
				Results []struct {
					Vulns         []osvBatchVuln `json:"vulns"`
					NextPageToken string         `json:"next_page_token"`
				} `json:"results"`
			}
			derr := json.NewDecoder(resp.Body).Decode(&batchResp)
			resp.Body.Close()
			if derr != nil {
				if firstErr == nil {
					firstErr = derr
				}
				continue
			}
			anyOK = true
			for i, res := range batchResp.Results {
				if i >= len(chunk) {
					break
				}
				origIdx := chunk[i].idx
				for _, v := range res.Vulns {
					if v.ID == "" {
						continue
					}
					if prevMod, exists := seenPerIdx[origIdx][v.ID]; !exists || v.Modified > prevMod {
						seenPerIdx[origIdx][v.ID] = v.Modified
					}
				}
				if tok := strings.TrimSpace(res.NextPageToken); tok != "" {
					nq := chunk[i].q
					nq.PageToken = tok
					nextPending = append(nextPending, pendingItem{idx: origIdx, q: nq})
				}
			}
		}
		pending = nextPending
	}

	for i, m := range seenPerIdx {
		if len(m) == 0 {
			continue
		}
		list := make([]osvBatchVuln, 0, len(m))
		for id, mod := range m {
			list = append(list, osvBatchVuln{ID: id, Modified: mod})
		}
		sort.Slice(list, func(a, b int) bool { return list[a].ID < list[b].ID })
		results[i] = list
	}
	if !anyOK && firstErr != nil {
		return results, firstErr
	}
	return results, nil
}

func (s *Service) cacheVulnLocked(id, modified string, v osvVuln) {
	if len(s.vulnCache) >= 2500 {
		var oldestKey string
		var oldestTS time.Time
		for k, item := range s.vulnCache {
			if time.Since(item.FetchedAt) >= 6*time.Hour {
				delete(s.vulnCache, k)
			} else if oldestKey == "" || item.FetchedAt.Before(oldestTS) {
				oldestKey = k
				oldestTS = item.FetchedAt
			}
		}
		if len(s.vulnCache) >= 2500 && oldestKey != "" {
			delete(s.vulnCache, oldestKey)
		}
	}
	if modified == "" {
		modified = v.Modified
	}
	s.vulnCache[id] = cachedVuln{
		Modified:  modified,
		Vuln:      v,
		FetchedAt: time.Now(),
	}
}

func (s *Service) fetchVulnsByID(client *http.Client, want map[string]string) {
	var toFetch []string
	s.cacheMu.RLock()
	for id, mod := range want {
		cv, ok := s.vulnCache[id]
		if ok && time.Since(cv.FetchedAt) < 6*time.Hour && (mod == "" || cv.Modified == mod) {
			continue
		}
		toFetch = append(toFetch, id)
	}
	s.cacheMu.RUnlock()
	if len(toFetch) == 0 {
		return
	}

	jobs := make(chan string, len(toFetch))
	for _, id := range toFetch {
		jobs <- id
	}
	close(jobs)

	workers := 16
	if len(toFetch) < workers {
		workers = len(toFetch)
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				resp, err := client.Get(s.osvBase() + "/v1/vulns/" + url.PathEscape(id))
				if err != nil {
					continue
				}
				if resp.StatusCode == http.StatusOK {
					var v osvVuln
					if json.NewDecoder(resp.Body).Decode(&v) == nil && v.ID != "" {
						s.cacheMu.Lock()
						s.cacheVulnLocked(v.ID, want[id], v)
						s.cacheMu.Unlock()
					}
				}
				resp.Body.Close()
			}
		}()
	}
	wg.Wait()
}

func (s *Service) fetchQueryFullVulns(client *http.Client, q osvQuery) ([]osvVuln, error) {
	var out []osvVuln
	cur := q
	cur.PageToken = ""
	for page := 0; page < 3; page++ {
		payload, _ := json.Marshal(cur)
		resp, err := client.Post(s.osvBase()+"/v1/query", "application/json", bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 400 {
			resp.Body.Close()
			return nil, fmt.Errorf("osv query status %d", resp.StatusCode)
		}
		var qr struct {
			Vulns         []osvVuln `json:"vulns"`
			NextPageToken string    `json:"next_page_token"`
		}
		derr := json.NewDecoder(resp.Body).Decode(&qr)
		resp.Body.Close()
		if derr != nil {
			return nil, derr
		}
		out = append(out, qr.Vulns...)
		if tok := strings.TrimSpace(qr.NextPageToken); tok != "" {
			cur.PageToken = tok
		} else {
			break
		}
	}
	return out, nil
}

func (s *Service) queryOSVHybrid(scope string, queries []osvQuery, displayNames []string) ([]Finding, error) {
	if len(queries) == 0 {
		return []Finding{}, nil
	}
	batchClient := proxyhttp.Client(s.st, 15*time.Second)
	batchRes, batchErr := s.queryOSVBatchPaginated(batchClient, queries)
	if batchErr != nil && len(batchRes) == 0 {
		return []Finding{}, batchErr
	}

	var normalIdx []int
	var fallbackNeedIDs = make(map[string]string)
	megaSelected := make(map[int][]osvBatchVuln)

	for i, vulns := range batchRes {
		if len(vulns) == 0 {
			continue
		}
		if len(vulns) <= 250 {
			normalIdx = append(normalIdx, i)
		} else {
			sel := selectMegaPackageVulns(vulns)
			megaSelected[i] = sel
			for _, v := range sel {
				if prev, ok := fallbackNeedIDs[v.ID]; !ok || v.Modified > prev {
					fallbackNeedIDs[v.ID] = v.Modified
				}
			}
		}
	}

	// Fetch normal matched packages in parallel via POST /v1/query (1 request per package).
	queryClient := proxyhttp.Client(s.st, 20*time.Second)
	normalVulns := make(map[int][]osvVuln, len(normalIdx))
	var nvMu sync.Mutex
	if len(normalIdx) > 0 {
		jobs := make(chan int, len(normalIdx))
		for _, idx := range normalIdx {
			jobs <- idx
		}
		close(jobs)
		workers := 12
		if len(normalIdx) < workers {
			workers = len(normalIdx)
		}
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					vulns, err := s.fetchQueryFullVulns(queryClient, queries[idx])
					nvMu.Lock()
					if err != nil || len(vulns) == 0 {
						for _, bv := range batchRes[idx] {
							if prev, ok := fallbackNeedIDs[bv.ID]; !ok || bv.Modified > prev {
								fallbackNeedIDs[bv.ID] = bv.Modified
							}
						}
					} else {
						normalVulns[idx] = vulns
						for _, v := range vulns {
							if v.ID != "" {
								s.cacheMu.Lock()
								s.cacheVulnLocked(v.ID, v.Modified, v)
								s.cacheMu.Unlock()
							}
						}
					}
					nvMu.Unlock()
				}
			}()
		}
		wg.Wait()
	}

	// Fetch mega-package prioritized vulns and any normal query fallbacks via GET /v1/vulns/{id}.
	if len(fallbackNeedIDs) > 0 {
		idClient := proxyhttp.Client(s.st, 10*time.Second)
		s.fetchVulnsByID(idClient, fallbackNeedIDs)
	}

	findings := make([]Finding, 0)
	s.cacheMu.RLock()
	defer s.cacheMu.RUnlock()

	for i, vulns := range batchRes {
		if len(vulns) == 0 {
			continue
		}
		q := queries[i]
		displayPkg := q.Package.Name
		if i < len(displayNames) && displayNames[i] != "" {
			displayPkg = displayNames[i]
		}
		if full, ok := normalVulns[i]; ok {
			for _, v := range full {
				findings = append(findings, buildFindingFromOSV(scope, q.Package.Name, displayPkg, q.Version, q.Package.Ecosystem, v))
			}
			continue
		}
		targetList := vulns
		if sel, ok := megaSelected[i]; ok {
			targetList = sel
		}
		for _, bv := range targetList {
			if cv, ok := s.vulnCache[bv.ID]; ok {
				findings = append(findings, buildFindingFromOSV(scope, q.Package.Name, displayPkg, q.Version, q.Package.Ecosystem, cv.Vuln))
			}
		}
	}

	return dedupeFindings(findings), batchErr
}

func dedupeFindings(list []Finding) []Finding {
	seen := make(map[string]struct{}, len(list))
	out := make([]Finding, 0, len(list))
	for _, f := range list {
		k := f.Scope + "\x00" + f.ID + "\x00" + f.Package
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, f)
	}
	return out
}

func (s *Service) collectOSGroups(osEco string) ([]osPkgGroup, int, error) {
	if _, err := exec.LookPath("dpkg-query"); err == nil {
		out, err := exec.Command("dpkg-query", "-W", "-f=${Status}\t${Package}\t${source:Package}\t${source:Version}\t${Version}\n").Output()
		if err != nil {
			return nil, 0, fmt.Errorf("dpkg-query failed: %w", err)
		}
		groups, total := ParseDpkgInstalled(string(out), osEco)
		return groups, total, nil
	}
	if _, err := exec.LookPath("rpm"); err == nil {
		out, err := exec.Command("rpm", "-qa", "--qf", "%{NAME}\t%{EPOCHNUM}\t%{VERSION}-%{RELEASE}\n").Output()
		if err != nil {
			return nil, 0, fmt.Errorf("rpm failed: %w", err)
		}
		groups, total := ParseRpmInstalled(string(out), osEco)
		return groups, total, nil
	}
	if _, err := exec.LookPath("apk"); err == nil {
		dbBytes, dbErr := os.ReadFile("/lib/apk/db/installed")
		if dbErr == nil && len(dbBytes) > 0 {
			groups, total := ParseApkInstalled(string(dbBytes), "", osEco)
			return groups, total, nil
		}
		out, err := exec.Command("apk", "info", "-v").Output()
		if err != nil {
			return nil, 0, fmt.Errorf("apk info failed: %w", err)
		}
		groups, total := ParseApkInstalled("", string(out), osEco)
		return groups, total, nil
	}
	return nil, 0, nil
}

func buildGoQueries() ([]osvQuery, int) {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return nil, 0
	}
	seen := make(map[string]struct{}, len(bi.Deps)+1)
	queries := make([]osvQuery, 0, len(bi.Deps)+1)

	add := func(name, ver string) {
		name = strings.TrimSpace(name)
		ver = strings.TrimSpace(ver)
		if name == "" || ver == "" || ver == "(devel)" {
			return
		}
		key := name + "\x00" + ver
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		var q osvQuery
		q.Package.Name = name
		q.Package.Ecosystem = "Go"
		q.Version = ver
		queries = append(queries, q)
	}

	add("stdlib", strings.TrimPrefix(runtime.Version(), "go"))
	for _, d := range bi.Deps {
		if d.Replace != nil {
			add(d.Replace.Path, d.Replace.Version)
		} else {
			add(d.Path, d.Version)
		}
	}
	return queries, len(bi.Deps)
}

func (s *Service) scanOSGroups(groups []osPkgGroup) ([]Finding, error) {
	if len(groups) == 0 {
		return []Finding{}, nil
	}
	queries := make([]osvQuery, len(groups))
	idxKeys := make([]string, len(groups))
	groupByKey := make(map[string]osPkgGroup, len(groups))
	for i, g := range groups {
		var q osvQuery
		q.Package.Name = g.OSVName
		q.Package.Ecosystem = g.Ecosystem
		q.Version = g.OSVVer
		queries[i] = q
		k := g.OSVName + "\x00" + g.OSVVer
		idxKeys[i] = k
		groupByKey[k] = g
	}
	raw, qerr := s.queryOSVHybrid("os", queries, idxKeys)
	if len(raw) == 0 {
		return raw, qerr
	}

	// Collect all binary packages from affected groups for a single chunked apt-cache policy lookup.
	var affectedBins []string
	seenGroup := make(map[string]bool)
	for _, f := range raw {
		if seenGroup[f.Package] {
			continue
		}
		seenGroup[f.Package] = true
		if g, ok := groupByKey[f.Package]; ok {
			affectedBins = append(affectedBins, g.BinPkgs...)
		}
	}
	pol := fetchAptPolicyMap(affectedBins)
	repByKey := make(map[string]string, len(seenGroup))
	for k := range seenGroup {
		if g, ok := groupByKey[k]; ok {
			repByKey[k] = pickRepresentativeBinPkg(g, pol)
		}
	}
	for i := range raw {
		k := raw[i].Package
		if g, ok := groupByKey[k]; ok {
			repPkg := repByKey[k]
			raw[i].Package = repPkg
			if bv := g.BinVers[repPkg]; bv != "" {
				raw[i].Version = bv
			}
		}
	}
	applyAptPolicy(raw, pol)
	return dedupeFindings(raw), qerr
}

func (s *Service) ScanNow() (ScanReport, error) {
	now := time.Now().Unix()
	osEco := detectOSEcosystem()
	rep := ScanReport{
		PanelGoVersion:    runtime.Version(),
		ScannedAt:         now,
		PanelFindings:     []Finding{},
		OSFindings:        []Finding{},
		UnpatchedFindings: []Finding{},
		SecurityUpdates:   []SecurityUpdate{},
	}

	if runtime.GOOS == "linux" {
		refreshPkgIndex()
	}

	// 1. Panel Go SBOM query via OSV.dev (all modules, no cap)
	var scanErr error
	var rawPanel []Finding
	goQueries, modCount := buildGoQueries()
	rep.PanelModules = modCount
	if len(goQueries) > 0 {
		names := make([]string, len(goQueries))
		for i, q := range goQueries {
			names[i] = q.Package.Name
		}
		findings, qerr := s.queryOSVHybrid("panel", goQueries, names)
		rawPanel = findings
		if qerr != nil {
			scanErr = qerr
		}
	}

	// 2. Host OS packages (all installed packages, deduplicated by source package + version)
	var rawOS []Finding
	if runtime.GOOS == "linux" {
		groups, pkgCount, cerr := s.collectOSGroups(osEco)
		rep.OSPackageCount = pkgCount
		if cerr != nil && scanErr == nil {
			scanErr = cerr
		}
		if len(groups) > 0 {
			findings, qerr := s.scanOSGroups(groups)
			rawOS = findings
			if qerr != nil && scanErr == nil {
				scanErr = qerr
			}
		}
	}

	// Always list host security updates even if OSV had an error.
	rep.SecurityUpdates, rep.UpgradableTotal = s.ListSecurityUpdates()

	combinedRaw := make([]Finding, 0, len(rawPanel)+len(rawOS))
	combinedRaw = append(combinedRaw, rawPanel...)
	combinedRaw = append(combinedRaw, rawOS...)
	rep.UnpatchedFindings = FilterHighUnpatchedFindings(combinedRaw)
	rep.PanelFindings = FilterPatchableFindings(rawPanel)
	rep.OSFindings = MergeSecurityUpdateFindings(FilterPatchableFindings(rawOS), rep.SecurityUpdates)
	sortFindings(rep.PanelFindings)
	sortFindings(rep.OSFindings)

	if scanErr != nil && len(rep.PanelFindings) == 0 && len(rep.OSFindings) == 0 && len(rep.UnpatchedFindings) == 0 {
		return rep, scanErr
	}

	panelJSON, _ := json.Marshal(rep.PanelFindings)
	osJSON, _ := json.Marshal(rep.OSFindings)
	unpatchedJSON, _ := json.Marshal(rep.UnpatchedFindings)
	_, _ = s.st.DB.Exec(`INSERT INTO cve_scans(id, node_id, scope, total_packages, vuln_count, high_count, findings_json, scanned_at) VALUES (?, 'local', 'panel', ?, ?, ?, ?, ?)`,
		"cve_"+vault.RandomHex(6), rep.PanelModules, len(rep.PanelFindings), countHigh(rep.PanelFindings), string(panelJSON), now)
	_, _ = s.st.DB.Exec(`INSERT INTO cve_scans(id, node_id, scope, total_packages, vuln_count, high_count, findings_json, scanned_at) VALUES (?, 'local', 'os', ?, ?, ?, ?, ?)`,
		"cve_"+vault.RandomHex(6), rep.OSPackageCount, len(rep.OSFindings), countHigh(rep.OSFindings), string(osJSON), now)
	_, _ = s.st.DB.Exec(`INSERT INTO cve_scans(id, node_id, scope, total_packages, vuln_count, high_count, findings_json, scanned_at) VALUES (?, 'local', 'unpatched', ?, ?, 0, ?, ?)`,
		"cve_"+vault.RandomHex(6), rep.PanelModules+rep.OSPackageCount, len(rep.UnpatchedFindings), string(unpatchedJSON), now)

	return rep, nil
}

func (s *Service) Latest() ScanReport {
	rep := ScanReport{
		PanelGoVersion:    runtime.Version(),
		PanelFindings:     []Finding{},
		OSFindings:        []Finding{},
		UnpatchedFindings: []Finding{},
		SecurityUpdates:   []SecurityUpdate{},
	}
	var pJSON, oJSON, uJSON string
	var pTotal, oTotal int
	var pTS, oTS int64
	_ = s.st.DB.QueryRow(`SELECT total_packages, findings_json, scanned_at FROM cve_scans WHERE node_id='local' AND scope='panel' ORDER BY scanned_at DESC LIMIT 1`).Scan(&pTotal, &pJSON, &pTS)
	_ = s.st.DB.QueryRow(`SELECT total_packages, findings_json, scanned_at FROM cve_scans WHERE node_id='local' AND scope='os' ORDER BY scanned_at DESC LIMIT 1`).Scan(&oTotal, &oJSON, &oTS)
	_ = s.st.DB.QueryRow(`SELECT findings_json FROM cve_scans WHERE node_id='local' AND scope='unpatched' ORDER BY scanned_at DESC LIMIT 1`).Scan(&uJSON)
	rep.PanelModules = pTotal
	rep.OSPackageCount = oTotal
	if oTS > pTS {
		rep.ScannedAt = oTS
	} else {
		rep.ScannedAt = pTS
	}
	if pJSON != "" {
		_ = json.Unmarshal([]byte(pJSON), &rep.PanelFindings)
	}
	if oJSON != "" {
		_ = json.Unmarshal([]byte(oJSON), &rep.OSFindings)
	}
	if uJSON != "" {
		_ = json.Unmarshal([]byte(uJSON), &rep.UnpatchedFindings)
	}
	s.enrichAptCandidates(rep.OSFindings)
	rep.SecurityUpdates, rep.UpgradableTotal = s.ListSecurityUpdates()
	rep.PanelFindings = FilterPatchableFindings(rep.PanelFindings)
	rep.OSFindings = MergeSecurityUpdateFindings(FilterPatchableFindings(rep.OSFindings), rep.SecurityUpdates)
	rep.UnpatchedFindings = FilterHighUnpatchedFindings(rep.UnpatchedFindings)
	sortFindings(rep.PanelFindings)
	sortFindings(rep.OSFindings)
	return rep
}

func (s *Service) FixPackage(pkg string) (string, error) {
	var b strings.Builder
	err := s.FixPackageStream(pkg, func(str string) { b.WriteString(str) })
	return b.String(), err
}

func (s *Service) FixPackageStream(pkg string, logf func(string)) error {
	return s.FixPackageStreamContext(context.Background(), pkg, logf)
}

func (s *Service) FixPackageStreamContext(ctx context.Context, pkg string, logf func(string)) error {
	return s.FixPackagesStreamContext(ctx, []string{pkg}, logf)
}

// FixPackagesStream upgrades one or more deduplicated Debian packages safely without shell interpolation,
// preserving existing modified configuration files and refreshing the CVE scan report afterward.
func (s *Service) FixPackagesStream(pkgs []string, logf func(string)) error {
	return s.FixPackagesStreamContext(context.Background(), pkgs, logf)
}

// FixPackagesStreamContext is the cancellable context-aware variant of FixPackagesStream.
func (s *Service) FixPackagesStreamContext(ctx context.Context, pkgs []string, logf func(string)) error {
	if logf == nil {
		logf = func(string) {}
	}
	clean, err := SanitizePackages(pkgs)
	if err != nil {
		return err
	}
	if len(clean) == 0 {
		return fmt.Errorf("no packages specified")
	}
	if runtime.GOOS != "linux" {
		logf(fmt.Sprintf("[win-mock] upgraded %d packages: %s\n", len(clean), strings.Join(clean, ", ")))
		return nil
	}
	mgr := hostsys.DetectPkgManager()
	switch mgr {
	case "dnf", "yum":
		args := []string{"upgrade", "-y", "--"}
		args = append(args, clean...)
		logf(fmt.Sprintf("[cve] upgrading %d packages via %s: %s\n", len(clean), mgr, strings.Join(clean, " ")))
		if err := tasks.RunCmdStreamContext(ctx, mgr, args, logf); err != nil {
			return err
		}
	case "apk":
		logf("[cve] updating apk package index...\n")
		if err := tasks.RunCmdStreamContext(ctx, "apk", []string{"update"}, logf); err != nil {
			return err
		}
		args := []string{"upgrade", "--"}
		args = append(args, clean...)
		logf(fmt.Sprintf("[cve] upgrading %d packages via apk: %s\n", len(clean), strings.Join(clean, " ")))
		if err := tasks.RunCmdStreamContext(ctx, "apk", args, logf); err != nil {
			return err
		}
	default:
		logf(fmt.Sprintf("[cve] updating apt package index (%d unique packages to upgrade)...\n", len(clean)))
		if err := tasks.RunCmdStreamContext(ctx, "env", []string{
			"DEBIAN_FRONTEND=noninteractive",
			"apt-get", "-o", "DPkg::Lock::Timeout=120", "update",
		}, logf); err != nil {
			return err
		}
		args := []string{
			"DEBIAN_FRONTEND=noninteractive",
			"apt-get",
			"-o", "DPkg::Lock::Timeout=120",
			"-o", "Dpkg::Options::=--force-confdef",
			"-o", "Dpkg::Options::=--force-confold",
			"install", "-y", "--only-upgrade", "--",
		}
		args = append(args, clean...)
		logf(fmt.Sprintf("[cve] upgrading packages: %s\n", strings.Join(clean, " ")))
		if err := tasks.RunCmdStreamContext(ctx, "env", args, logf); err != nil {
			return err
		}
	}
	logf("[cve] upgrade complete; re-scanning CVEs via OSV.dev...\n")
	if rep, err := s.ScanNow(); err == nil {
		logf(fmt.Sprintf("[cve] rescan done: panel=%d, os=%d, security_updates=%d\n", len(rep.PanelFindings), len(rep.OSFindings), len(rep.SecurityUpdates)))
	} else {
		logf(fmt.Sprintf("[cve] warning: rescan failed: %v\n", err))
	}
	return nil
}

// FixSecurityUpdatesStream upgrades all host packages with available *-security candidates.
func (s *Service) FixSecurityUpdatesStream(logf func(string)) error {
	return s.FixSecurityUpdatesStreamContext(context.Background(), logf)
}

// FixSecurityUpdatesStreamContext is the cancellable context-aware variant of FixSecurityUpdatesStream.
func (s *Service) FixSecurityUpdatesStreamContext(ctx context.Context, logf func(string)) error {
	if logf == nil {
		logf = func(string) {}
	}
	if runtime.GOOS != "linux" {
		logf("[win-mock] upgraded 0 security packages\n")
		return nil
	}
	mgr := hostsys.DetectPkgManager()
	switch mgr {
	case "dnf", "yum":
		logf(fmt.Sprintf("[cve] upgrading security packages via %s...\n", mgr))
		if err := tasks.RunCmdStreamContext(ctx, mgr, []string{"upgrade", "--security", "-y"}, logf); err != nil {
			return err
		}
	case "apk":
		logf("[cve] updating and upgrading packages via apk...\n")
		if err := tasks.RunCmdStreamContext(ctx, "apk", []string{"update"}, logf); err != nil {
			return err
		}
		if err := tasks.RunCmdStreamContext(ctx, "apk", []string{"upgrade"}, logf); err != nil {
			return err
		}
	default:
		logf("[cve] updating apt package index for security repositories...\n")
		if err := tasks.RunCmdStreamContext(ctx, "env", []string{
			"DEBIAN_FRONTEND=noninteractive",
			"apt-get", "-o", "DPkg::Lock::Timeout=120", "update",
		}, logf); err != nil {
			return err
		}
		secUpdates, _ := s.ListSecurityUpdates()
		if len(secUpdates) == 0 {
			logf("[cve] all security packages are already up to date.\n")
			return nil
		}
		pkgs := make([]string, 0, len(secUpdates))
		for _, u := range secUpdates {
			pkgs = append(pkgs, u.Package)
		}
		clean, err := SanitizePackages(pkgs)
		if err != nil {
			return err
		}
		logf(fmt.Sprintf("[cve] upgrading %d security packages: %s\n", len(clean), strings.Join(clean, " ")))
		args := []string{
			"DEBIAN_FRONTEND=noninteractive",
			"apt-get",
			"-o", "DPkg::Lock::Timeout=120",
			"-o", "Dpkg::Options::=--force-confdef",
			"-o", "Dpkg::Options::=--force-confold",
			"install", "-y", "--only-upgrade", "--",
		}
		args = append(args, clean...)
		if err := tasks.RunCmdStreamContext(ctx, "env", args, logf); err != nil {
			return err
		}
	}
	logf("[cve] security upgrade complete; re-scanning CVEs via OSV.dev...\n")
	if rep, err := s.ScanNow(); err == nil {
		logf(fmt.Sprintf("[cve] rescan done: panel=%d, os=%d, security_updates=%d\n", len(rep.PanelFindings), len(rep.OSFindings), len(rep.SecurityUpdates)))
	} else {
		logf(fmt.Sprintf("[cve] warning: rescan failed: %v\n", err))
	}
	return nil
}

func countHigh(list []Finding) int {
	n := 0
	for _, f := range list {
		if f.Severity == "HIGH" || f.Severity == "CRITICAL" {
			n++
		}
	}
	return n
}
