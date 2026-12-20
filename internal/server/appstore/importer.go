package appstore

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reComposeVar = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}\r\n]*))?\}`)
	reCasaTitle  = regexp.MustCompile(`(?m)^\s*title:\s*(?:\n\s*en_us:\s*(.+)|["']?([^"'\r\n]+)["']?)`)
	reCasaTag    = regexp.MustCompile(`(?m)^\s*category:\s*["']?([^"'\r\n]+)["']?`)
	reCasaPort   = regexp.MustCompile(`(?m)^\s*port_map:\s*["']?(\d{1,5})["']?`)
	reFirstImage = regexp.MustCompile(`(?m)^\s*image:\s*["']?([^\s"']+)["']?`)
)

// ParseComposeToTemplate converts a pasted docker-compose.yml (including CasaOS x-casaos
// or 1Panel variable placeholders) into a validated Panel app template.
func ParseComposeToTemplate(rawYAML, name, slug, category string) (Template, error) {
	yml := strings.ReplaceAll(rawYAML, "\r\n", "\n")
	if !strings.Contains(yml, "services:") || !strings.Contains(yml, "image:") {
		return Template{}, fmt.Errorf("compose YAML must contain services: and image:")
	}

	// Best-effort metadata extraction from CasaOS x-casaos sections.
	if strings.TrimSpace(name) == "" {
		if m := reCasaTitle.FindStringSubmatch(yml); len(m) == 3 {
			if v := strings.TrimSpace(m[1]); v != "" {
				name = v
			} else {
				name = strings.TrimSpace(m[2])
			}
		}
	}
	if strings.TrimSpace(category) == "" {
		if m := reCasaTag.FindStringSubmatch(yml); len(m) == 2 {
			category = strings.TrimSpace(m[1])
		}
	}
	if strings.TrimSpace(category) == "" {
		category = "自定义导入"
	}

	ver := "imported"
	if m := reFirstImage.FindStringSubmatch(yml); len(m) == 2 {
		img := m[1]
		if colon := strings.LastIndex(img, ":"); colon > strings.LastIndex(img, "/") {
			ver = img[colon+1:]
		}
		if strings.TrimSpace(name) == "" {
			base := img
			if slash := strings.LastIndex(base, "/"); slash >= 0 {
				base = base[slash+1:]
			}
			if colon := strings.Index(base, ":"); colon > 0 {
				base = base[:colon]
			}
			name = base
		}
	}
	if strings.TrimSpace(slug) == "" {
		clean := strings.ToLower(strings.TrimSpace(name))
		clean = regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(clean, "-")
		clean = strings.Trim(clean, "-")
		if clean == "" {
			clean = "imported-app"
		}
		if len(clean) > 40 {
			clean = clean[:40]
		}
		slug = clean
	}

	// Extract ${VAR:-default} placeholders into typed form fields.
	seen := map[string]bool{}
	fields := make([]Field, 0)
	for _, m := range reComposeVar.FindAllStringSubmatch(yml, -1) {
		key := m[1]
		if key == "TZ" || seen[key] {
			continue
		}
		seen[key] = true
		def := m[2]
		uk := strings.ToUpper(key)
		ftype := "text"
		isRand := false
		switch {
		case strings.Contains(uk, "PORT"):
			ftype = "port"
		case strings.Contains(uk, "PASS") || strings.Contains(uk, "SECRET") || strings.Contains(uk, "TOKEN") || strings.Contains(uk, "API_KEY"):
			ftype = "password"
			isRand = def == ""
		case strings.Contains(uk, "DIR") || strings.Contains(uk, "PATH"):
			ftype = "path"
		case strings.EqualFold(def, "true") || strings.EqualFold(def, "false"):
			ftype = "bool"
		}
		fields = append(fields, Field{
			Key:     key,
			LabelZH: key,
			LabelEN: key,
			Type:    ftype,
			Default: def,
			Random:  isRand,
		})
	}
	// Strip CasaOS extension block if present so standard docker compose accepts the file cleanly.
	if idx := strings.Index(yml, "\nx-casaos:"); idx > 0 {
		yml = strings.TrimSpace(yml[:idx]) + "\n"
	}
	tpl := Template{
		Slug:            slug,
		Name:            strings.TrimSpace(name),
		Category:        category,
		Description:     "从 Compose / CasaOS / 1Panel 模板导入",
		Icon:            "📥",
		Version:         ver,
		ComposeYAML:     yml,
		Fields:          fields,
		UpgradeStrategy: "recreate",
	}
	if m := reCasaPort.FindStringSubmatch(rawYAML); len(m) == 2 && len(tpl.Fields) == 0 {
		tpl.PostInstall = "检测到原模板默认端口：" + m[1]
	}
	if err := ValidateTemplate(tpl); err != nil {
		return Template{}, err
	}
	return tpl, nil
}
