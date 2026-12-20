package api

import "strings"

// isPWAStaticAsset reports whether a (slash-trimmed) path is a PWA asset that browsers
// may request without the entrance cookie (e.g. manifest icons fetched by the OS
// installer). Such requests still get 404 when the entrance check fails, but they must
// not count as entrance brute-force failures, otherwise merely loading the app could
// get the operator's own IP blacklisted.
func isPWAStaticAsset(trimmed string) bool {
	if trimmed == "manifest.webmanifest" || trimmed == "favicon.svg" {
		return true
	}
	if strings.HasPrefix(trimmed, "icons/") && !strings.Contains(trimmed, "..") && strings.HasSuffix(trimmed, ".png") {
		return true
	}
	return false
}
