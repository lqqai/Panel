//go:build linux

package waf

// hostSupported is true where fail2ban / CrowdSec / Nginx log paths are meaningful (Linux production nodes).
const hostSupported = true

// defaultAccessLogGlobs are the Nginx/OpenResty access logs scanned for 403/429/444 statistics.
var defaultAccessLogGlobs = []string{
	"/var/log/panel-sites/*.access.log",
	"/var/log/nginx/access.log",
	"/usr/local/openresty/nginx/logs/access.log",
}
