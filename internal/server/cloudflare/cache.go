package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// PurgeRequest selects what to purge. Exactly one selector must be set.
type PurgeRequest struct {
	Everything bool     `json:"everything,omitempty"`
	Files      []string `json:"files,omitempty"`    // absolute URLs
	Hosts      []string `json:"hosts,omitempty"`    // hostnames
	Prefixes   []string `json:"prefixes,omitempty"` // host/path prefixes, no scheme
	Tags       []string `json:"tags,omitempty"`     // Cache-Tag values
}

// MaxPurgeItems is Cloudflare's per-call limit for files / hosts / prefixes / tags.
const MaxPurgeItems = 30

// Mode returns the selector in use ("" when none or several).
func (p PurgeRequest) Mode() string {
	n, mode := 0, ""
	if p.Everything {
		n, mode = n+1, "everything"
	}
	if len(p.Files) > 0 {
		n, mode = n+1, "files"
	}
	if len(p.Hosts) > 0 {
		n, mode = n+1, "hosts"
	}
	if len(p.Prefixes) > 0 {
		n, mode = n+1, "prefixes"
	}
	if len(p.Tags) > 0 {
		n, mode = n+1, "tags"
	}
	if n != 1 {
		return ""
	}
	return mode
}

func cleanList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// Validate normalises the request and checks every selector value.
func (p *PurgeRequest) Validate() error {
	p.Files, p.Hosts, p.Prefixes, p.Tags = cleanList(p.Files), cleanList(p.Hosts), cleanList(p.Prefixes), cleanList(p.Tags)
	if p.Mode() == "" {
		return errors.New("choose exactly one of: everything, files, hosts, prefixes, tags")
	}
	for _, f := range p.Files {
		u, err := url.Parse(f)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return fmt.Errorf("invalid file URL %q (must be an absolute http(s) URL)", f)
		}
	}
	for _, h := range p.Hosts {
		if err := ValidateHostname(strings.TrimPrefix(h, "*.")); err != nil {
			return fmt.Errorf("invalid host %q", h)
		}
	}
	for _, pf := range p.Prefixes {
		if strings.Contains(pf, "://") || strings.ContainsAny(pf, " \t\r\n") || !strings.Contains(strings.TrimSuffix(pf, "/"), ".") {
			return fmt.Errorf("invalid prefix %q (use example.com/path/, without scheme)", pf)
		}
	}
	for _, t := range p.Tags {
		if strings.ContainsAny(t, ", \t\r\n") || len(t) > 1024 {
			return fmt.Errorf("invalid cache tag %q", t)
		}
	}
	return nil
}

// PurgeResult reports how many API calls were made.
type PurgeResult struct {
	Mode    string `json:"mode"`
	Items   int    `json:"items"`
	Batches int    `json:"batches"`
}

// PurgeCache purges the zone cache. Large selector lists are split into batches of MaxPurgeItems.
func (c *Client) PurgeCache(ctx context.Context, zoneID string, req PurgeRequest) (PurgeResult, error) {
	if err := validID(zoneID); err != nil {
		return PurgeResult{}, fmt.Errorf("invalid zone id: %w", err)
	}
	if err := req.Validate(); err != nil {
		return PurgeResult{}, err
	}
	path := "/zones/" + url.PathEscape(zoneID) + "/purge_cache"
	res := PurgeResult{Mode: req.Mode()}
	send := func(body map[string]any) error {
		res.Batches++
		_, err := c.do(ctx, http.MethodPost, path, nil, body, nil)
		return err
	}
	if req.Everything {
		res.Items = 1
		return res, send(map[string]any{"purge_everything": true})
	}
	type sel struct {
		key   string
		items []string
	}
	for _, s := range []sel{{"files", req.Files}, {"hosts", req.Hosts}, {"prefixes", req.Prefixes}, {"tags", req.Tags}} {
		for i := 0; i < len(s.items); i += MaxPurgeItems {
			end := min(i+MaxPurgeItems, len(s.items))
			if err := send(map[string]any{s.key: s.items[i:end]}); err != nil {
				return res, err
			}
		}
		res.Items += len(s.items)
	}
	return res, nil
}
