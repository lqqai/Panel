package logs

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Tail streams new log lines for a single source until ctx is cancelled.
// It uses no shell interpolation and gracefully emits a notice on non-Linux hosts.
func (s *Service) Tail(ctx context.Context, sourceType, source string, emit func(Entry)) error {
	if runtime.GOOS != "linux" {
		emit(Entry{TS: time.Now().UnixMilli(), Type: sourceType, Source: source, Level: "info", Message: "[mock] live log tail is only available on Linux nodes"})
		<-ctx.Done()
		return nil
	}
	var cmd *exec.Cmd
	switch strings.ToLower(strings.TrimSpace(sourceType)) {
	case TypeDocker:
		if strings.TrimSpace(source) == "" || strings.HasPrefix(source, "-") {
			return fmt.Errorf("invalid container name")
		}
		cmd = exec.CommandContext(ctx, "docker", "logs", "-f", "--tail", "50", "--timestamps", "--", source)
	case TypeSystemd:
		if strings.TrimSpace(source) == "" || strings.HasPrefix(source, "-") {
			return fmt.Errorf("invalid systemd unit")
		}
		cmd = exec.CommandContext(ctx, "journalctl", "-u", source, "-f", "-n", "50", "--no-pager")
	case TypeAgent:
		cmd = exec.CommandContext(ctx, "journalctl", "-u", "panel-agent.service", "-u", "panel-server.service", "-f", "-n", "50", "--no-pager")
	case TypeNginx:
		clean := filepath.Clean(strings.TrimSpace(source))
		allowed := false
		for _, d := range s.Dirs {
			if strings.HasPrefix(clean, filepath.Clean(d.Path)+string(os.PathSeparator)) {
				allowed = true
				break
			}
		}
		if !allowed || !strings.HasSuffix(clean, ".log") {
			return fmt.Errorf("log path not allowed: %s", source)
		}
		cmd = exec.CommandContext(ctx, "tail", "-n", "50", "-F", "--", clean)
	default:
		return fmt.Errorf("unsupported source_type: %s", sourceType)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(io.LimitReader(stdout, 64<<20))
	scanner.Buffer(make([]byte, 8192), 256*1024)
	for scanner.Scan() {
		line := scanner.Text()
		emit(Entry{
			TS:      time.Now().UnixMilli(),
			Type:    sourceType,
			Source:  source,
			Level:   DetectLevel(line),
			Message: line,
		})
	}
	_ = cmd.Wait()
	return nil
}
