package logs

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDetectLevel(t *testing.T) {
	cases := []struct {
		msg  string
		want string
	}{
		{`time=2026-01-01T00:00:00Z level=warn msg="slow"`, LevelWarn},
		{`{"level":"error","msg":"boom"}`, LevelError},
		{`{"severity": "INFO", "msg":"ok"}`, LevelInfo},
		{`2026/01/01 00:00:00 [crit] 12#12: *1 SSL_do_handshake() failed`, LevelError},
		{`[notice] signal process started`, LevelInfo},
		{`2026-01-01 ERROR something broke`, LevelError},
		{`WARN disk almost full`, LevelWarn},
		{`DEBUG cache miss`, LevelDebug},
		{`panic: runtime error: index out of range`, LevelError},
		{`Error: connect ECONNREFUSED 127.0.0.1:5432`, LevelError},
		{`warning: deprecated option`, LevelWarn},
		{`GET /index.html 200`, ""},
		{`0 errors, 0 warnings`, ""},
	}
	for _, c := range cases {
		if got := DetectLevel(c.msg); got != c.want {
			t.Errorf("DetectLevel(%q) = %q, want %q", c.msg, got, c.want)
		}
	}
}

func TestNormalizeLevelAndPriority(t *testing.T) {
	for in, want := range map[string]string{"WARNING": LevelWarn, "err": LevelError, "Fatal": LevelError, "trace": LevelDebug, "notice": LevelInfo} {
		if got, ok := NormalizeLevel(in); !ok || got != want {
			t.Errorf("NormalizeLevel(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
	if _, ok := NormalizeLevel("loud"); ok {
		t.Error("expected invalid level")
	}
	for p, want := range map[int]string{0: LevelError, 3: LevelError, 4: LevelWarn, 5: LevelInfo, 6: LevelInfo, 7: LevelDebug, -1: LevelInfo} {
		if got := LevelFromPriority(p); got != want {
			t.Errorf("LevelFromPriority(%d) = %q want %q", p, got, want)
		}
	}
	if LevelFromHTTPStatus(503) != LevelError || LevelFromHTTPStatus(404) != LevelWarn || LevelFromHTTPStatus(200) != LevelInfo {
		t.Error("LevelFromHTTPStatus mismatch")
	}
}

func TestParseSourceID(t *testing.T) {
	ok := map[string]string{
		"agent":                                "agent",
		"docker:my-app_1":                      "docker:my-app_1",
		"systemd:nginx":                        "systemd:nginx.service",
		"systemd:wg-quick@wg0.service":         "systemd:wg-quick@wg0.service",
		"nginx:nginx/access.log":               "nginx:nginx/access.log",
		"nginx:sites/a.example.com.access.log": "nginx:sites/a.example.com.access.log",
	}
	for in, want := range ok {
		got, err := CanonicalSourceID(in)
		if err != nil || got != want {
			t.Errorf("CanonicalSourceID(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"", "docker:", "docker:-rm", "docker:a b", "docker:a;ls", "docker:../x", "systemd:--help", "systemd:a b",
		"systemd:foo;rm -rf /", "systemd:$(id)", "systemd:x.bar", "nginx:../etc/passwd", "nginx:nginx/../../etc/passwd.log",
		"nginx:nginx/a/b.log", "nginx:access.log", "nginx:nginx/a.txt", "file:/etc/passwd", "journal:x", "docker:a|b",
	}
	for _, in := range bad {
		if _, err := CanonicalSourceID(in); err == nil {
			t.Errorf("CanonicalSourceID(%q) should fail", in)
		}
	}
}

func TestParseQuery(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	v := url.Values{
		"source": {"docker:web,systemd:sshd", "docker:web"},
		"type":   {"docker,nginx"},
		"q":      {"  timeout  "},
		"level":  {"warning"},
		"since":  {"1h"},
		"limit":  {"50"},
		"offset": {"100"},
	}
	q, err := ParseQuery(v, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Sources) != 2 || q.Sources[0] != "docker:web" || q.Sources[1] != "systemd:sshd.service" {
		t.Errorf("sources = %v", q.Sources)
	}
	if q.Keyword != "timeout" || q.MinLevel != LevelWarn || q.Limit != 50 || q.Offset != 100 {
		t.Errorf("unexpected query %+v", q)
	}
	if q.FromMs != now.Add(-time.Hour).UnixMilli() || q.ToMs != 0 {
		t.Errorf("since window wrong: %d %d", q.FromMs, q.ToMs)
	}
	if len(q.Types) != 2 {
		t.Errorf("types = %v", q.Types)
	}

	q, err = ParseQuery(url.Values{"from": {"1700000000"}, "to": {"1700003600000"}, "levels": {"warn,error"}, "limit": {"9999"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if q.FromMs != 1700000000000 || q.ToMs != 1700003600000 || q.Limit != MaxLimit || !q.Levels[LevelWarn] || !q.Levels[LevelError] || q.Levels[LevelInfo] {
		t.Errorf("unexpected query %+v", q)
	}

	q, err = ParseQuery(url.Values{"from": {"2026-05-01T10:00:00Z"}, "to": {"2026-05-01T11:00:00Z"}}, now)
	if err != nil || q.FromMs != time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC).UnixMilli() {
		t.Errorf("rfc3339 parse: %+v %v", q, err)
	}

	q, err = ParseQuery(url.Values{}, now)
	if err != nil || q.Limit != DefaultLimit || q.FromMs != 0 {
		t.Errorf("defaults: %+v %v", q, err)
	}

	badQueries := []url.Values{
		{"source": {"docker:a;b"}},
		{"type": {"kernel"}},
		{"level": {"loud"}},
		{"levels": {"warn,loud"}},
		{"from": {"yesterday"}},
		{"since": {"5y"}},
		{"from": {"1700003600"}, "to": {"1700000000"}},
		{"from": {"1600000000"}, "to": {"1700000000"}},
		{"limit": {"-1"}},
		{"limit": {"abc"}},
		{"offset": {"-5"}},
		{"offset": {"1900"}, "limit": {"200"}},
		{"q": {strings.Repeat("a", MaxKeywordLen+1)}},
	}
	for i, bv := range badQueries {
		if _, err := ParseQuery(bv, now); err == nil {
			t.Errorf("bad query %d (%v) should fail", i, bv)
		}
	}
	many := url.Values{}
	for i := 0; i <= MaxSources; i++ {
		many.Add("source", fmt.Sprintf("docker:c%d", i))
	}
	if _, err := ParseQuery(many, now); err == nil {
		t.Error("too many sources should fail")
	}
}

func TestFilterMatch(t *testing.T) {
	e := Entry{TS: 5000, Level: LevelWarn, Message: "Connection Timeout to db"}
	cases := []struct {
		name string
		q    Query
		want bool
	}{
		{"empty", Query{}, true},
		{"keyword ci", Query{Keyword: "connection timeout"}, true},
		{"keyword miss", Query{Keyword: "refused"}, false},
		{"min level ok", Query{MinLevel: LevelWarn}, true},
		{"min level too high", Query{MinLevel: LevelError}, false},
		{"exact set hit", Query{Levels: map[string]bool{LevelWarn: true}}, true},
		{"exact set miss", Query{Levels: map[string]bool{LevelError: true}, MinLevel: LevelDebug}, false},
		{"from ok", Query{FromMs: 5000}, true},
		{"from late", Query{FromMs: 5001}, false},
		{"to ok", Query{ToMs: 5000}, true},
		{"to early", Query{ToMs: 4999}, false},
	}
	for _, c := range cases {
		if got := NewFilter(c.q).Match(e); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestSortPageCap(t *testing.T) {
	es := []Entry{
		{TS: 10, Source: "b", Message: "1"},
		{TS: 30, Source: "a", Message: "2"},
		{TS: 20, Source: "a", Message: "3"},
		{TS: 30, Source: "a", Message: "4"},
		{TS: 30, Source: "0", Message: "5"},
	}
	SortEntries(es)
	var order []string
	for _, e := range es {
		order = append(order, e.Message)
	}
	if got := strings.Join(order, ""); got != "52431" {
		t.Errorf("sort order = %s, want 52431", got)
	}
	if p := Page(es, 1, 2); len(p) != 2 || p[0].Message != "2" {
		t.Errorf("page = %+v", p)
	}
	if p := Page(es, 10, 5); p == nil || len(p) != 0 {
		t.Errorf("page beyond end should be empty non-nil, got %#v", p)
	}
	if got := KeepNewest([]Entry{{TS: 1}, {TS: 3}, {TS: 2}}, 2); len(got) != 2 || got[0].TS != 3 || got[1].TS != 2 {
		t.Errorf("KeepNewest = %+v", got)
	}
	if got := TruncateMessage("héllo wörld", 2); got != "h…" {
		t.Errorf("TruncateMessage = %q", got)
	}
	big := []Entry{{Message: strings.Repeat("x", 100)}, {Message: strings.Repeat("y", 100)}, {Message: strings.Repeat("z", 100)}}
	out, cut := CapOutput(big, 50, 150)
	if !cut || len(out) != 1 {
		t.Errorf("CapOutput len=%d cut=%v", len(out), cut)
	}
}

func TestParsers(t *testing.T) {
	ts, msg, ok := ParseDockerLine("2026-05-01T10:00:00.123456789Z hello world\r")
	if !ok || msg != "hello world" || ts != time.Date(2026, 5, 1, 10, 0, 0, 123000000, time.UTC).UnixMilli() {
		t.Errorf("docker: %d %q %v", ts, msg, ok)
	}
	if _, m, ok := ParseDockerLine("no timestamp here"); ok || m != "no timestamp here" {
		t.Errorf("docker without ts: %q %v", m, ok)
	}

	acc := `203.0.113.9 - - [01/May/2026:10:00:00 +0000] "GET /x HTTP/1.1" 502 150 "-" "curl/8"`
	ts, lv, ok := ParseNginxAccessLine(acc)
	if !ok || lv != LevelError || ts != time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC).UnixMilli() {
		t.Errorf("access: %d %s %v", ts, lv, ok)
	}
	_, lv, _ = ParseNginxAccessLine(strings.Replace(acc, "502", "404", 1))
	if lv != LevelWarn {
		t.Errorf("404 level = %s", lv)
	}
	if _, _, ok := ParseNginxAccessLine("garbage"); ok {
		t.Error("garbage access line should not parse")
	}

	ts, lv, msg, ok = ParseNginxErrorLine(`2026/05/01 10:00:00 [warn] 1#1: *2 upstream response is buffered`, time.UTC)
	if !ok || lv != LevelWarn || !strings.HasPrefix(msg, "[warn] 1#1") || ts != time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC).UnixMilli() {
		t.Errorf("error line: %d %s %q %v", ts, lv, msg, ok)
	}
	_, lv, _, _ = ParseNginxErrorLine(`2026/05/01 10:00:00 [emerg] bind() failed`, time.UTC)
	if lv != LevelError {
		t.Errorf("emerg level = %s", lv)
	}

	rec := `{"__REALTIME_TIMESTAMP":"1777629600123456","PRIORITY":"3","MESSAGE":"Failed to start","SYSLOG_IDENTIFIER":"systemd"}`
	ts, lv, msg, ok = ParseJournalLine(rec)
	if !ok || ts != 1777629600123 || lv != LevelError || msg != "Failed to start" {
		t.Errorf("journal: %d %s %q %v", ts, lv, msg, ok)
	}
	rec = `{"__REALTIME_TIMESTAMP":"1777629600000000","PRIORITY":"6","MESSAGE":"level=error msg=\"db down\""}`
	if _, lv, _, ok = ParseJournalLine(rec); !ok || lv != LevelError {
		t.Errorf("journal info priority with in-text error: %s %v", lv, ok)
	}
	rec = `{"__REALTIME_TIMESTAMP":"1777629600000000","PRIORITY":"6","MESSAGE":[104,105]}`
	if _, _, msg, ok = ParseJournalLine(rec); !ok || msg != "hi" {
		t.Errorf("journal binary message: %q %v", msg, ok)
	}
	for _, bad := range []string{"", "-- No entries --", `{"__REALTIME_TIMESTAMP":"x","MESSAGE":"a"}`, `{"__REALTIME_TIMESTAMP":"1","MESSAGE":null}`} {
		if _, _, _, ok := ParseJournalLine(bad); ok {
			t.Errorf("ParseJournalLine(%q) should fail", bad)
		}
	}
}

type call struct {
	name string
	args []string
}

func fakeService(t *testing.T, calls *[]call, handler func(name string, args []string) ([]byte, error)) *Service {
	t.Helper()
	var mu sync.Mutex
	return &Service{
		GOOS: "linux",
		Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			if calls != nil {
				mu.Lock()
				*calls = append(*calls, call{name, args})
				mu.Unlock()
			}
			return handler(name, args)
		},
		Loc:         time.UTC,
		Now:         func() time.Time { return time.Unix(1777630000, 0) },
		Concurrency: 2,
	}
}

func TestSearchUnsupportedOS(t *testing.T) {
	s := NewService()
	s.GOOS = "windows"
	res := s.Search(context.Background(), Query{Limit: 10})
	if res.Supported || len(res.Items) != 0 || len(res.Notices) != 1 || res.Notices[0].Code != NoticeUnsupportedOS {
		t.Errorf("unexpected result %+v", res)
	}
	if res.Items == nil {
		t.Error("items must be non-nil for JSON")
	}
	src := s.ListSources(context.Background(), ListOptions{})
	if src.Supported || len(src.Sources) != 0 || len(src.Notices) != 1 {
		t.Errorf("unexpected sources %+v", src)
	}
}

func TestSearchMergesSourcesAndFilters(t *testing.T) {
	dir := t.TempDir()
	accessLog := `1.1.1.1 - - [01/May/2026:10:00:05 +0000] "GET / HTTP/1.1" 500 10 "-" "x"` + "\n" +
		`1.1.1.1 - - [01/May/2026:10:00:01 +0000] "GET / HTTP/1.1" 200 10 "-" "x"` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "access.log"), []byte(accessLog), 0o644); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	var calls []call
	svc := fakeService(t, &calls, func(name string, args []string) ([]byte, error) {
		switch name {
		case "docker":
			if args[0] == "logs" {
				return []byte(base.Add(3*time.Second).Format(time.RFC3339Nano) + " level=error msg=\"db down\"\n" +
					base.Add(1*time.Second).Format(time.RFC3339Nano) + " started\n"), nil
			}
		case "journalctl":
			unit := args[len(args)-1]
			for i, a := range args {
				if a == "-u" {
					unit = args[i+1]
				}
			}
			if unit == "panel-agent.service" {
				return []byte(fmt.Sprintf(`{"__REALTIME_TIMESTAMP":"%d","PRIORITY":"4","MESSAGE":"agent warn"}`, base.Add(2*time.Second).UnixMicro()) + "\n"), nil
			}
			return []byte("-- No entries --\n"), nil
		}
		return nil, errors.New("unexpected call")
	})
	svc.Dirs = []LogDir{{Label: "nginx", Path: dir}}

	q := Query{Sources: []string{"agent", "docker:web", "nginx:nginx/access.log"}, Limit: 10}
	res := svc.Search(context.Background(), q)
	if !res.Supported || res.Total != 5 {
		t.Fatalf("total = %d notices=%+v", res.Total, res.Notices)
	}
	var msgs []int64
	for _, e := range res.Items {
		msgs = append(msgs, e.TS)
	}
	for i := 1; i < len(msgs); i++ {
		if msgs[i] > msgs[i-1] {
			t.Errorf("items not newest-first: %v", msgs)
		}
	}
	if res.Items[0].Type != TypeNginx || res.Items[0].Level != LevelError {
		t.Errorf("first item = %+v", res.Items[0])
	}

	// Level + keyword filter and paging.
	q = Query{Sources: q.Sources, MinLevel: LevelWarn, Limit: 2, Offset: 1}
	res = svc.Search(context.Background(), q)
	if res.Total != 3 || len(res.Items) != 2 {
		t.Errorf("min level warn: total=%d items=%d", res.Total, len(res.Items))
	}
	q = Query{Sources: []string{"docker:web", "agent"}, Keyword: "AGENT", Limit: 10}
	res = svc.Search(context.Background(), q)
	if res.Total != 1 || res.Items[0].Name != "panel-agent" {
		t.Errorf("keyword filter: %+v", res.Items)
	}

	// Time window is pushed down to docker / journalctl arguments.
	calls = nil
	q = Query{Sources: []string{"docker:web", "systemd:sshd"}, FromMs: 1777629600000, ToMs: 1777629660000, Limit: 5}
	svc.Search(context.Background(), q)
	joined := ""
	for _, c := range calls {
		joined += c.name + " " + strings.Join(c.args, " ") + "\n"
	}
	for _, want := range []string{"--since 1777629600", "--until 1777629661", "--since 2026-05-01 10:00:00 UTC", "-u sshd.service"} {
		if !strings.Contains(joined, want) {
			t.Errorf("calls missing %q:\n%s", want, joined)
		}
	}
}

func TestSearchNoShellAndRestrictions(t *testing.T) {
	var calls []call
	svc := fakeService(t, &calls, func(name string, args []string) ([]byte, error) {
		return []byte(""), nil
	})
	// Source validation happens in ParseQuery; Search additionally enforces role restrictions.
	res := svc.Search(context.Background(), Query{Sources: []string{"agent", "systemd:panel-server.service", "docker:db"}, ExcludeSensitive: true, Limit: 5})
	restricted := 0
	for _, n := range res.Notices {
		if n.Code == NoticeRestricted {
			restricted++
		}
	}
	if restricted != 2 {
		t.Errorf("expected 2 restricted notices, got %d (%+v)", restricted, res.Notices)
	}
	for _, c := range calls {
		if c.name != "docker" {
			t.Errorf("unexpected command %s %v", c.name, c.args)
		}
		if c.name == "docker" && c.args[len(c.args)-1] != "db" {
			t.Errorf("docker target = %v", c.args)
		}
	}

	calls = nil
	res = svc.Search(context.Background(), Query{Sources: []string{"systemd:sshd", "docker:web", "docker:db"}, ContainerScope: []string{"db"}, Limit: 5})
	if len(calls) != 1 || calls[0].args[len(calls[0].args)-1] != "db" {
		t.Errorf("container scope should only read db, calls=%+v", calls)
	}
}

func TestSearchDefaultTargetsAndMissingBinaries(t *testing.T) {
	svc := fakeService(t, nil, func(name string, args []string) ([]byte, error) {
		switch name {
		case "docker":
			if args[0] == "ps" {
				return []byte("web|running|nginx:1\nold|exited|busybox\n"), nil
			}
			return []byte("2026-05-01T10:00:00Z hello\n"), nil
		case "systemctl":
			return []byte("ssh.service loaded active running OpenBSD Secure Shell server\n" +
				"foo.service loaded active running Foo\n" +
				"panel-agent.service loaded active running Agent\n" +
				"docker.service loaded failed failed Docker\n"), nil
		case "journalctl":
			return nil, &exec.Error{Name: "journalctl", Err: exec.ErrNotFound}
		}
		return nil, errors.New("unexpected")
	})
	svc.Dirs = nil

	list := svc.ListSources(context.Background(), ListOptions{})
	var ids []string
	for _, s := range list.Sources {
		ids = append(ids, fmt.Sprintf("%s:%v", s.ID, s.Default))
	}
	want := "agent:true,docker:old:false,docker:web:true,systemd:docker.service:true,systemd:foo.service:false,systemd:ssh.service:true"
	if strings.Join(ids, ",") != want {
		t.Errorf("sources = %s\nwant      %s", strings.Join(ids, ","), want)
	}
	// Sensitive filtering.
	list = svc.ListSources(context.Background(), ListOptions{ExcludeSensitive: true})
	for _, s := range list.Sources {
		if s.Type == TypeAgent {
			t.Error("agent must be hidden for restricted roles")
		}
	}
	// Container scope hides everything but allowed containers.
	list = svc.ListSources(context.Background(), ListOptions{ContainerScope: []string{"web"}})
	if len(list.Sources) != 1 || list.Sources[0].ID != "docker:web" {
		t.Errorf("scoped sources = %+v", list.Sources)
	}

	res := svc.Search(context.Background(), Query{Types: []string{TypeSystemd}, Limit: 5})
	missing := 0
	for _, n := range res.Notices {
		if n.Code == NoticeJournalMissing {
			missing++
		}
	}
	if missing == 0 || len(res.Items) != 0 {
		t.Errorf("expected journalctl_missing notice, got %+v", res.Notices)
	}
	if len(res.Queried) != 2 { // ssh + docker (foo is not a core unit)
		t.Errorf("queried = %v", res.Queried)
	}

	res = svc.Search(context.Background(), Query{Types: []string{TypeDocker}, Limit: 5})
	if len(res.Queried) != 1 || res.Queried[0] != "docker:web" || len(res.Items) != 1 {
		t.Errorf("default docker targets = %v items=%d", res.Queried, len(res.Items))
	}
}

func TestNginxPathResolutionRejectsEscapes(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret.log"), []byte("secret\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "ok.log"), []byte("x\n"), 0o644)
	svc := &Service{GOOS: "linux", Dirs: []LogDir{{Label: "nginx", Path: dir}}}
	if _, ok := svc.resolveNginxPath("nginx/ok.log"); !ok {
		t.Error("expected regular file to resolve")
	}
	for _, name := range []string{"nginx/../secret.log", "other/ok.log", "nginx/missing.log", "nginx/sub/ok.log", "nginx"} {
		if _, ok := svc.resolveNginxPath(name); ok {
			t.Errorf("%q must not resolve", name)
		}
	}
	// Symlinks are never followed.
	if err := os.Symlink(filepath.Join(outside, "secret.log"), filepath.Join(dir, "link.log")); err == nil {
		if _, ok := svc.resolveNginxPath("nginx/link.log"); ok {
			t.Error("symlink must not resolve")
		}
	}
}
