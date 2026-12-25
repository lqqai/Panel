// Package cloudflare implements a small, dependency-free Cloudflare API v4 client used by the panel's
// Cloudflare integration (Tunnels, DNS, cache purge and WAF custom rules).
//
// The client never logs or returns the API token. Callers should build the *http.Client with
// proxyhttp.SafeClient so every outbound request is protected against SSRF; tests inject a custom
// transport / base URL (see WithHTTPClient, WithBaseURL).
package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the production Cloudflare API v4 endpoint.
const DefaultBaseURL = "https://api.cloudflare.com/client/v4"

const (
	defaultMaxRetries = 3
	maxRetryDelay     = 30 * time.Second
	maxResponseBytes  = 16 << 20
)

// APIErrorItem is one entry of the Cloudflare `errors` array.
type APIErrorItem struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// APIError is returned for any non-successful Cloudflare response.
type APIError struct {
	Status     int
	Errors     []APIErrorItem
	RetryAfter time.Duration
	Method     string
	Path       string
}

func (e *APIError) Error() string {
	var parts []string
	for _, it := range e.Errors {
		if it.Code != 0 {
			parts = append(parts, fmt.Sprintf("%s (code %d)", it.Message, it.Code))
		} else {
			parts = append(parts, it.Message)
		}
	}
	msg := strings.Join(parts, "; ")
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	return fmt.Sprintf("cloudflare %s %s: HTTP %d: %s", e.Method, e.Path, e.Status, msg)
}

// Message returns the human-readable error list without request metadata.
func (e *APIError) Message() string {
	var parts []string
	for _, it := range e.Errors {
		parts = append(parts, it.Message)
	}
	if len(parts) == 0 {
		return http.StatusText(e.Status)
	}
	return strings.Join(parts, "; ")
}

// IsNotFound reports whether err is a Cloudflare 404.
func IsNotFound(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// IsRateLimited reports whether err is a Cloudflare 429 that survived all retries.
func IsRateLimited(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusTooManyRequests
}

// ResultInfo mirrors Cloudflare's pagination block.
type ResultInfo struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Count      int `json:"count"`
	TotalCount int `json:"total_count"`
	TotalPages int `json:"total_pages"`
}

type envelope struct {
	Success    bool            `json:"success"`
	Errors     []APIErrorItem  `json:"errors"`
	Result     json.RawMessage `json:"result"`
	ResultInfo *ResultInfo     `json:"result_info"`
}

// Client is a minimal Cloudflare API client. It is safe for concurrent use.
type Client struct {
	baseURL    string
	token      string
	accountID  string
	httpClient *http.Client
	maxRetries int
	sleep      func(ctx context.Context, d time.Duration) error
}

// Option customises a Client.
type Option func(*Client)

// WithHTTPClient replaces the underlying *http.Client (use proxyhttp.SafeClient in production).
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithTransport builds a default client around the given RoundTripper (handy for tests).
func WithTransport(rt http.RoundTripper) Option {
	return func(c *Client) {
		if rt != nil {
			c.httpClient = &http.Client{Timeout: 30 * time.Second, Transport: rt}
		}
	}
}

// WithBaseURL overrides the API base URL (e.g. an httptest server URL).
func WithBaseURL(u string) Option {
	return func(c *Client) {
		if u = strings.TrimRight(strings.TrimSpace(u), "/"); u != "" {
			c.baseURL = u
		}
	}
}

// WithMaxRetries sets how many times a 429 (or idempotent 5xx) response is retried.
func WithMaxRetries(n int) Option {
	return func(c *Client) {
		if n >= 0 {
			c.maxRetries = n
		}
	}
}

// WithSleep replaces the backoff sleeper (tests use a no-op/recording sleeper).
func WithSleep(fn func(ctx context.Context, d time.Duration) error) Option {
	return func(c *Client) {
		if fn != nil {
			c.sleep = fn
		}
	}
}

// New creates a client for one API token and (optionally) one account id.
func New(token, accountID string, opts ...Option) *Client {
	c := &Client{
		baseURL:    DefaultBaseURL,
		token:      strings.TrimSpace(token),
		accountID:  strings.TrimSpace(accountID),
		httpClient: &http.Client{Timeout: 30 * time.Second},
		maxRetries: defaultMaxRetries,
		sleep:      sleepCtx,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// AccountID returns the configured account id.
func (c *Client) AccountID() string { return c.accountID }

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// backoffDelay computes the wait before retry number `attempt` (0-based).
func backoffDelay(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		if retryAfter > maxRetryDelay {
			return maxRetryDelay
		}
		return retryAfter
	}
	d := 500 * time.Millisecond << uint(attempt)
	if d > maxRetryDelay {
		d = maxRetryDelay
	}
	return d
}

func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func (c *Client) requireAccount() error {
	if c.accountID == "" {
		return errors.New("cloudflare account id is required")
	}
	return nil
}

// do performs one API call with 429 / transient-5xx retry and decodes `result` into out (may be nil).
func (c *Client) do(ctx context.Context, method, path string, q url.Values, body any, out any) (*ResultInfo, error) {
	if c.token == "" {
		return nil, errors.New("cloudflare api token is empty")
	}
	var payload []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = b
	}
	full := c.baseURL + path
	if len(q) > 0 {
		full += "?" + q.Encode()
	}
	for attempt := 0; ; attempt++ {
		var rdr io.Reader
		if payload != nil {
			rdr = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, full, rdr)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "panel-cloudflare/1")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			// Never leak the token through transport errors (URL has none, but be explicit).
			return nil, fmt.Errorf("cloudflare %s %s: %w", method, path, scrubErr(err, c.token))
		}
		raw, rerr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		_ = resp.Body.Close()
		if rerr != nil {
			return nil, fmt.Errorf("cloudflare %s %s: read body: %w", method, path, rerr)
		}
		retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
		retriable := resp.StatusCode == http.StatusTooManyRequests ||
			(method == http.MethodGet && (resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout))
		if retriable && attempt < c.maxRetries {
			if err := c.sleep(ctx, backoffDelay(attempt, retryAfter)); err != nil {
				return nil, err
			}
			continue
		}

		var env envelope
		jerr := json.Unmarshal(raw, &env)
		if resp.StatusCode >= 400 || jerr != nil || !env.Success {
			ae := &APIError{Status: resp.StatusCode, Errors: env.Errors, RetryAfter: retryAfter, Method: method, Path: path}
			if jerr != nil && len(ae.Errors) == 0 {
				ae.Errors = []APIErrorItem{{Message: snippet(raw)}}
			}
			if resp.StatusCode < 400 {
				ae.Status = http.StatusBadGateway
			}
			return nil, ae
		}
		if out != nil && len(env.Result) > 0 && string(env.Result) != "null" {
			if err := json.Unmarshal(env.Result, out); err != nil {
				return nil, fmt.Errorf("cloudflare %s %s: decode result: %w", method, path, err)
			}
		}
		return env.ResultInfo, nil
	}
}

func scrubErr(err error, token string) error {
	if token == "" || err == nil {
		return err
	}
	if strings.Contains(err.Error(), token) {
		return errors.New(strings.ReplaceAll(err.Error(), token, "***"))
	}
	return err
}

func snippet(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	if s == "" {
		return "empty response"
	}
	return s
}

// listAll walks a paginated list endpoint and returns every item (capped by maxPages).
func listAll[T any](ctx context.Context, c *Client, path string, q url.Values, perPage, maxPages int) ([]T, error) {
	if perPage <= 0 {
		perPage = 100
	}
	if maxPages <= 0 {
		maxPages = 50
	}
	all := make([]T, 0)
	for page := 1; page <= maxPages; page++ {
		qq := url.Values{}
		for k, v := range q {
			qq[k] = append([]string(nil), v...)
		}
		qq.Set("page", strconv.Itoa(page))
		qq.Set("per_page", strconv.Itoa(perPage))
		var items []T
		info, err := c.do(ctx, http.MethodGet, path, qq, nil, &items)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if info != nil && info.TotalPages > 0 {
			if page >= info.TotalPages {
				break
			}
			continue
		}
		if len(items) < perPage {
			break
		}
	}
	return all, nil
}

// ---- account / token / zones ----

// TokenInfo is the result of a token verification.
type TokenInfo struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	ExpiresOn string `json:"expires_on,omitempty"`
	NotBefore string `json:"not_before,omitempty"`
}

// VerifyToken validates the API token. Account-owned tokens are verified through the account
// endpoint first (when an account id is configured), user tokens through /user/tokens/verify.
func (c *Client) VerifyToken(ctx context.Context) (TokenInfo, error) {
	var info TokenInfo
	if c.accountID != "" {
		if _, err := c.do(ctx, http.MethodGet, "/accounts/"+url.PathEscape(c.accountID)+"/tokens/verify", nil, nil, &info); err == nil {
			return info, nil
		}
	}
	_, err := c.do(ctx, http.MethodGet, "/user/tokens/verify", nil, nil, &info)
	return info, err
}

// RemoteAccount is a Cloudflare account visible to the token.
type RemoteAccount struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ListAccounts lists accounts visible to the token (needs "Account Settings: Read").
func (c *Client) ListAccounts(ctx context.Context) ([]RemoteAccount, error) {
	return listAll[RemoteAccount](ctx, c, "/accounts", nil, 50, 5)
}

// Zone is a Cloudflare zone (domain).
type Zone struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Paused bool   `json:"paused"`
}

// ListZones lists zones, optionally restricted to the configured account.
func (c *Client) ListZones(ctx context.Context) ([]Zone, error) {
	q := url.Values{}
	if c.accountID != "" {
		q.Set("account.id", c.accountID)
	}
	return listAll[Zone](ctx, c, "/zones", q, 50, 40)
}

// ZoneForHostname picks the zone with the longest suffix match for hostname ("" when none).
func ZoneForHostname(zones []Zone, hostname string) (Zone, bool) {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(hostname), "."))
	h = strings.TrimPrefix(h, "*.")
	var best Zone
	found := false
	for _, z := range zones {
		zn := strings.ToLower(strings.TrimSuffix(z.Name, "."))
		if zn == "" {
			continue
		}
		if h == zn || strings.HasSuffix(h, "."+zn) {
			if !found || len(zn) > len(best.Name) {
				best, found = z, true
			}
		}
	}
	return best, found
}
