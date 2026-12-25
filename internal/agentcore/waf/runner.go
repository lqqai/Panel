package waf

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Runner executes an external program. Arguments are always passed as an argv slice (never through a shell).
type Runner interface {
	LookPath(name string) (string, error)
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type execRunner struct{}

// DefaultRunner runs real host commands; on non-Linux hosts every binary is reported as missing.
func DefaultRunner() Runner { return execRunner{} }

func (execRunner) LookPath(name string) (string, error) {
	if !hostSupported {
		return "", exec.ErrNotFound
	}
	return exec.LookPath(name)
}

func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if !hostSupported {
		return nil, exec.ErrNotFound
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 400 {
			msg = msg[:400]
		}
		if msg != "" {
			return out, fmt.Errorf("%w: %s", err, msg)
		}
	}
	return out, err
}

// ErrNotInstalled is returned by ban actions when the engine binary is missing.
var ErrNotInstalled = errors.New("engine is not installed")
