package waf

import (
	"context"
	"strings"
	"testing"
	"time"
)

const csAlerts = `[
 {"id": 11, "created_at": "2024-05-01T10:00:00Z", "scenario": "crowdsecurity/ssh-bf", "source": {"ip": "203.0.113.9", "cn": "de", "scope": "Ip", "value": "203.0.113.9"},
  "decisions": [
   {"id": 101, "origin": "crowdsec", "type": "ban", "scope": "Ip", "value": "203.0.113.9", "duration": "3h59m30.5s", "scenario": "crowdsecurity/ssh-bf"},
   {"id": 102, "origin": "cscli", "type": "ban", "scope": "Range", "value": "198.51.100.0/24", "duration": "1h0m0s", "scenario": "manual"},
   {"id": 103, "origin": "cscli", "type": "ban", "scope": "Country", "value": "CN", "duration": "1h"},
   {"id": 104, "origin": "cscli", "type": "ban", "scope": "Ip", "value": "evil;rm", "duration": "1h"},
   {"id": 105, "origin": "cscli", "type": "ban", "scope": "Ip", "value": "192.0.2.1", "duration": "-5m"}
  ]}
]`

func TestParseCrowdSecDecisions(t *testing.T) {
	now := time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
	ds, err := ParseCrowdSecDecisions([]byte(csAlerts), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 {
		t.Fatalf("expected 2 valid decisions, got %+v", ds)
	}
	if ds[0].Value != "203.0.113.9" || ds[0].Country != "DE" || ds[0].Scenario != "crowdsecurity/ssh-bf" {
		t.Fatalf("decision 0: %+v", ds[0])
	}
	if got := ds[0].ExpiresAt - now.Unix(); got != 4*3600-30 && got != 4*3600-31 {
		t.Fatalf("remaining parse: %d", got)
	}
	wantCreated := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC).Unix()
	if ds[0].CreatedAt != wantCreated {
		t.Fatalf("created at: %d want %d", ds[0].CreatedAt, wantCreated)
	}
	if ds[1].Scope != "range" || ds[1].Value != "198.51.100.0/24" {
		t.Fatalf("decision 1: %+v", ds[1])
	}

	for _, empty := range []string{"", "null", "  null \n", "[]"} {
		got, err := ParseCrowdSecDecisions([]byte(empty), now)
		if err != nil || len(got) != 0 {
			t.Fatalf("empty %q => %v %v", empty, got, err)
		}
	}
	if _, err := ParseCrowdSecDecisions([]byte("{not json"), now); err == nil {
		t.Fatal("expected parse error")
	}
	flat := `[{"id":7,"origin":"cscli","type":"ban","scope":"Ip","value":"203.0.113.70","duration":"2h","scenario":"manual","created_at":"2024-05-01T11:00:00Z"}]`
	fl, err := ParseCrowdSecDecisions([]byte(flat), now)
	if err != nil || len(fl) != 1 || fl[0].Value != "203.0.113.70" {
		t.Fatalf("flat format: %v %v", fl, err)
	}
}

func TestCrowdSecBanUnbanArgv(t *testing.T) {
	f := newFake("cscli")
	c := CrowdSec{R: f}
	if err := c.Ban(context.Background(), "203.0.113.5", 6, "bad bot"); err != nil {
		t.Fatal(err)
	}
	if err := c.Ban(context.Background(), "198.51.100.0/24", 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := c.Unban(context.Background(), "203.0.113.5"); err != nil {
		t.Fatal(err)
	}
	if err := c.Unban(context.Background(), "198.51.100.0/24"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"cscli decisions add --ip 203.0.113.5 --duration 6h --type ban --reason panel: bad bot",
		"cscli decisions add --range 198.51.100.0/24 --duration 24h --type ban --reason panel: manual",
		"cscli decisions delete --ip 203.0.113.5",
		"cscli decisions delete --range 198.51.100.0/24",
	}
	if len(f.calls) != len(want) {
		t.Fatalf("calls %v", f.calls)
	}
	for i, w := range want {
		if got := strings.Join(f.calls[i], " "); got != w {
			t.Errorf("call %d: %q want %q", i, got, w)
		}
	}
	n := len(f.calls)
	for _, bad := range []string{"", "--help", "1.2.3.4 --ip 5.6.7.8", "$(id)", "127.0.0.1", "::1", "1.2.3.4;ls"} {
		if err := c.Ban(context.Background(), bad, 1, "x"); err == nil {
			t.Errorf("ban %q must fail", bad)
		}
		if err := c.Unban(context.Background(), bad); err == nil && bad != "127.0.0.1" && bad != "::1" {
			t.Errorf("unban %q must fail", bad)
		}
	}
	if err := c.Ban(context.Background(), "203.0.113.5", 99999, "x"); err == nil {
		t.Error("absurd duration must fail")
	}
	// Reason with quotes/newlines is cleaned, never able to inject an extra argv element
	if err := c.Ban(context.Background(), "203.0.113.6", 1, "a\"b\n--ip 1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	last := f.calls[len(f.calls)-1]
	if last[len(last)-1] != "panel: ab--ip 1.1.1.1" {
		t.Fatalf("reason not cleaned: %q", last[len(last)-1])
	}
	_ = n
	if err := (CrowdSec{R: newFake()}).Ban(context.Background(), "203.0.113.5", 1, ""); err == nil {
		t.Fatal("expected not installed error")
	}
}

func TestCrowdSecDetect(t *testing.T) {
	f := newFake("cscli")
	f.out["cscli version"] = "2024/05/01 10:00:00 version: v1.6.2-debian\nGoVersion: go1.22\n"
	info := CrowdSec{R: f}.Detect(context.Background())
	if !info.Installed || !info.Running || info.Version != "v1.6.2-debian" {
		t.Fatalf("%+v", info)
	}
	if info := (CrowdSec{R: newFake()}).Detect(context.Background()); info.Installed {
		t.Fatal("should be missing")
	}
}
