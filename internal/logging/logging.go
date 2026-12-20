package logging

import (
	"log/slog"
	"os"
	"strings"
	"sync"
)

var initOnce sync.Once

// ParseLevel maps a case-insensitive level string to slog.Level (defaults to LevelInfo).
func ParseLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// NewHandler constructs a slog.Handler for the given level and format ("json" or "text").
func NewHandler(level slog.Level, format string) slog.Handler {
	opts := &slog.HandlerOptions{Level: level}
	if strings.EqualFold(strings.TrimSpace(format), "json") {
		return slog.NewJSONHandler(os.Stderr, opts)
	}
	return slog.NewTextHandler(os.Stderr, opts)
}

// InitFromEnv configures the global slog logger (and bridges stdlib log) from PANEL_LOG_LEVEL and PANEL_LOG_FORMAT.
func InitFromEnv() {
	initOnce.Do(func() {
		lvl := ParseLevel(os.Getenv("PANEL_LOG_LEVEL"))
		h := NewHandler(lvl, os.Getenv("PANEL_LOG_FORMAT"))
		slog.SetDefault(slog.New(h))
		slog.SetLogLoggerLevel(lvl)
	})
}
