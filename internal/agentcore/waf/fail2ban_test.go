package waf

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	bins  map[string]bool
	calls [][]string
	out   map[string]string // joined argv -> output
	errs  map[string]error
}

func newFake(bins ...string) *fakeRunner {
	f := &fakeRunner{bins: map[string]bool{}, out: map[string]string{}, errs: map[string]error{}}
	for _, b := range bins {
		f.bins[b] = true
	}
	return f
}

func (f *fakeRunner) LookPath(name string) (string, error) {
	if f.bins[name] {
		return "/usr/bin/" + name, nil
	}
	return "", exec.ErrNotFound
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	argv := append([]string{name}, args...)
	f.calls = append(f.calls, argv)
	key := strings.Join(argv, " ")
	if e, ok := f.errs[key]; ok {
		return nil, e
	}
	return []byte(f.out[key]), nil
}

const f2bStatus = `Status
|- Number of jail:	2
` + "`- Jail list:\tnginx-http-auth, sshd\n"

const f2bJail = `Status for the jail: sshd
|- Filter
|  |- Currently failed:	0
|  |- Total failed:	12
|  ` + "`- Journal matches:\t_SYSTEMD_UNIT=sshd.service + _COMM=sshd\n" + `|- Actions
   |- Currently banned:	2
   |- Total banned:	5
   ` + "`- Banned IP list:\t203.0.113.5 2001:db8::7 not-an-ip\n"

func TestParseFail2banOutputs(t *testing.T) {
	jails := ParseJailList(f2bStatus)
	if strings.Join(jails, ",") != "nginx-http-auth,sshd" {
		t.Fatalf("jails: %v", jails)
	}
	ji := ParseJailStatus("sshd", f2bJail)
	if ji.CurrentlyBanned != 2 || ji.TotalBanned != 5 || len(ji.BannedIPs) != 2 || ji.BannedIPs[1] != "2001:db8::7" {
		t.Fatalf("jail status: %+v", ji)
	}
	if ParseJailList("nothing here") != nil {
		t.Fatal("expected nil")
	}
}

func TestParseBanTimes(t *testing.T) {
	loc := time.UTC
	out := "203.0.113.5 \t2024-05-01 10:00:00 + 600 = 2024-05-01 10:10:00\n" +
		"2001:db8::7 \t2024-05-01 11:00:00 + -1 = 2024-05-01 11:00:00\n" +
		"garbage line\n" +
		"bad-ip \t2024-05-01 10:00:00 + 600 = 2024-05-01 10:10:00\n"
	list := ParseBanTimes("sshd", out, loc)
	if len(list) != 2 {
		t.Fatalf("got %+v", list)
	}
	if list[0].ExpiresAt-list[0].BannedAt != 600 || list[0].Jail != "sshd" || !list[0].Known {
		t.Fatalf("timed ban wrong: %+v", list[0])
	}
	if !list[1].Permanent || list[1].ExpiresAt != 0 {
		t.Fatalf("permanent ban wrong: %+v", list[1])
	}
}

func TestFail2banDetectAndBans(t *testing.T) {
	f := newFake("fail2ban-client")
	f.out["fail2ban-client --version"] = "Fail2Ban v1.0.2\n"
	f.out["fail2ban-client status"] = f2bStatus
	f.out["fail2ban-client status sshd"] = f2bJail
	f.out["fail2ban-client status nginx-http-auth"] = "Status for the jail: nginx-http-auth\n   |- Currently banned:\t0\n   |- Total banned:\t0\n   `- Banned IP list:\t\n"
	f.out["fail2ban-client get sshd banip --with-time"] = "203.0.113.5 \t2024-05-01 10:00:00 + 600 = 2024-05-01 10:10:00\n"
	fb := Fail2ban{R: f}
	info := fb.Detect(context.Background())
	if !info.Installed || !info.Running || info.Version != "Fail2Ban v1.0.2" || len(info.Jails) != 2 {
		t.Fatalf("info: %+v", info)
	}
	bans := fb.Bans(context.Background(), info.Jails)
	if len(bans) != 1 || bans[0].IP != "203.0.113.5" || bans[0].Jail != "sshd" {
		t.Fatalf("bans: %+v", bans)
	}

	// Not installed
	if info := (Fail2ban{R: newFake()}).Detect(context.Background()); info.Installed || info.Running {
		t.Fatalf("expected not installed: %+v", info)
	}
	// Installed but daemon down
	down := newFake("fail2ban-client")
	down.errs["fail2ban-client status"] = errors.New("exit status 255")
	if info := (Fail2ban{R: down}).Detect(context.Background()); !info.Installed || info.Running || info.Error == "" {
		t.Fatalf("expected installed-but-down: %+v", info)
	}
}

func TestFail2banBanUnbanArgvAndInjection(t *testing.T) {
	f := newFake("fail2ban-client")
	fb := Fail2ban{R: f}
	if err := fb.Ban(context.Background(), "sshd", "203.0.113.5"); err != nil {
		t.Fatal(err)
	}
	if err := fb.Unban(context.Background(), "sshd", "2001:db8::7"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"fail2ban-client", "set", "sshd", "banip", "203.0.113.5"},
		{"fail2ban-client", "set", "sshd", "unbanip", "2001:db8::7"},
	}
	if len(f.calls) != 2 {
		t.Fatalf("calls: %v", f.calls)
	}
	for i := range want {
		if strings.Join(f.calls[i], "\x00") != strings.Join(want[i], "\x00") {
			t.Fatalf("call %d: %v want %v", i, f.calls[i], want[i])
		}
	}
	n := len(f.calls)
	badJails := []string{"", "-x", "sshd;ls", "sshd banip 1.1.1.1", "a b", "$(id)", "sshd\n", strings.Repeat("a", 80)}
	for _, j := range badJails {
		if err := fb.Ban(context.Background(), j, "203.0.113.5"); err == nil {
			t.Errorf("jail %q must be rejected", j)
		}
	}
	badIPs := []string{"", "--help", "1.2.3.4; reboot", "127.0.0.1", "::1", "0.0.0.0", "1.2.3.0/24", "$(id)"}
	for _, ip := range badIPs {
		if err := fb.Ban(context.Background(), "sshd", ip); err == nil {
			t.Errorf("ip %q must be rejected", ip)
		}
		if err := fb.Unban(context.Background(), "sshd", ip); err == nil && ip != "127.0.0.1" && ip != "::1" && ip != "0.0.0.0" {
			t.Errorf("unban ip %q must be rejected", ip)
		}
	}
	if len(f.calls) != n {
		t.Fatalf("invalid input must never reach the runner: %v", f.calls[n:])
	}
	if err := (Fail2ban{R: newFake()}).Ban(context.Background(), "sshd", "203.0.113.5"); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("expected ErrNotInstalled, got %v", err)
	}
}
