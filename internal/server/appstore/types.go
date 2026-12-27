package appstore

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// SchemaVersion is the current app store index format version.
const SchemaVersion = 1

// Field describes one configurable form input in an app template.
type Field struct {
	Key      string   `json:"key"`
	LabelZH  string   `json:"label_zh"`
	LabelEN  string   `json:"label_en,omitempty"`
	Type     string   `json:"type"` // text | password | number | port | select | bool | path
	Default  string   `json:"default,omitempty"`
	Required bool     `json:"required,omitempty"`
	Options  []string `json:"options,omitempty"`
	Random   bool     `json:"random,omitempty"`
	Pattern  string   `json:"pattern,omitempty"`
	HelpZH   string   `json:"help_zh,omitempty"`
	HelpEN   string   `json:"help_en,omitempty"`
}

// Template is a single app definition in the store index.
type Template struct {
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	Category        string   `json:"category"`
	Description     string   `json:"description"`
	Icon            string   `json:"icon,omitempty"`
	Homepage        string   `json:"homepage,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	Version         string   `json:"version"`
	ComposeYAML     string   `json:"compose_yaml"`
	Fields          []Field  `json:"fields"`
	PostInstall     string   `json:"post_install,omitempty"`
	BackupPaths     []string `json:"backup_paths,omitempty"`
	UpgradeStrategy string   `json:"upgrade_strategy,omitempty"`
	RequiresDB      string   `json:"requires_db,omitempty"`
}

// Index is the root document served by remote app store repositories.
type Index struct {
	SchemaVersion int        `json:"schema_version"`
	UpdatedAt     string     `json:"updated_at,omitempty"`
	Templates     []Template `json:"templates"`
}

var (
	reSlug   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)
	reEnvKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// ValidateTemplate checks a template definition for structural and security sanity.
func ValidateTemplate(t Template) error {
	if !reSlug.MatchString(t.Slug) {
		return fmt.Errorf("invalid slug %q", t.Slug)
	}
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("%s: name is required", t.Slug)
	}
	if strings.TrimSpace(t.Category) == "" {
		return fmt.Errorf("%s: category is required", t.Slug)
	}
	if strings.TrimSpace(t.Version) == "" {
		return fmt.Errorf("%s: version is required", t.Slug)
	}
	y := strings.TrimSpace(t.ComposeYAML)
	if y == "" || !strings.Contains(y, "services:") || !strings.Contains(y, "image:") {
		return fmt.Errorf("%s: compose_yaml must contain services: and image:", t.Slug)
	}
	seenKeys := make(map[string]bool)
	for _, f := range t.Fields {
		if !reEnvKey.MatchString(f.Key) {
			return fmt.Errorf("%s: invalid field key %q", t.Slug, f.Key)
		}
		if seenKeys[f.Key] {
			return fmt.Errorf("%s: duplicate field key %q", t.Slug, f.Key)
		}
		seenKeys[f.Key] = true
		switch f.Type {
		case "text", "password", "number", "port", "select", "bool", "path":
		default:
			return fmt.Errorf("%s.%s: unsupported field type %q", t.Slug, f.Key, f.Type)
		}
		if f.Type == "select" && len(f.Options) == 0 {
			return fmt.Errorf("%s.%s: select field requires options", t.Slug, f.Key)
		}
		if f.Pattern != "" {
			if _, err := regexp.Compile(f.Pattern); err != nil {
				return fmt.Errorf("%s.%s: invalid regex pattern: %w", t.Slug, f.Key, err)
			}
		}
	}
	return nil
}

// RenderResult holds validated env text, merged values (including generated secrets), and generated secret keys.
type RenderResult struct {
	EnvText         string
	Values          map[string]string
	GeneratedKeys   []string
	HostPorts       []int
}

func randomSecret(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func sanitizeEnvValue(v string) string {
	return strings.ReplaceAll(strings.ReplaceAll(v, "\r", ""), "\n", "")
}

// RenderInstall validates user-supplied form values against the template schema, fills defaults,
// generates server-side random secrets, and returns safe .env content.
func RenderInstall(t Template, input map[string]string) (RenderResult, error) {
	vals := map[string]string{"TZ": "Asia/Shanghai"}
	var genKeys []string
	var ports []int

	for _, f := range t.Fields {
		raw, has := input[f.Key]
		val := sanitizeEnvValue(strings.TrimSpace(raw))
		if (!has || val == "") && f.Default != "" {
			val = sanitizeEnvValue(f.Default)
		}
		if val == "" && f.Random {
			val = randomSecret(12)
			genKeys = append(genKeys, f.Key)
		}
		if f.Required && val == "" {
			return RenderResult{}, fmt.Errorf("必填项 %s (%s) 不能为空", f.LabelZH, f.Key)
		}
		if val != "" {
			switch f.Type {
			case "port":
				p, err := strconv.Atoi(val)
				if err != nil || p < 1 || p > 65535 {
					return RenderResult{}, fmt.Errorf("端口 %s (%s) 必须在 1-65535 之间", f.LabelZH, f.Key)
				}
				ports = append(ports, p)
			case "number":
				if _, err := strconv.ParseFloat(val, 64); err != nil {
					return RenderResult{}, fmt.Errorf("数字项 %s (%s) 格式无效", f.LabelZH, f.Key)
				}
			case "bool":
				lv := strings.ToLower(val)
				if lv != "true" && lv != "false" && lv != "1" && lv != "0" {
					return RenderResult{}, fmt.Errorf("布尔项 %s (%s) 仅支持 true/false", f.LabelZH, f.Key)
				}
				if lv == "1" {
					val = "true"
				} else if lv == "0" {
					val = "false"
				}
			case "select":
				matched := false
				for _, opt := range f.Options {
					if val == opt {
						matched = true
						break
					}
				}
				if !matched {
					return RenderResult{}, fmt.Errorf("选项 %s (%s) 值无效: %s", f.LabelZH, f.Key, val)
				}
			case "path":
				if strings.Contains(val, "..") {
					return RenderResult{}, fmt.Errorf("路径 %s (%s) 不允许包含 ..", f.LabelZH, f.Key)
				}
			}
			if f.Pattern != "" {
				re, err := regexp.Compile(f.Pattern)
				if err == nil && !re.MatchString(val) {
					return RenderResult{}, fmt.Errorf("字段 %s (%s) 格式不符合要求", f.LabelZH, f.Key)
				}
			}
		}
		vals[f.Key] = val
	}

	// Preserve extra user keys if they are valid env names (e.g. TZ override).
	for k, v := range input {
		if !reEnvKey.MatchString(k) {
			continue
		}
		if _, exists := vals[k]; !exists {
			vals[k] = sanitizeEnvValue(v)
		}
	}

	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(vals[k])
		b.WriteByte('\n')
	}
	return RenderResult{
		EnvText:       b.String(),
		Values:        vals,
		GeneratedKeys: genKeys,
		HostPorts:     ports,
	}, nil
}

// ParseIndex decodes either {"schema_version":1,"templates":[...]} or a bare template array.
func ParseIndex(raw []byte) ([]Template, error) {
	var idx Index
	if err := json.Unmarshal(raw, &idx); err == nil && len(idx.Templates) > 0 {
		return idx.Templates, nil
	}
	var arr []Template
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) > 0 {
		return arr, nil
	}
	return nil, errors.New("invalid app store index JSON (expected {templates:[...]} or array)")
}

// ValidateAppDir validates a community submission directory under appstore/apps/<slug>.
func ValidateAppDir(dir string) (Template, error) {
	metaBytes, err := os.ReadFile(filepath.Join(dir, "app.json"))
	if err != nil {
		return Template{}, err
	}
	var t Template
	if err := json.Unmarshal(metaBytes, &t); err != nil {
		return Template{}, fmt.Errorf("%s/app.json: %w", dir, err)
	}
	if ymlBytes, err := os.ReadFile(filepath.Join(dir, "docker-compose.yml")); err == nil {
		t.ComposeYAML = string(ymlBytes)
	}
	if err := ValidateTemplate(t); err != nil {
		return Template{}, err
	}
	return t, nil
}
