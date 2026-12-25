package waf

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// EngineInfo describes one external ban engine (fail2ban or CrowdSec) detected on the host.
type EngineInfo struct {
	Name      string     `json:"name"` // fail2ban | crowdsec
	Installed bool       `json:"installed"`
	Running   bool       `json:"running"`
	Version   string     `json:"version,omitempty"`
	Error     string     `json:"error,omitempty"`
	Jails     []JailInfo `json:"jails,omitempty"`
}

// JailInfo is one fail2ban jail (or one CrowdSec scenario bucket is not modelled).
type JailInfo struct {
	Name            string   `json:"name"`
	CurrentlyBanned int      `json:"currently_banned"`
	TotalBanned     int      `json:"total_banned"`
	BannedIPs       []string `json:"banned_ips,omitempty"`
}

var reJailName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@:-]{0,63}$`)

// ValidJailName guards the jail argument (no leading dash, no whitespace or shell/meta characters).
func ValidJailName(s string) bool { return reJailName.MatchString(s) }

// ParseJailList extracts jail names from `fail2ban-client status` output.
func ParseJailList(out string) []string {
	for _, ln := range strings.Split(out, "\n") {
		if i := strings.Index(ln, "Jail list:"); i >= 0 {
			raw := strings.TrimSpace(ln[i+len("Jail list:"):])
			var names []string
			for _, p := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
				if ValidJailName(p) {
					names = append(names, p)
				}
			}
			return names
		}
	}
	return nil
}

// ParseJailStatus parses `fail2ban-client status <jail>`.
func ParseJailStatus(name, out string) JailInfo {
	ji := JailInfo{Name: name}
	for _, ln := range strings.Split(out, "\n") {
		l := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(ln), "|`- "))
		switch {
		case strings.HasPrefix(l, "Currently banned:"):
			ji.CurrentlyBanned, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(l, "Currently banned:")))
		case strings.HasPrefix(l, "Total banned:"):
			ji.TotalBanned, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(l, "Total banned:")))
		case strings.HasPrefix(l, "Banned IP list:"):
			for _, p := range strings.Fields(strings.TrimPrefix(l, "Banned IP list:")) {
				if _, err := ParseIPStrict(p); err == nil {
					ji.BannedIPs = append(ji.BannedIPs, p)
				}
			}
		}
	}
	return ji
}

// F2BBan is one banned IP of a jail with optional timing information.
type F2BBan struct {
	IP        string
	Jail      string
	BannedAt  int64 // 0 when unknown
	ExpiresAt int64 // 0 when unknown/permanent
	Permanent bool  // bantime is negative (never expires)
	Known     bool  // timing information was available (`--with-time`)
}

var reBanTime = regexp.MustCompile(`^(\S+)\s+(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})\s*\+\s*(-?\d+)\s*=\s*(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})`)

// ParseBanTimes parses `fail2ban-client get <jail> banip --with-time` lines:
//
//	1.2.3.4 \t2024-05-01 10:00:00 + 600 = 2024-05-01 10:10:00
func ParseBanTimes(jail, out string, loc *time.Location) []F2BBan {
	if loc == nil {
		loc = time.Local
	}
	var res []F2BBan
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		m := reBanTime.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		if _, err := ParseIPStrict(m[1]); err != nil {
			continue
		}
		b := F2BBan{IP: m[1], Jail: jail, Known: true}
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", m[2], loc); err == nil {
			b.BannedAt = t.Unix()
		}
		if secs, _ := strconv.Atoi(m[3]); secs < 0 {
			b.Permanent = true
		} else if t, err := time.ParseInLocation("2006-01-02 15:04:05", m[4], loc); err == nil {
			b.ExpiresAt = t.Unix()
		}
		res = append(res, b)
	}
	return res
}

// Fail2ban talks to fail2ban-client through a Runner.
type Fail2ban struct{ R Runner }

const f2bBin = "fail2ban-client"

// Detect probes installation, daemon liveness and (when running) every jail.
func (f Fail2ban) Detect(ctx context.Context) EngineInfo {
	info := EngineInfo{Name: "fail2ban"}
	if _, err := f.R.LookPath(f2bBin); err != nil {
		return info
	}
	info.Installed = true
	if out, err := f.R.Run(ctx, f2bBin, "--version"); err == nil {
		info.Version = firstLine(string(out))
	}
	out, err := f.R.Run(ctx, f2bBin, "status")
	if err != nil {
		info.Error = "fail2ban server is not reachable: " + trimErr(err)
		return info
	}
	info.Running = true
	for _, name := range ParseJailList(string(out)) {
		jo, jerr := f.R.Run(ctx, f2bBin, "status", name)
		if jerr != nil {
			info.Jails = append(info.Jails, JailInfo{Name: name})
			continue
		}
		info.Jails = append(info.Jails, ParseJailStatus(name, string(jo)))
	}
	return info
}

// Bans lists banned IPs of all jails, enriching with timing data when fail2ban supports `--with-time`.
func (f Fail2ban) Bans(ctx context.Context, jails []JailInfo) []F2BBan {
	var res []F2BBan
	for _, j := range jails {
		if !ValidJailName(j.Name) || j.CurrentlyBanned == 0 && len(j.BannedIPs) == 0 {
			continue
		}
		var list []F2BBan
		if out, err := f.R.Run(ctx, f2bBin, "get", j.Name, "banip", "--with-time"); err == nil {
			list = ParseBanTimes(j.Name, string(out), nil)
		}
		if len(list) == 0 {
			for _, ip := range j.BannedIPs {
				list = append(list, F2BBan{IP: ip, Jail: j.Name})
			}
		}
		res = append(res, list...)
	}
	return res
}

// Ban bans ip in jail (argv array; ip must be a plain IP, jail must match ValidJailName).
func (f Fail2ban) Ban(ctx context.Context, jail, ip string) error {
	ipv, jv, err := f.checkArgs(jail, ip)
	if err != nil {
		return err
	}
	_, err = f.R.Run(ctx, f2bBin, "set", jv, "banip", ipv)
	return err
}

// Unban removes ip from jail.
func (f Fail2ban) Unban(ctx context.Context, jail, ip string) error {
	ipv, jv, err := f.checkArgs(jail, ip)
	if err != nil {
		return err
	}
	_, err = f.R.Run(ctx, f2bBin, "set", jv, "unbanip", ipv)
	return err
}

func (f Fail2ban) checkArgs(jail, ip string) (string, string, error) {
	if _, err := f.R.LookPath(f2bBin); err != nil {
		return "", "", fmt.Errorf("fail2ban: %w", ErrNotInstalled)
	}
	if !ValidJailName(jail) {
		return "", "", errors.New("invalid jail name")
	}
	parsed, err := ParseIPStrict(ip)
	if err != nil {
		return "", "", err
	}
	if parsed.IsLoopback() || parsed.IsUnspecified() {
		return "", "", errors.New("refusing to ban loopback/unspecified address")
	}
	return parsed.String(), jail, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return s
}

func trimErr(err error) string {
	s := err.Error()
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
