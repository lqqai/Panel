package monitors

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
)

// DomainWhoisResult holds parsed domain expiration info.
type DomainWhoisResult struct {
	Domain    string `json:"domain"`
	Registrar string `json:"registrar"`
	ExpiresAt int64  `json:"expires_at"`
	DaysLeft  int    `json:"days_left"`
}

var (
	reExpiryLine = regexp.MustCompile(`(?i)(?:Registry Expiry Date|Expiration Date|Registrar Registration Expiration Date|paid-till|Expiry date|Expiration Time|expires):\s*(.+)`)
	reRegistrar  = regexp.MustCompile(`(?i)(?:Registrar|Sponsoring Registrar):\s*(.+)`)
	reDomainName = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)
)

// CheckDomainWHOIS queries RDAP first and falls back to TCP:43 WHOIS.
func CheckDomainWHOIS(ctx context.Context, st *store.Store, domain string) (DomainWhoisResult, error) {
	dom := strings.ToLower(strings.TrimSpace(domain))
	if !reDomainName.MatchString(dom) {
		return DomainWhoisResult{}, fmt.Errorf("invalid domain: %q", domain)
	}
	res, err := queryRDAP(ctx, st, dom)
	if err == nil && res.ExpiresAt > 0 {
		return res, nil
	}
	wres, werr := queryWhoisTCP(ctx, dom)
	if werr == nil && wres.ExpiresAt > 0 {
		return wres, nil
	}
	if err != nil {
		return res, err
	}
	return wres, werr
}

func queryRDAP(ctx context.Context, st *store.Store, domain string) (DomainWhoisResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://rdap.org/domain/"+domain, nil)
	if err != nil {
		return DomainWhoisResult{}, err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	resp, err := proxyhttp.SafeClient(st, 12*time.Second).Do(req)
	if err != nil {
		return DomainWhoisResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return DomainWhoisResult{}, fmt.Errorf("rdap HTTP %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	var parsed struct {
		Events []struct {
			EventAction string `json:"eventAction"`
			EventDate   string `json:"eventDate"`
		} `json:"events"`
		Entities []struct {
			Roles      []string `json:"roles"`
			VCardArray []any    `json:"vcardArray"`
		} `json:"entities"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return DomainWhoisResult{}, err
	}
	out := DomainWhoisResult{Domain: domain, DaysLeft: -1}
	for _, ev := range parsed.Events {
		if strings.EqualFold(ev.EventAction, "expiration") {
			if t, terr := parseAnyDate(ev.EventDate); terr == nil {
				out.ExpiresAt = t.Unix()
				out.DaysLeft = int(time.Until(t).Hours() / 24)
			}
		}
	}
	for _, ent := range parsed.Entities {
		isReg := false
		for _, r := range ent.Roles {
			if strings.EqualFold(r, "registrar") {
				isReg = true
			}
		}
		if isReg && len(ent.VCardArray) >= 2 {
			if rows, ok := ent.VCardArray[1].([]any); ok {
				for _, row := range rows {
					if cols, ok := row.([]any); ok && len(cols) >= 4 && fmt.Sprint(cols[0]) == "fn" {
						out.Registrar = strings.TrimSpace(fmt.Sprint(cols[3]))
						break
					}
				}
			}
		}
	}
	if out.ExpiresAt == 0 {
		return out, errors.New("rdap response missing expiration date")
	}
	return out, nil
}

func queryWhoisTCP(ctx context.Context, domain string) (DomainWhoisResult, error) {
	parts := strings.Split(domain, ".")
	tld := parts[len(parts)-1]
	server := "whois.iana.org"
	if known := map[string]string{
		"com": "whois.verisign-grs.com",
		"net": "whois.verisign-grs.com",
		"org": "whois.pir.org",
		"io":  "whois.nic.io",
		"dev": "whois.nic.google",
		"app": "whois.nic.google",
		"cn":  "whois.cnnic.cn",
		"me":  "whois.nic.me",
		"cc":  "ccwhois.verisign-grs.com",
		"xyz": "whois.nic.xyz",
		"top": "whois.nic.top",
	}[tld]; known != "" {
		server = known
	}
	raw, err := dialWhois(ctx, server, domain)
	if err != nil {
		return DomainWhoisResult{}, err
	}
	return ParseWhoisText(domain, raw), nil
}

func dialWhois(ctx context.Context, server, domain string) (string, error) {
	d := net.Dialer{Timeout: 8 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(server, "43"))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := fmt.Fprintf(conn, "%s\r\n", domain); err != nil {
		return "", err
	}
	b, err := io.ReadAll(io.LimitReader(bufio.NewReader(conn), 128<<10))
	return string(b), err
}

// ParseWhoisText parses registrar and expiration date from raw WHOIS output.
func ParseWhoisText(domain, text string) DomainWhoisResult {
	res := DomainWhoisResult{Domain: domain, DaysLeft: -1}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if res.ExpiresAt == 0 {
			if m := reExpiryLine.FindStringSubmatch(line); len(m) == 2 {
				if t, err := parseAnyDate(strings.TrimSpace(m[1])); err == nil {
					res.ExpiresAt = t.Unix()
					res.DaysLeft = int(time.Until(t).Hours() / 24)
				}
			}
		}
		if res.Registrar == "" {
			if m := reRegistrar.FindStringSubmatch(line); len(m) == 2 {
				res.Registrar = strings.TrimSpace(m[1])
			}
		}
	}
	return res
}

func parseAnyDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05",
		"2006-01-02",
		"02-Jan-2006",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized date: %q", s)
}
