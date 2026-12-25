//go:build !linux

package waf

// hostSupported is false on non-Linux (local development) hosts: external ban engines are reported as not installed.
const hostSupported = false

// defaultAccessLogGlobs is empty on non-Linux hosts; callers add the sandbox mock log directory themselves.
var defaultAccessLogGlobs = []string{}
