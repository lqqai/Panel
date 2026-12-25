package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// DNSRecord is a Cloudflare DNS record including the proxied (orange cloud), TTL, comment and tags fields.
type DNSRecord struct {
	ID         string   `json:"id,omitempty"`
	Type       string   `json:"type"`
	Name       string   `json:"name"`
	Content    string   `json:"content"`
	TTL        int      `json:"ttl"` // 1 = automatic
	Proxied    bool     `json:"proxied"`
	Proxiable  bool     `json:"proxiable,omitempty"`
	Priority   *int     `json:"priority,omitempty"`
	Comment    string   `json:"comment,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	CreatedOn  string   `json:"created_on,omitempty"`
	ModifiedOn string   `json:"modified_on,omitempty"`
}

// DNSInput is the writable subset of a record. Nil pointers are omitted on PATCH.
type DNSInput struct {
	Type     string    `json:"type,omitempty"`
	Name     string    `json:"name,omitempty"`
	Content  string    `json:"content,omitempty"`
	TTL      *int      `json:"ttl,omitempty"`
	Proxied  *bool     `json:"proxied,omitempty"`
	Priority *int      `json:"priority,omitempty"`
	Comment  *string   `json:"comment,omitempty"`
	Tags     *[]string `json:"tags,omitempty"`
}

// Proxy-capable record types.
func proxiableType(t string) bool {
	switch strings.ToUpper(t) {
	case "A", "AAAA", "CNAME":
		return true
	}
	return false
}

// MaxCommentLen is the free-plan comment limit (paid plans allow 500).
const MaxCommentLen = 500

// ValidateDNSInput validates and normalises a create-style input (type/name/content required).
func ValidateDNSInput(in *DNSInput, create bool) error {
	in.Type = strings.ToUpper(strings.TrimSpace(in.Type))
	in.Name = strings.TrimSpace(in.Name)
	in.Content = strings.TrimSpace(in.Content)
	if create {
		if in.Type == "" || in.Name == "" || in.Content == "" {
			return errors.New("type, name and content are required")
		}
	}
	if in.TTL != nil {
		ttl := *in.TTL
		if ttl != 1 && (ttl < 30 || ttl > 86400) {
			return errors.New("ttl must be 1 (automatic) or between 30 and 86400")
		}
	}
	if in.Proxied != nil && *in.Proxied {
		if in.Type != "" && !proxiableType(in.Type) {
			return fmt.Errorf("record type %s cannot be proxied", in.Type)
		}
		// Proxied records are always automatic TTL.
		one := 1
		in.TTL = &one
	}
	if in.Comment != nil {
		c := strings.TrimSpace(*in.Comment)
		if len([]rune(c)) > MaxCommentLen {
			return fmt.Errorf("comment is longer than %d characters", MaxCommentLen)
		}
		in.Comment = &c
	}
	if in.Tags != nil && len(*in.Tags) > 20 {
		return errors.New("at most 20 tags are allowed")
	}
	return nil
}

// DNSFilter narrows a record listing.
type DNSFilter struct {
	Type    string
	Name    string // exact match
	Content string // exact match
}

func (c *Client) dnsBase(zoneID string) (string, error) {
	if err := validID(zoneID); err != nil {
		return "", fmt.Errorf("invalid zone id: %w", err)
	}
	return "/zones/" + url.PathEscape(zoneID) + "/dns_records", nil
}

// ListDNSRecords lists every record of a zone (auto-paginated).
func (c *Client) ListDNSRecords(ctx context.Context, zoneID string, f DNSFilter) ([]DNSRecord, error) {
	base, err := c.dnsBase(zoneID)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	if f.Type != "" {
		q.Set("type", strings.ToUpper(f.Type))
	}
	if f.Name != "" {
		q.Set("name", f.Name)
	}
	if f.Content != "" {
		q.Set("content", f.Content)
	}
	return listAll[DNSRecord](ctx, c, base, q, 100, 50)
}

// CreateDNSRecord creates a record.
func (c *Client) CreateDNSRecord(ctx context.Context, zoneID string, in DNSInput) (DNSRecord, error) {
	var rec DNSRecord
	base, err := c.dnsBase(zoneID)
	if err != nil {
		return rec, err
	}
	if err := ValidateDNSInput(&in, true); err != nil {
		return rec, err
	}
	if in.TTL == nil {
		one := 1
		in.TTL = &one
	}
	_, err = c.do(ctx, http.MethodPost, base, nil, in, &rec)
	return rec, err
}

// UpdateDNSRecord PATCHes a record with only the non-nil fields.
func (c *Client) UpdateDNSRecord(ctx context.Context, zoneID, recordID string, in DNSInput) (DNSRecord, error) {
	var rec DNSRecord
	base, err := c.dnsBase(zoneID)
	if err != nil {
		return rec, err
	}
	if err := validID(recordID); err != nil {
		return rec, err
	}
	if err := ValidateDNSInput(&in, false); err != nil {
		return rec, err
	}
	_, err = c.do(ctx, http.MethodPatch, base+"/"+url.PathEscape(recordID), nil, in, &rec)
	return rec, err
}

// DeleteDNSRecord deletes a record.
func (c *Client) DeleteDNSRecord(ctx context.Context, zoneID, recordID string) error {
	base, err := c.dnsBase(zoneID)
	if err != nil {
		return err
	}
	if err := validID(recordID); err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodDelete, base+"/"+url.PathEscape(recordID), nil, nil, nil)
	return err
}

// BatchPatch is one entry of a batch PATCH.
type BatchPatch struct {
	ID string `json:"id"`
	DNSInput
}

// MaxBatchSize bounds one batch request.
const MaxBatchSize = 100

// BatchDNS applies deletes and patches through Cloudflare's transactional batch endpoint (chunked).
func (c *Client) BatchDNS(ctx context.Context, zoneID string, deleteIDs []string, patches []BatchPatch) error {
	base, err := c.dnsBase(zoneID)
	if err != nil {
		return err
	}
	for _, id := range deleteIDs {
		if err := validID(id); err != nil {
			return err
		}
	}
	for i := range patches {
		if err := validID(patches[i].ID); err != nil {
			return err
		}
		if err := ValidateDNSInput(&patches[i].DNSInput, false); err != nil {
			return err
		}
	}
	for len(deleteIDs) > 0 || len(patches) > 0 {
		body := map[string]any{}
		budget := MaxBatchSize
		if n := min(len(deleteIDs), budget); n > 0 {
			dels := make([]map[string]string, 0, n)
			for _, id := range deleteIDs[:n] {
				dels = append(dels, map[string]string{"id": id})
			}
			body["deletes"] = dels
			deleteIDs = deleteIDs[n:]
			budget -= n
		}
		if n := min(len(patches), budget); n > 0 {
			body["patches"] = patches[:n]
			patches = patches[n:]
		}
		if _, err := c.do(ctx, http.MethodPost, base+"/batch", nil, body, nil); err != nil {
			return err
		}
	}
	return nil
}

// ErrDNSConflict is returned when a conflicting record exists and overwrite was not requested.
var ErrDNSConflict = errors.New("a conflicting DNS record already exists for this hostname")

// EnsureResult describes what EnsureTunnelCNAME did.
type EnsureResult struct {
	Action string    `json:"action"` // created | updated | unchanged
	Record DNSRecord `json:"record"`
}

// EnsureTunnelCNAME makes sure `hostname` is a proxied CNAME to <tunnel-id>.cfargotunnel.com.
func (c *Client) EnsureTunnelCNAME(ctx context.Context, zoneID, hostname, tunnelID string, overwrite bool) (EnsureResult, error) {
	if err := ValidateHostname(hostname); err != nil {
		return EnsureResult{}, err
	}
	if err := validID(tunnelID); err != nil {
		return EnsureResult{}, err
	}
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	target := TunnelCNAMETarget(tunnelID)
	existing, err := c.ListDNSRecords(ctx, zoneID, DNSFilter{Name: hostname})
	if err != nil {
		return EnsureResult{}, err
	}
	var cname *DNSRecord
	var conflicts []DNSRecord
	for i := range existing {
		r := existing[i]
		switch strings.ToUpper(r.Type) {
		case "CNAME":
			cname = &existing[i]
		case "A", "AAAA":
			conflicts = append(conflicts, r)
		}
	}
	trueV := true
	one := 1
	comment := "managed by panel (cloudflare tunnel)"
	if cname != nil && strings.EqualFold(strings.TrimSuffix(cname.Content, "."), target) && cname.Proxied {
		return EnsureResult{Action: "unchanged", Record: *cname}, nil
	}
	if (cname != nil || len(conflicts) > 0) && !overwrite {
		if cname != nil && strings.EqualFold(strings.TrimSuffix(cname.Content, "."), target) {
			// Same target but not proxied: fixing the orange cloud is non-destructive.
		} else {
			return EnsureResult{}, fmt.Errorf("%w (%s)", ErrDNSConflict, describeConflicts(cname, conflicts))
		}
	}
	if overwrite {
		for _, r := range conflicts {
			if err := c.DeleteDNSRecord(ctx, zoneID, r.ID); err != nil {
				return EnsureResult{}, err
			}
		}
	}
	if cname != nil {
		rec, err := c.UpdateDNSRecord(ctx, zoneID, cname.ID, DNSInput{Type: "CNAME", Name: hostname, Content: target, Proxied: &trueV, TTL: &one, Comment: &comment})
		return EnsureResult{Action: "updated", Record: rec}, err
	}
	rec, err := c.CreateDNSRecord(ctx, zoneID, DNSInput{Type: "CNAME", Name: hostname, Content: target, Proxied: &trueV, TTL: &one, Comment: &comment})
	return EnsureResult{Action: "created", Record: rec}, err
}

func describeConflicts(cname *DNSRecord, others []DNSRecord) string {
	var parts []string
	if cname != nil {
		parts = append(parts, "CNAME → "+cname.Content)
	}
	for _, r := range others {
		parts = append(parts, r.Type+" → "+r.Content)
	}
	return strings.Join(parts, ", ")
}

// DNSQuery is the client-side filter applied to a listed record set.
type DNSQuery struct {
	Search  string // substring match over name/content/comment/type/tags
	Type    string
	Proxied string // "", "true", "false"
}

// FilterDNS filters records in memory (stable order, sorted by type then name).
func FilterDNS(recs []DNSRecord, q DNSQuery) []DNSRecord {
	needle := strings.ToLower(strings.TrimSpace(q.Search))
	typ := strings.ToUpper(strings.TrimSpace(q.Type))
	out := make([]DNSRecord, 0, len(recs))
	for _, r := range recs {
		if typ != "" && !strings.EqualFold(r.Type, typ) {
			continue
		}
		switch q.Proxied {
		case "true":
			if !r.Proxied {
				continue
			}
		case "false":
			if r.Proxied {
				continue
			}
		}
		if needle != "" {
			hay := strings.ToLower(strings.Join(append([]string{r.Name, r.Content, r.Comment, r.Type}, r.Tags...), "\n"))
			if !strings.Contains(hay, needle) {
				continue
			}
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Name < out[j].Name
	})
	return out
}
