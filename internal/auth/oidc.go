package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OIDCDiscovery holds the subset of OpenID Provider metadata needed for login.
type OIDCDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

// OIDCState stores ephemeral PKCE & CSRF state for an active authorization redirect.
type OIDCState struct {
	ProviderID   string
	CodeVerifier string
	Nonce        string
	RedirectURI  string
	CreatedAt    time.Time
}

// OIDCStateStore manages in-memory OIDC login states with automatic TTL cleanup.
type OIDCStateStore struct {
	mu     sync.Mutex
	states map[string]OIDCState
}

func NewOIDCStateStore() *OIDCStateStore {
	return &OIDCStateStore{states: make(map[string]OIDCState)}
}

func (s *OIDCStateStore) Create(providerID, redirectURI string) (state, nonce, challenge string, err error) {
	verifier := randomBase64URL(32)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	state = randomBase64URL(24)
	nonce = randomBase64URL(16)
	s.mu.Lock()
	now := time.Now()
	for k, v := range s.states {
		if now.Sub(v.CreatedAt) > 10*time.Minute {
			delete(s.states, k)
		}
	}
	s.states[state] = OIDCState{
		ProviderID:   providerID,
		CodeVerifier: verifier,
		Nonce:        nonce,
		RedirectURI:  redirectURI,
		CreatedAt:    now,
	}
	s.mu.Unlock()
	return state, nonce, challenge, nil
}

func (s *OIDCStateStore) Consume(state string) (OIDCState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.states[state]
	if !ok {
		return OIDCState{}, false
	}
	delete(s.states, state)
	if time.Since(st.CreatedAt) > 10*time.Minute {
		return OIDCState{}, false
	}
	return st, true
}

func randomBase64URL(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// DiscoverOIDC fetches {issuer}/.well-known/openid-configuration.
func DiscoverOIDC(ctx context.Context, client *http.Client, issuer string) (OIDCDiscovery, error) {
	ep := strings.TrimRight(strings.TrimSpace(issuer), "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
	if err != nil {
		return OIDCDiscovery{}, err
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return OIDCDiscovery{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return OIDCDiscovery{}, fmt.Errorf("oidc discovery HTTP %d", resp.StatusCode)
	}
	var disc OIDCDiscovery
	if err := json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&disc); err != nil {
		return OIDCDiscovery{}, err
	}
	if disc.AuthorizationEndpoint == "" || disc.TokenEndpoint == "" {
		return OIDCDiscovery{}, errors.New("oidc discovery missing required endpoints")
	}
	return disc, nil
}

// BuildOIDCAuthURL builds the authorization endpoint redirect URL with PKCE S256.
func BuildOIDCAuthURL(disc OIDCDiscovery, clientID, redirectURI, scopes, state, nonce, challenge string) (string, error) {
	u, err := url.Parse(disc.AuthorizationEndpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	if strings.TrimSpace(scopes) == "" {
		scopes = "openid profile email"
	}
	q.Set("scope", scopes)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// OIDCUserInfo holds minimal user claims extracted from userinfo / id_token.
type OIDCUserInfo struct {
	Sub               string `json:"sub"`
	Email             string `json:"email"`
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
}

// ExchangeOIDCCode exchanges an auth code for tokens and loads user identity claims.
func ExchangeOIDCCode(ctx context.Context, client *http.Client, disc OIDCDiscovery, clientID, clientSecret, code, redirectURI, codeVerifier string) (OIDCUserInfo, error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)
	form.Set("client_id", clientID)
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	if codeVerifier != "" {
		form.Set("code_verifier", codeVerifier)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, disc.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return OIDCUserInfo{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return OIDCUserInfo{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if resp.StatusCode >= 400 {
		return OIDCUserInfo{}, fmt.Errorf("oidc token HTTP %d: %s", resp.StatusCode, string(body))
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return OIDCUserInfo{}, err
	}
	// Prefer userinfo endpoint when available
	if disc.UserinfoEndpoint != "" && tok.AccessToken != "" {
		ureq, _ := http.NewRequestWithContext(ctx, http.MethodGet, disc.UserinfoEndpoint, nil)
		ureq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		if uresp, uerr := client.Do(ureq); uerr == nil {
			defer uresp.Body.Close()
			if uresp.StatusCode < 400 {
				var ui OIDCUserInfo
				if json.NewDecoder(io.LimitReader(uresp.Body, 64<<10)).Decode(&ui) == nil && ui.Sub != "" {
					return ui, nil
				}
			}
		}
	}
	// Fallback: decode JWT payload of id_token (from trusted TLS token endpoint response)
	parts := strings.Split(tok.IDToken, ".")
	if len(parts) == 3 {
		payload, derr := base64.RawURLEncoding.DecodeString(parts[1])
		if derr == nil {
			var ui OIDCUserInfo
			if json.Unmarshal(payload, &ui) == nil && ui.Sub != "" {
				return ui, nil
			}
		}
	}
	return OIDCUserInfo{}, errors.New("oidc response did not provide a valid subject claim")
}
