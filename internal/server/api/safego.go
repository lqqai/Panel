package api

import (
	"log/slog"
	"runtime/debug"
	"time"
)

// safeGo launches a background goroutine with panic recovery and increments bgPanics.
func (s *Server) safeGo(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				s.bgPanics.Add(1)
				slog.Error("background goroutine panic recovered",
					"worker", name,
					"panic", r,
					"stack", string(debug.Stack()))
			}
		}()
		fn()
	}()
}

// safeTicker runs fn every interval with per-tick panic recovery until s.pruneStop closes.
func (s *Server) safeTicker(name string, interval time.Duration, fn func()) {
	s.safeGo(name, func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		runOne := func() {
			defer func() {
				if r := recover(); r != nil {
					s.bgPanics.Add(1)
					slog.Error("background ticker panic recovered",
						"worker", name,
						"panic", r,
						"stack", string(debug.Stack()))
				}
			}()
			fn()
		}
		for {
			select {
			case <-s.pruneStop:
				return
			case <-t.C:
				runOne()
			}
		}
	})
}

// BgPanics returns the cumulative number of recovered background panics since process start.
func (s *Server) BgPanics() int64 {
	if s == nil {
		return 0
	}
	return s.bgPanics.Load()
}
