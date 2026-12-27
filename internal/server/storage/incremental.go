package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// IncrementalEngineStatus reports availability of restic / kopia binaries.
type IncrementalEngineStatus struct {
	Engine    string `json:"engine"` // restic | kopia
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
}

// IncrementalSnapshot summarizes a single deduplicated snapshot.
type IncrementalSnapshot struct {
	ID       string   `json:"id"`
	Time     string   `json:"time"`
	Hostname string   `json:"hostname,omitempty"`
	Paths    []string `json:"paths,omitempty"`
	Tags     []string `json:"tags,omitempty"`
}

// CmdRunner allows tests to inject command execution without external binaries.
type CmdRunner func(ctx context.Context, env []string, name string, args ...string) ([]byte, error)

func defaultIncrementalRunner(ctx context.Context, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	return cmd.CombinedOutput()
}

var incRunner CmdRunner = defaultIncrementalRunner

// DetectIncrementalEngines checks whether restic and kopia are installed.
func DetectIncrementalEngines(ctx context.Context) []IncrementalEngineStatus {
	out := make([]IncrementalEngineStatus, 0, 2)
	for _, eng := range []string{"restic", "kopia"} {
		st := IncrementalEngineStatus{Engine: eng}
		if _, err := exec.LookPath(eng); err == nil {
			st.Installed = true
			if b, verr := incRunner(ctx, nil, eng, "version"); verr == nil {
				lines := strings.Split(strings.TrimSpace(string(b)), "\n")
				if len(lines) > 0 {
					st.Version = strings.TrimSpace(lines[0])
				}
			}
		}
		out = append(out, st)
	}
	return out
}

func validateIncEngine(engine string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(engine))
	if e != "restic" && e != "kopia" {
		return "", fmt.Errorf("unsupported incremental engine %q (expected restic|kopia)", engine)
	}
	return e, nil
}

func validateRepoURI(uri string) error {
	u := strings.TrimSpace(uri)
	if u == "" || strings.ContainsAny(u, ";|&$`\r\n") {
		return errors.New("invalid repository URI")
	}
	return nil
}

func buildIncEnv(engine, password string, extra map[string]string) []string {
	var env []string
	if password != "" {
		if engine == "restic" {
			env = append(env, "RESTIC_PASSWORD="+password)
		} else {
			env = append(env, "KOPIA_PASSWORD="+password)
		}
	}
	for k, v := range extra {
		k = strings.TrimSpace(k)
		if k != "" && !strings.ContainsAny(k, "=\r\n") {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// InitIncrementalRepo initializes a restic or kopia repository.
func InitIncrementalRepo(ctx context.Context, engine, repoURI, password string, extraEnv map[string]string) (string, error) {
	eng, err := validateIncEngine(engine)
	if err != nil {
		return "", err
	}
	if err := validateRepoURI(repoURI); err != nil {
		return "", err
	}
	env := buildIncEnv(eng, password, extraEnv)
	var b []byte
	if eng == "restic" {
		b, err = incRunner(ctx, env, "restic", "-r", repoURI, "init")
	} else {
		b, err = incRunner(ctx, env, "kopia", "repository", "create", "filesystem", "--path", repoURI)
	}
	return string(b), err
}

// SnapshotIncremental creates a deduplicated incremental snapshot for paths.
func SnapshotIncremental(ctx context.Context, engine, repoURI, password string, extraEnv map[string]string, paths []string, tags []string) (string, error) {
	eng, err := validateIncEngine(engine)
	if err != nil {
		return "", err
	}
	if err := validateRepoURI(repoURI); err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", errors.New("at least one backup path is required")
	}
	for _, p := range paths {
		if strings.TrimSpace(p) == "" || strings.HasPrefix(p, "-") {
			return "", fmt.Errorf("invalid path %q", p)
		}
	}
	env := buildIncEnv(eng, password, extraEnv)
	var args []string
	if eng == "restic" {
		args = []string{"-r", repoURI, "backup", "--json"}
		for _, tg := range tags {
			if t := strings.TrimSpace(tg); t != "" {
				args = append(args, "--tag", t)
			}
		}
		args = append(args, paths...)
	} else {
		args = []string{"snapshot", "create"}
		for _, tg := range tags {
			if t := strings.TrimSpace(tg); t != "" {
				args = append(args, "--tags", t)
			}
		}
		args = append(args, paths...)
	}
	b, err := incRunner(ctx, env, eng, args...)
	return string(b), err
}

// ListIncrementalSnapshots lists snapshots inside the repository.
func ListIncrementalSnapshots(ctx context.Context, engine, repoURI, password string, extraEnv map[string]string) ([]IncrementalSnapshot, error) {
	eng, err := validateIncEngine(engine)
	if err != nil {
		return nil, err
	}
	if err := validateRepoURI(repoURI); err != nil {
		return nil, err
	}
	env := buildIncEnv(eng, password, extraEnv)
	var b []byte
	if eng == "restic" {
		b, err = incRunner(ctx, env, "restic", "-r", repoURI, "snapshots", "--json")
		if err != nil {
			return nil, fmt.Errorf("restic snapshots: %w (%s)", err, string(b))
		}
		var raw []struct {
			ShortID  string   `json:"short_id"`
			ID       string   `json:"id"`
			Time     string   `json:"time"`
			Hostname string   `json:"hostname"`
			Paths    []string `json:"paths"`
			Tags     []string `json:"tags"`
		}
		if err := json.Unmarshal(b, &raw); err != nil {
			return []IncrementalSnapshot{}, nil
		}
		out := make([]IncrementalSnapshot, 0, len(raw))
		for _, r := range raw {
			id := r.ShortID
			if id == "" {
				id = r.ID
			}
			out = append(out, IncrementalSnapshot{ID: id, Time: r.Time, Hostname: r.Hostname, Paths: r.Paths, Tags: r.Tags})
		}
		return out, nil
	}
	b, err = incRunner(ctx, env, "kopia", "snapshot", "list", "--json")
	if err != nil {
		return nil, fmt.Errorf("kopia snapshot list: %w (%s)", err, string(b))
	}
	var raw []struct {
		ID        string `json:"id"`
		StartTime string `json:"startTime"`
		Source    struct {
			Host string `json:"host"`
			Path string `json:"path"`
		} `json:"source"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return []IncrementalSnapshot{}, nil
	}
	out := make([]IncrementalSnapshot, 0, len(raw))
	for _, r := range raw {
		out = append(out, IncrementalSnapshot{ID: r.ID, Time: r.StartTime, Hostname: r.Source.Host, Paths: []string{r.Source.Path}})
	}
	return out, nil
}

// RestoreIncremental restores a snapshot ID to targetDir.
func RestoreIncremental(ctx context.Context, engine, repoURI, password string, extraEnv map[string]string, snapshotID, targetDir string) (string, error) {
	eng, err := validateIncEngine(engine)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(snapshotID) == "" || strings.TrimSpace(targetDir) == "" || strings.TrimSpace(targetDir) == "/" {
		return "", errors.New("valid snapshot_id and non-root target_dir required")
	}
	env := buildIncEnv(eng, password, extraEnv)
	var b []byte
	if eng == "restic" {
		b, err = incRunner(ctx, env, "restic", "-r", repoURI, "restore", snapshotID, "--target", targetDir)
	} else {
		b, err = incRunner(ctx, env, "kopia", "snapshot", "restore", snapshotID, targetDir)
	}
	return string(b), err
}

// CheckIncremental verifies repository integrity.
func CheckIncremental(ctx context.Context, engine, repoURI, password string, extraEnv map[string]string) (string, error) {
	eng, err := validateIncEngine(engine)
	if err != nil {
		return "", err
	}
	env := buildIncEnv(eng, password, extraEnv)
	var b []byte
	if eng == "restic" {
		b, err = incRunner(ctx, env, "restic", "-r", repoURI, "check")
	} else {
		b, err = incRunner(ctx, env, "kopia", "snapshot", "verify")
	}
	return string(b), err
}

// PruneIncremental applies retention pruning.
func PruneIncremental(ctx context.Context, engine, repoURI, password string, extraEnv map[string]string, keepLast, keepDaily, keepWeekly int) (string, error) {
	eng, err := validateIncEngine(engine)
	if err != nil {
		return "", err
	}
	if keepLast <= 0 {
		keepLast = 7
	}
	env := buildIncEnv(eng, password, extraEnv)
	var b []byte
	if eng == "restic" {
		args := []string{"-r", repoURI, "forget", "--prune", "--keep-last", fmt.Sprintf("%d", keepLast)}
		if keepDaily > 0 {
			args = append(args, "--keep-daily", fmt.Sprintf("%d", keepDaily))
		}
		if keepWeekly > 0 {
			args = append(args, "--keep-weekly", fmt.Sprintf("%d", keepWeekly))
		}
		b, err = incRunner(ctx, env, "restic", args...)
	} else {
		b, err = incRunner(ctx, env, "kopia", "policy", "set", "--global", "--keep-latest", fmt.Sprintf("%d", keepLast))
	}
	return string(b), err
}
