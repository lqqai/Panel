package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// DoHResolver describes a public DNS-over-HTTPS endpoint for propagation checks.
type DoHResolver struct {
	Name   string
	Region string
	URL    string
}

var defaultDoHResolvers = []DoHResolver{
	{Name: "Cloudflare", Region: "Global", URL: "https://cloudflare-dns.com/dns-query"},
	{Name: "Google", Region: "Global", URL: "https://dns.google/resolve"},
	{Name: "Quad9", Region: "Global", URL: "https://dns.quad9.net:5053/dns-query"},
	{Name: "AliDNS", Region: "CN", URL: "https://dns.alidns.com/resolve"},
	{Name: "DNSPod", Region: "CN", URL: "https://doh.pub/dns-query"},
}

// DNSPropResult holds the lookup outcome from a single DoH resolver.
type DNSPropResult struct {
	Resolver   string   `json:"resolver"`
	Region     string   `json:"region"`
	OK         bool     `json:"ok"`
	Answers    []string `json:"answers"`
	TTL        int      `json:"ttl"`
	LatencyMs  int64    `json:"latency_ms"`
	Error      string   `json:"error,omitempty"`
}

// DNSPropResponse aggregates multi-resolver propagation results and consistency status.
type DNSPropResponse struct {
	Domain     string          `json:"domain"`
	RecordType string          `json:"record_type"`
	Consistent bool            `json:"consistent"`
	Results    []DNSPropResult `json:"results"`
}

var validDNSRecordTypes = map[string]bool{
	"A": true, "AAAA": true, "CNAME": true, "MX": true, "TXT": true, "NS": true,
}

// CheckDNSPropagation concurrently queries global DoH resolvers for a domain and record type.
func CheckDNSPropagation(parentCtx context.Context, domain, recordType string) (DNSPropResponse, error) {
	target, err := ValidateDiagTarget(domain)
	if err != nil {
		return DNSPropResponse{}, err
	}
	rtype := strings.ToUpper(strings.TrimSpace(recordType))
	if rtype == "" {
		rtype = "A"
	}
	if !validDNSRecordTypes[rtype] {
		return DNSPropResponse{}, fmt.Errorf("unsupported record type: %s", rtype)
	}
	return checkDNSPropagationWithResolvers(parentCtx, target, rtype, defaultDoHResolvers), nil
}

func checkDNSPropagationWithResolvers(parentCtx context.Context, domain, rtype string, resolvers []DoHResolver) DNSPropResponse {
	results := make([]DNSPropResult, len(resolvers))
	var wg sync.WaitGroup
	client := &http.Client{Timeout: 6 * time.Second}

	for i, res := range resolvers {
		wg.Add(1)
		go func(idx int, r DoHResolver) {
			defer wg.Done()
			start := time.Now()
			out := DNSPropResult{Resolver: r.Name, Region: r.Region, Answers: []string{}}
			u, err := url.Parse(r.URL)
			if err != nil {
				out.Error = err.Error()
				results[idx] = out
				return
			}
			q := u.Query()
			q.Set("name", domain)
			q.Set("type", rtype)
			u.RawQuery = q.Encode()
			ctx, cancel := context.WithTimeout(parentCtx, 6*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
			if err != nil {
				out.Error = err.Error()
				results[idx] = out
				return
			}
			req.Header.Set("Accept", "application/dns-json")
			resp, err := client.Do(req)
			out.LatencyMs = time.Since(start).Milliseconds()
			if err != nil {
				out.Error = err.Error()
				results[idx] = out
				return
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
			if resp.StatusCode >= 300 {
				out.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
				results[idx] = out
				return
			}
			var parsed struct {
				Status int `json:"Status"`
				Answer []struct {
					Data string `json:"data"`
					TTL  int    `json:"TTL"`
				} `json:"Answer"`
			}
			if err := json.Unmarshal(body, &parsed); err != nil {
				out.Error = err.Error()
				results[idx] = out
				return
			}
			seen := map[string]bool{}
			for _, a := range parsed.Answer {
				d := strings.TrimSpace(a.Data)
				if d != "" && !seen[d] {
					seen[d] = true
					out.Answers = append(out.Answers, d)
				}
				if out.TTL == 0 || (a.TTL > 0 && a.TTL < out.TTL) {
					out.TTL = a.TTL
				}
			}
			sort.Strings(out.Answers)
			out.OK = parsed.Status == 0
			if parsed.Status != 0 && len(out.Answers) == 0 {
				out.Error = fmt.Sprintf("RCODE %d", parsed.Status)
			}
			results[idx] = out
		}(i, res)
	}
	wg.Wait()

	consistent := true
	firstSig := ""
	hasOK := false
	for _, r := range results {
		if !r.OK {
			continue
		}
		sig := strings.Join(r.Answers, ",")
		if !hasOK {
			hasOK = true
			firstSig = sig
		} else if sig != firstSig {
			consistent = false
		}
	}
	return DNSPropResponse{
		Domain:     domain,
		RecordType: rtype,
		Consistent: hasOK && consistent,
		Results:    results,
	}
}
