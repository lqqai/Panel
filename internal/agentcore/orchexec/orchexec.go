// Package orchexec is the tiny, shared "exec with argument array" helper used by the
// Podman / Docker Swarm / K3s execution kernels. It never goes through a shell: every
// command is an executable name plus an argv slice, with a hard timeout and an output cap.
package orchexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// ErrNotInstalled is returned (wrapped) when the executable cannot be found in PATH.
var ErrNotInstalled = errors.New("command not installed")

const (
	defaultTimeout   = 30 * time.Second
	defaultMaxOutput = 8 << 20
)

// Spec describes one command invocation.
type Spec struct {
	Name      string
	Args      []string
	Stdin     []byte        // optional stdin payload
	Env       []string      // extra KEY=VALUE entries appended to the process environment
	Timeout   time.Duration // default 30s
	MaxOutput int           // per-stream cap in bytes, default 8 MiB
	Combine   bool          // merge stderr into stdout (keeps interleaving, e.g. for logs)
}

// Result holds captured output of a finished command.
type Result struct {
	Stdout    []byte
	Stderr    []byte
	ExitCode  int
	Truncated bool
}

// Runner abstracts command execution so parsers/builders can be tested with fixtures.
type Runner func(ctx context.Context, spec Spec) (Result, error)

// CmdError is a failed command; Error() prefers the command's own stderr text.
type CmdError struct {
	Name     string
	Args     []string
	ExitCode int
	Output   string
	Err      error
}

func (e *CmdError) Error() string {
	msg := strings.TrimSpace(e.Output)
	if msg == "" && e.Err != nil {
		msg = e.Err.Error()
	}
	if msg == "" {
		msg = fmt.Sprintf("%s exited with code %d", e.Name, e.ExitCode)
	}
	return msg
}

func (e *CmdError) Unwrap() error { return e.Err }

type capBuf struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (c *capBuf) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	remain := c.max - c.buf.Len()
	switch {
	case remain <= 0:
		c.truncated = true
	case len(p) > remain:
		c.buf.Write(p[:remain])
		c.truncated = true
	default:
		c.buf.Write(p)
	}
	return len(p), nil
}

func (c *capBuf) bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.buf.Bytes()...)
}

// Exec is the production Runner.
func Exec(ctx context.Context, spec Spec) (Result, error) {
	timeout := spec.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxOut := spec.MaxOutput
	if maxOut <= 0 {
		maxOut = defaultMaxOutput
	}
	path, err := exec.LookPath(spec.Name)
	if err != nil {
		return Result{ExitCode: -1}, fmt.Errorf("%w: %s", ErrNotInstalled, spec.Name)
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, path, spec.Args...)
	cmd.WaitDelay = 3 * time.Second
	if len(spec.Env) > 0 {
		cmd.Env = append(os.Environ(), spec.Env...)
	}
	if spec.Stdin != nil {
		cmd.Stdin = bytes.NewReader(spec.Stdin)
	}
	out := &capBuf{max: maxOut}
	errBuf := out
	if !spec.Combine {
		errBuf = &capBuf{max: maxOut}
	}
	cmd.Stdout = out
	cmd.Stderr = errBuf
	runErr := cmd.Run()
	res := Result{Stdout: out.bytes(), Truncated: out.truncated}
	if !spec.Combine {
		res.Stderr = errBuf.bytes()
		res.Truncated = res.Truncated || errBuf.truncated
	}
	if runErr == nil {
		return res, nil
	}
	if errors.Is(cctx.Err(), context.DeadlineExceeded) {
		res.ExitCode = -1
		return res, &CmdError{Name: spec.Name, Args: spec.Args, ExitCode: -1, Err: fmt.Errorf("command timed out after %s", timeout)}
	}
	var ee *exec.ExitError
	if errors.As(runErr, &ee) {
		res.ExitCode = ee.ExitCode()
	} else {
		res.ExitCode = -1
	}
	text := string(res.Stderr)
	if strings.TrimSpace(text) == "" {
		text = string(res.Stdout)
	}
	return res, &CmdError{Name: spec.Name, Args: spec.Args, ExitCode: res.ExitCode, Output: text, Err: runErr}
}

// IsNotInstalled reports whether err means the executable is missing.
func IsNotInstalled(err error) bool { return errors.Is(err, ErrNotInstalled) }

// SplitJSONLines splits `--format '{{json .}}'` style output into non-empty lines.
func SplitJSONLines(b []byte) [][]byte {
	var out [][]byte
	for _, ln := range bytes.Split(b, []byte("\n")) {
		ln = bytes.TrimSpace(ln)
		if len(ln) > 0 {
			out = append(out, ln)
		}
	}
	return out
}
