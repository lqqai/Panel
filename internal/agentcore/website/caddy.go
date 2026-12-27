package website

import (
	"fmt"
	"os/exec"
	"strings"
)

// HasCaddy reports whether the native caddy binary is available on this host.
func HasCaddy() bool {
	_, err := exec.LookPath("caddy")
	return err == nil
}

// RenderCaddyfile generates a clean Caddyfile block for a Site.
func RenderCaddyfile(s Site) string {
	hosts := strings.Join(s.Domains, ", ")
	if strings.TrimSpace(hosts) == "" {
		hosts = s.Name
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s {\n", hosts)
	b.WriteString("    encode zstd gzip\n")
	if s.SiteType == "static" {
		root := s.RootDir
		if root == "" {
			root = "/var/www/" + safeConfBaseName(s.Name)
		}
		fmt.Fprintf(&b, "    root * %s\n", root)
		b.WriteString("    file_server\n")
	} else {
		var targets []string
		for _, u := range s.Options.Upstreams {
			if strings.TrimSpace(u.Addr) != "" {
				targets = append(targets, strings.TrimSpace(u.Addr))
			}
		}
		if len(targets) == 0 && strings.TrimSpace(s.ProxyTarget) != "" {
			targets = append(targets, strings.TrimSpace(s.ProxyTarget))
		}
		if len(targets) > 0 {
			fmt.Fprintf(&b, "    reverse_proxy %s {\n", strings.Join(targets, " "))
			switch strings.ToLower(s.Options.LBMethod) {
			case "least_conn":
				b.WriteString("        lb_policy least_conn\n")
			case "ip_hash":
				b.WriteString("        lb_policy ip_hash\n")
			}
			b.WriteString("    }\n")
		}
	}
	b.WriteString("}\n")
	return b.String()
}
