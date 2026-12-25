package logs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Runner executes an external command (no shell) and returns its combined output.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// LogDir is a directory that may contain Nginx/OpenResty *.log files.
type LogDir struct {
	Label string
	Path  string
}

const (
	maxScanLines    = 5000
	maxPerSource    = 2000
	maxTailBytes    = 4 << 20
	maxCmdOutput    = 16 << 20
	maxDefaultDocks = 20
	maxFiles        = 200
	maxUnits        = 400
	sourceTimeout   = 8 * time.Second
)

var agentUnits = []string{"panel-agent.service", "panel-server.service"}

var coreUnits = map[string]bool{
	"ssh.service": true, "sshd.service": true, "docker.service": true, "containerd.service": true,
	"nginx.service": true, "openresty.service": true, "nftables.service": true, "ufw.service": true,
	"firewalld.service": true, "cron.service": true, "postgresql.service": true, "mariadb.service": true,
	"mysql.service": true, "redis-server.service": true, "wg-quick@wg0.service": true,
	"panel-iperf3.service": true, "panel-acme-renew.service": true,
}

// Service reads logs from the local host.
type Service struct {
	GOOS string
	Run  Runner
	Dirs []LogDir
	Loc  *time.Location
	Now  func() time.Time
	// Concurrency bounds parallel source reads.
	Concurrency int
}

// NewService returns a Service wired to the real host.
func NewService() *Service {
	return &Service{
		GOOS: runtime.GOOS,
		Run:  defaultRun,
		Dirs: []LogDir{
			{Label: "nginx", Path: "/var/log/nginx"},
			{Label: "openresty", Path: "/usr/local/openresty/nginx/logs"},
			{Label: "sites", Path: "/var/log/panel-sites"},
		},
		Loc:         time.Local,
		Now:         time.Now,
		Concurrency: 6,
	}
}

type limitedBuffer struct {
	buf   bytes.Buffer
	max   int
	extra bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room > 0 {
		if len(p) > room {
			b.buf.Write(p[:room])
			b.extra = true
		} else {
			b.buf.Write(p)
		}
	} else if len(p) > 0 {
		b.extra = true
	}
	return len(p), nil
}

func defaultRun(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out := &limitedBuffer{max: maxCmdOutput}
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	return out.buf.Bytes(), err
}

func (s *Service) loc() *time.Location {
	if s.Loc != nil {
		return s.Loc
	}
	return time.Local
}

func unsupportedNotice() Notice {
	return Notice{Code: NoticeUnsupportedOS, Message: "log center is only available on Linux nodes"}
}

func isMissingBinary(err error) bool {
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist)
}

func isSensitiveSource(typ, name string) bool {
	if typ == TypeAgent {
		return true
	}
	return typ == TypeSystemd && strings.HasPrefix(strings.ToLower(name), "panel-")
}

func scopeAllows(scope []string, name string) bool {
	if len(scope) == 0 {
		return true
	}
	for _, s := range scope {
		if s == "*" || strings.EqualFold(s, name) {
			return true
		}
	}
	return false
}

func typeWanted(types []string, t string) bool {
	if len(types) == 0 {
		return true
	}
	for _, x := range types {
		if x == t {
			return true
		}
	}
	return false
}

// ListOptions restricts which sources are exposed.
type ListOptions struct {
	ExcludeSensitive bool
	ContainerScope   []string
}

// ListSources enumerates the selectable log sources of this host.
func (s *Service) ListSources(ctx context.Context, opt ListOptions) SourcesResult {
	res := SourcesResult{Sources: []Source{}, Notices: []Notice{}}
	if s.GOOS != "linux" {
		res.Notices = append(res.Notices, unsupportedNotice())
		return res
	}
	res.Supported = true
	restrictedToDocker := len(opt.ContainerScope) > 0

	if !restrictedToDocker && !opt.ExcludeSensitive {
		res.Sources = append(res.Sources, Source{ID: TypeAgent, Type: TypeAgent, Name: "panel-agent", Detail: "Panel Agent / Server", Default: true})
	}

	dock, dn := s.listDocker(ctx, opt.ContainerScope)
	res.Sources = append(res.Sources, dock...)
	if dn != nil {
		res.Notices = append(res.Notices, *dn)
	}
	if !restrictedToDocker {
		units, un := s.listSystemd(ctx, opt.ExcludeSensitive)
		res.Sources = append(res.Sources, units...)
		if un != nil {
			res.Notices = append(res.Notices, *un)
		}
		res.Sources = append(res.Sources, s.listNginx()...)
	}
	order := map[string]int{TypeAgent: 0, TypeDocker: 1, TypeSystemd: 2, TypeNginx: 3}
	sort.SliceStable(res.Sources, func(i, j int) bool {
		a, b := res.Sources[i], res.Sources[j]
		if a.Type != b.Type {
			return order[a.Type] < order[b.Type]
		}
		return a.Name < b.Name
	})
	return res
}

func (s *Service) listDocker(ctx context.Context, scope []string) ([]Source, *Notice) {
	out, err := s.Run(ctx, "docker", "ps", "-a", "--format", "{{.Names}}|{{.State}}|{{.Image}}")
	if err != nil {
		if isMissingBinary(err) {
			return nil, &Notice{Code: NoticeDockerUnavailable, Message: "docker is not installed on this node"}
		}
		return nil, &Notice{Code: NoticeDockerUnavailable, Message: "docker is unavailable: " + shortErr(err, out)}
	}
	var list []Source
	for _, ln := range strings.Split(string(out), "\n") {
		parts := strings.SplitN(strings.TrimSpace(ln), "|", 3)
		if len(parts) < 2 {
			continue
		}
		name, _, _ := strings.Cut(parts[0], ",")
		name = strings.TrimPrefix(strings.TrimSpace(name), "/")
		if !reContainerName.MatchString(name) || !scopeAllows(scope, name) {
			continue
		}
		src := Source{ID: TypeDocker + ":" + name, Type: TypeDocker, Name: name, State: strings.ToLower(parts[1])}
		if len(parts) == 3 {
			src.Detail = parts[2]
		}
		list = append(list, src)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	n := 0
	for i := range list {
		if list[i].State == "running" && n < maxDefaultDocks {
			list[i].Default = true
			n++
		}
	}
	return list, nil
}

func (s *Service) listSystemd(ctx context.Context, excludeSensitive bool) ([]Source, *Notice) {
	out, err := s.Run(ctx, "systemctl", "list-units", "--type=service", "--all", "--no-pager", "--no-legend", "--plain")
	if err != nil && len(out) == 0 {
		if isMissingBinary(err) {
			return nil, &Notice{Code: NoticeJournalMissing, Message: "systemd is not available on this node"}
		}
		return nil, &Notice{Code: NoticeSourceError, Message: "systemctl failed: " + shortErr(err, out)}
	}
	var list []Source
	for _, ln := range strings.Split(string(out), "\n") {
		f := strings.Fields(ln)
		if len(f) > 0 && (f[0] == "●" || f[0] == "*") {
			f = f[1:]
		}
		if len(f) < 4 || !strings.HasSuffix(f[0], ".service") {
			continue
		}
		name, load, active := f[0], f[1], f[2]
		if _, verr := NormalizeUnit(name); verr != nil {
			continue
		}
		if name == agentUnits[0] || name == agentUnits[1] {
			continue // exposed through the dedicated "agent" source
		}
		if excludeSensitive && strings.HasPrefix(strings.ToLower(name), "panel-") {
			continue
		}
		core := coreUnits[name] || strings.HasPrefix(name, "panel-")
		live := active == "active" || active == "failed" || active == "activating" || active == "reloading"
		if load != "loaded" || (!live && !core) {
			continue
		}
		desc := ""
		if len(f) > 4 {
			desc = strings.Join(f[4:], " ")
		}
		list = append(list, Source{
			ID: TypeSystemd + ":" + name, Type: TypeSystemd, Name: name, Detail: desc, State: active,
			Default: core && (active == "active" || active == "failed"),
		})
		if len(list) >= maxUnits {
			break
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

func (s *Service) listNginx() []Source {
	var list []Source
	for _, d := range s.Dirs {
		entries, err := os.ReadDir(d.Path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".log") {
				continue
			}
			id := TypeNginx + ":" + d.Label + "/" + e.Name()
			if _, _, perr := ParseSourceID(id); perr != nil {
				continue
			}
			info, ierr := e.Info()
			if ierr != nil {
				continue
			}
			list = append(list, Source{ID: id, Type: TypeNginx, Name: e.Name(), Detail: d.Path, Size: info.Size(), Default: info.Size() > 0})
			if len(list) >= maxFiles {
				return list
			}
		}
	}
	return list
}

func shortErr(err error, out []byte) string {
	msg := strings.TrimSpace(string(out))
	if msg == "" {
		msg = err.Error()
	}
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	return msg
}

// target is one resolved source to read.
type target struct {
	id, typ, name string
}

func (s *Service) resolveTargets(ctx context.Context, q Query) ([]target, []Notice) {
	var notices []Notice
	var targets []target
	restrictedToDocker := len(q.ContainerScope) > 0

	if len(q.Sources) > 0 {
		for _, id := range q.Sources {
			typ, name, err := ParseSourceID(id)
			if err != nil {
				notices = append(notices, Notice{Code: NoticeSourceError, Source: id, Message: err.Error()})
				continue
			}
			if (restrictedToDocker && (typ != TypeDocker || !scopeAllows(q.ContainerScope, name))) ||
				(q.ExcludeSensitive && isSensitiveSource(typ, name)) {
				notices = append(notices, Notice{Code: NoticeRestricted, Source: id, Message: "source is not permitted for your role"})
				continue
			}
			targets = append(targets, target{id: id, typ: typ, name: name})
		}
		return targets, notices
	}

	list := s.ListSources(ctx, ListOptions{ExcludeSensitive: q.ExcludeSensitive, ContainerScope: q.ContainerScope})
	notices = append(notices, list.Notices...)
	for _, src := range list.Sources {
		if !src.Default || !typeWanted(q.Types, src.Type) {
			continue
		}
		typ, name, err := ParseSourceID(src.ID)
		if err != nil {
			continue
		}
		targets = append(targets, target{id: src.ID, typ: typ, name: name})
	}
	return targets, notices
}

type collected struct {
	entries   []Entry
	truncated bool
	notice    *Notice
}

// Search reads every selected source, filters, merges newest-first and pages the result.
func (s *Service) Search(ctx context.Context, q Query) Result {
	res := Result{Items: []Entry{}, Queried: []string{}, Notices: []Notice{}, Limit: q.Limit, Offset: q.Offset}
	if s.GOOS != "linux" {
		res.Notices = append(res.Notices, unsupportedNotice())
		return res
	}
	res.Supported = true
	if q.Limit <= 0 {
		res.Limit = DefaultLimit
	}

	targets, notices := s.resolveTargets(ctx, q)
	res.Notices = append(res.Notices, notices...)
	filter := NewFilter(q)

	conc := s.Concurrency
	if conc <= 0 {
		conc = 4
	}
	sem := make(chan struct{}, conc)
	results := make([]collected, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(i int, t target) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			cctx, cancel := context.WithTimeout(ctx, sourceTimeout)
			defer cancel()
			results[i] = s.collect(cctx, t, q, filter)
		}(i, t)
	}
	wg.Wait()

	var all []Entry
	for i, c := range results {
		res.Queried = append(res.Queried, targets[i].id)
		if c.notice != nil {
			res.Notices = append(res.Notices, *c.notice)
		}
		if c.truncated {
			res.Truncated = true
		}
		all = append(all, c.entries...)
	}
	SortEntries(all)
	res.Total = len(all)
	page := Page(all, q.Offset, res.Limit)
	capped, cut := CapOutput(page, MaxMessageBytes, MaxOutputBytes)
	res.Items = capped
	if cut {
		res.Truncated = true
	}
	if res.Truncated {
		res.Notices = append(res.Notices, FormatTruncatedNotice())
	}
	return res
}

func (s *Service) collect(ctx context.Context, t target, q Query, f *Filter) collected {
	var c collected
	switch t.typ {
	case TypeAgent:
		for _, u := range agentUnits {
			sub := s.collectJournal(ctx, u, q, f, TypeAgent, TypeAgent, strings.TrimSuffix(u, ".service"))
			c.entries = append(c.entries, sub.entries...)
			c.truncated = c.truncated || sub.truncated
			if sub.notice != nil && sub.notice.Code == NoticeJournalMissing {
				c.notice = sub.notice
				break
			}
		}
	case TypeSystemd:
		c = s.collectJournal(ctx, t.name, q, f, t.id, TypeSystemd, t.name)
	case TypeDocker:
		c = s.collectDocker(ctx, t, q, f)
	case TypeNginx:
		c = s.collectNginx(t, f)
	}
	c.entries = KeepNewest(c.entries, maxPerSource)
	return c
}

func journalTime(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01-02 15:04:05") + " UTC"
}

func (s *Service) collectJournal(ctx context.Context, unit string, q Query, f *Filter, srcID, typ, name string) collected {
	args := []string{"--no-pager", "-o", "json", "-r", "-n", strconv.Itoa(maxScanLines), "-u", unit}
	if q.FromMs > 0 {
		args = append(args, "--since", journalTime(q.FromMs))
	}
	if q.ToMs > 0 {
		args = append(args, "--until", journalTime(q.ToMs))
	}
	out, err := s.Run(ctx, "journalctl", args...)
	var c collected
	if err != nil && len(out) == 0 {
		if isMissingBinary(err) {
			c.notice = &Notice{Code: NoticeJournalMissing, Source: srcID, Message: "journalctl is not available on this node"}
		} else {
			c.notice = &Notice{Code: NoticeSourceError, Source: srcID, Message: "journalctl failed: " + shortErr(err, out)}
		}
		return c
	}
	scanned := 0
	for _, ln := range strings.Split(string(out), "\n") {
		ts, lv, msg, ok := ParseJournalLine(ln)
		if !ok {
			continue
		}
		scanned++
		e := Entry{TS: ts, Level: lv, Source: srcID, Type: typ, Name: name, Message: msg}
		if f.Match(e) {
			c.entries = append(c.entries, e)
		}
	}
	c.truncated = scanned >= maxScanLines
	return c
}

func (s *Service) collectDocker(ctx context.Context, t target, q Query, f *Filter) collected {
	args := []string{"logs", "--timestamps", "--tail", strconv.Itoa(maxScanLines)}
	if q.FromMs > 0 {
		args = append(args, "--since", strconv.FormatInt(q.FromMs/1000, 10))
	}
	if q.ToMs > 0 {
		args = append(args, "--until", strconv.FormatInt(q.ToMs/1000+1, 10))
	}
	args = append(args, t.name)
	out, err := s.Run(ctx, "docker", args...)
	var c collected
	if err != nil && len(out) == 0 {
		if isMissingBinary(err) {
			c.notice = &Notice{Code: NoticeDockerUnavailable, Source: t.id, Message: "docker is not installed on this node"}
		} else {
			c.notice = &Notice{Code: NoticeSourceError, Source: t.id, Message: "docker logs failed: " + shortErr(err, out)}
		}
		return c
	}
	scanned := 0
	var lastTS int64
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		scanned++
		ts, msg, ok := ParseDockerLine(ln)
		if !ok {
			ts = lastTS
		}
		lastTS = ts
		lv := DetectLevel(msg)
		if lv == "" {
			lv = LevelInfo
		}
		e := Entry{TS: ts, Level: lv, Source: t.id, Type: TypeDocker, Name: t.name, Message: msg}
		if f.Match(e) {
			c.entries = append(c.entries, e)
		}
	}
	c.truncated = scanned >= maxScanLines
	return c
}

func (s *Service) resolveNginxPath(name string) (string, bool) {
	label, file, ok := strings.Cut(name, "/")
	if !ok {
		return "", false
	}
	for _, d := range s.Dirs {
		if d.Label != label {
			continue
		}
		p := filepath.Join(d.Path, file)
		if filepath.Dir(p) != filepath.Clean(d.Path) {
			return "", false
		}
		fi, err := os.Lstat(p)
		if err != nil || !fi.Mode().IsRegular() {
			return "", false
		}
		return p, true
	}
	return "", false
}

func readTail(path string, maxBytes int64) (data []byte, partial bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if fi.Size() > maxBytes {
		if _, err = f.Seek(fi.Size()-maxBytes, io.SeekStart); err != nil {
			return nil, false, err
		}
		partial = true
	}
	data, err = io.ReadAll(io.LimitReader(f, maxBytes))
	return data, partial, err
}

func (s *Service) collectNginx(t target, f *Filter) collected {
	var c collected
	path, ok := s.resolveNginxPath(t.name)
	if !ok {
		c.notice = &Notice{Code: NoticeSourceNotFound, Source: t.id, Message: "log file not found"}
		return c
	}
	data, partial, err := readTail(path, maxTailBytes)
	if err != nil {
		c.notice = &Notice{Code: NoticeSourceError, Source: t.id, Message: "read failed: " + err.Error()}
		return c
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if partial && len(lines) > 0 {
		lines = lines[1:] // first line is cut in the middle
	}
	var fallback int64
	if fi, serr := os.Stat(path); serr == nil {
		fallback = fi.ModTime().UnixMilli()
	}
	isError := strings.Contains(strings.ToLower(filepath.Base(path)), "error")
	if len(lines) > maxScanLines {
		lines = lines[len(lines)-maxScanLines:]
		partial = true
	}
	last := fallback
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		var (
			ts  int64
			lv  string
			msg = ln
			ok  bool
		)
		if isError {
			ts, lv, msg, ok = ParseNginxErrorLine(ln, s.loc())
		} else {
			ts, lv, ok = ParseNginxAccessLine(ln)
		}
		if !ok {
			ts = last
			if lv == "" || !isError {
				lv = LevelInfo
			}
			if d := DetectLevel(ln); d != "" {
				lv = d
			}
		}
		last = ts
		e := Entry{TS: ts, Level: lv, Source: t.id, Type: TypeNginx, Name: t.name, Message: msg}
		if f.Match(e) {
			c.entries = append(c.entries, e)
		}
	}
	c.truncated = partial
	return c
}

// FormatTruncatedNotice builds the standard notice used when history may be incomplete.
func FormatTruncatedNotice() Notice {
	return Notice{Code: NoticeTruncated, Message: fmt.Sprintf("only the newest %d lines per source are scanned", maxScanLines)}
}
