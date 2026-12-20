package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"panel/internal/server/proxyhttp"
)

const manifestAcceptHeader = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

// ImageRef represents a parsed container image reference suitable for Registry v2 lookups.
type ImageRef struct {
	Raw            string
	Registry       string // e.g. registry-1.docker.io, ghcr.io, registry.example.com:5000
	MatchHost      string // host used when matching saved docker_registries rows
	Repository     string // e.g. library/nginx, lqqai/panel
	Reference      string // tag or sha256 digest
	IsDigestPinned bool
}

// ContainerImageUpdate describes the remote digest comparison result for a single container.
type ContainerImageUpdate struct {
	ContainerID     string `json:"container_id"`
	ContainerName   string `json:"container_name"`
	Image           string `json:"image"`
	LocalDigest     string `json:"local_digest,omitempty"`
	RemoteDigest    string `json:"remote_digest,omitempty"`
	Status          string `json:"status"` // update_available | up_to_date | pinned | error
	UpdateAvailable bool   `json:"update_available"`
	Error           string `json:"error,omitempty"`
	CheckedAt       int64  `json:"checked_at"`
}

// ParseImageRef parses Docker image references into Registry v2 components.
func ParseImageRef(raw string) (ImageRef, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ImageRef{}, errors.New("empty image reference")
	}
	if strings.HasPrefix(s, "sha256:") {
		return ImageRef{}, errors.New("container is running an untagged local image ID")
	}
	out := ImageRef{Raw: s}
	ref := s
	if idx := strings.IndexByte(ref, '@'); idx >= 0 {
		out.IsDigestPinned = true
		out.Reference = strings.TrimSpace(ref[idx+1:])
		ref = ref[:idx]
		if !strings.HasPrefix(out.Reference, "sha256:") {
			return ImageRef{}, fmt.Errorf("unsupported digest reference: %s", out.Reference)
		}
	} else {
		// Split tag only if ':' occurs after the last '/'.
		lastSlash := strings.LastIndexByte(ref, '/')
		lastColon := strings.LastIndexByte(ref, ':')
		if lastColon > lastSlash {
			out.Reference = strings.TrimSpace(ref[lastColon+1:])
			ref = ref[:lastColon]
		} else {
			out.Reference = "latest"
		}
	}
	if ref == "" {
		return ImageRef{}, errors.New("missing image repository")
	}

	firstSlash := strings.IndexByte(ref, '/')
	if firstSlash < 0 {
		out.Registry = "registry-1.docker.io"
		out.MatchHost = "docker.io"
		out.Repository = "library/" + ref
		return out, nil
	}
	firstSeg := ref[:firstSlash]
	rest := ref[firstSlash+1:]
	if strings.Contains(firstSeg, ".") || strings.Contains(firstSeg, ":") || firstSeg == "localhost" {
		out.MatchHost = strings.ToLower(firstSeg)
		if out.MatchHost == "docker.io" || out.MatchHost == "index.docker.io" || out.MatchHost == "registry-1.docker.io" {
			out.Registry = "registry-1.docker.io"
			out.MatchHost = "docker.io"
			if !strings.Contains(rest, "/") {
				rest = "library/" + rest
			}
		} else {
			out.Registry = strings.ToLower(firstSeg)
		}
		out.Repository = rest
	} else {
		out.Registry = "registry-1.docker.io"
		out.MatchHost = "docker.io"
		out.Repository = ref
	}
	if out.Repository == "" {
		return ImageRef{}, errors.New("missing image repository")
	}
	return out, nil
}

var reAuthParam = regexp.MustCompile(`([a-zA-Z]+)="([^"]*)"`)

type bearerChallenge struct {
	Realm   string
	Service string
	Scope   string
}

func parseBearerChallenge(header string) (bearerChallenge, bool) {
	h := strings.TrimSpace(header)
	if len(h) < 7 || !strings.EqualFold(h[:7], "Bearer ") {
		return bearerChallenge{}, false
	}
	var ch bearerChallenge
	for _, m := range reAuthParam.FindAllStringSubmatch(h[7:], -1) {
		switch strings.ToLower(m[1]) {
		case "realm":
			ch.Realm = m[2]
		case "service":
			ch.Service = m[2]
		case "scope":
			ch.Scope = m[2]
		}
	}
	if ch.Realm == "" {
		return bearerChallenge{}, false
	}
	return ch, true
}

func (m *Manager) lookupRegistryCreds(matchHost string) (user, pass string) {
	if m == nil || m.st == nil || m.st.DB == nil || matchHost == "" {
		return "", ""
	}
	rows, err := m.st.DB.Query(`SELECT registry_url, username, password_enc FROM docker_registries WHERE is_mirror=0`)
	if err != nil {
		return "", ""
	}
	defer rows.Close()
	target := strings.ToLower(matchHost)
	for rows.Next() {
		var rawURL, u, pwEnc string
		if rows.Scan(&rawURL, &u, &pwEnc) != nil {
			continue
		}
		host := strings.ToLower(strings.TrimSpace(rawURL))
		if parsed, perr := url.Parse(rawURL); perr == nil && parsed.Host != "" {
			host = strings.ToLower(parsed.Host)
		}
		if host == "index.docker.io" || host == "registry-1.docker.io" {
			host = "docker.io"
		}
		if host == target || (target == "docker.io" && host == "docker.io") {
			pw, _ := m.st.Vault.Decrypt(pwEnc)
			return strings.TrimSpace(u), pw
		}
	}
	return "", ""
}

func fetchBearerToken(ctx context.Context, client *http.Client, ch bearerChallenge, user, pass string) (string, error) {
	ru, err := url.Parse(ch.Realm)
	if err != nil || strings.ToLower(ru.Scheme) != "https" || ru.Host == "" {
		return "", errors.New("registry auth realm must be https")
	}
	q := ru.Query()
	if ch.Service != "" {
		q.Set("service", ch.Service)
	}
	if ch.Scope != "" {
		q.Set("scope", ch.Scope)
	}
	ru.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ru.String(), nil)
	if err != nil {
		return "", err
	}
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("registry token status %d", resp.StatusCode)
	}
	var parsed struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	tok := strings.TrimSpace(parsed.Token)
	if tok == "" {
		tok = strings.TrimSpace(parsed.AccessToken)
	}
	if tok == "" {
		return "", errors.New("empty bearer token")
	}
	return tok, nil
}

func isManifestListType(ct string) bool {
	ct = strings.ToLower(ct)
	return strings.Contains(ct, "manifest.list.v2+json") || strings.Contains(ct, "image.index.v1+json")
}

// resolveRemoteDigests fetches the remote manifest digest (and, for multi-arch lists,
// the child digest matching linux/<arch>) from a Docker Registry v2 endpoint.
func resolveRemoteDigests(
	ctx context.Context,
	client *http.Client,
	scheme string,
	ref ImageRef,
	arch string,
	user, pass string,
) (topDigest string, platformDigest string, err error) {
	if scheme == "" {
		scheme = "https"
	}
	manifestURL := fmt.Sprintf("%s://%s/v2/%s/manifests/%s", scheme, ref.Registry, ref.Repository, url.PathEscape(ref.Reference))
	doManifest := func(method, bearer string) (*http.Response, error) {
		req, rerr := http.NewRequestWithContext(ctx, method, manifestURL, nil)
		if rerr != nil {
			return nil, rerr
		}
		req.Header.Set("Accept", manifestAcceptHeader)
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		} else if user != "" {
			req.SetBasicAuth(user, pass)
		}
		return client.Do(req)
	}

	bearer := ""
	resp, err := doManifest(http.MethodHead, "")
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		authHdr := resp.Header.Get("WWW-Authenticate")
		_ = resp.Body.Close()
		ch, ok := parseBearerChallenge(authHdr)
		if !ok {
			return "", "", errors.New("registry authentication required")
		}
		tok, terr := fetchBearerToken(ctx, client, ch, user, pass)
		if terr != nil {
			return "", "", terr
		}
		bearer = tok
		resp, err = doManifest(http.MethodHead, bearer)
		if err != nil {
			return "", "", err
		}
	}
	if resp.StatusCode >= 300 {
		code := resp.StatusCode
		_ = resp.Body.Close()
		return "", "", fmt.Errorf("registry returned %d", code)
	}
	topDigest = strings.TrimSpace(resp.Header.Get("Docker-Content-Digest"))
	ct := resp.Header.Get("Content-Type")
	_ = resp.Body.Close()

	if topDigest == "" {
		return "", "", errors.New("registry did not return Docker-Content-Digest")
	}

	if isManifestListType(ct) {
		gResp, gerr := doManifest(http.MethodGet, bearer)
		if gerr == nil {
			defer gResp.Body.Close()
			if gResp.StatusCode < 300 {
				body, _ := io.ReadAll(io.LimitReader(gResp.Body, 1<<20))
				var list struct {
					Manifests []struct {
						Digest   string `json:"digest"`
						Platform struct {
							OS           string `json:"os"`
							Architecture string `json:"architecture"`
						} `json:"platform"`
					} `json:"manifests"`
				}
				if json.Unmarshal(body, &list) == nil {
					for _, mf := range list.Manifests {
						if strings.EqualFold(mf.Platform.OS, "linux") && strings.EqualFold(mf.Platform.Architecture, arch) {
							platformDigest = strings.TrimSpace(mf.Digest)
							break
						}
					}
				}
			}
		}
	}
	return topDigest, platformDigest, nil
}

func extractRepoDigests(repoDigests []string) []string {
	out := make([]string, 0, len(repoDigests))
	for _, rd := range repoDigests {
		if idx := strings.IndexByte(rd, '@'); idx >= 0 {
			d := strings.TrimSpace(rd[idx+1:])
			if d != "" {
				out = append(out, d)
			}
		}
	}
	return out
}

func digestInSet(target string, set []string) bool {
	if target == "" {
		return false
	}
	for _, s := range set {
		if strings.EqualFold(s, target) {
			return true
		}
	}
	return false
}

func (m *Manager) containerImageIDMap() map[string]string {
	mp := make(map[string]string)
	if !m.Available() {
		return mp
	}
	if runtime.GOOS == "windows" {
		out, err := exec.Command("docker", "ps", "-a", "--format", "{{.ID}}|{{.Image}}").Output()
		if err != nil {
			return mp
		}
		for _, ln := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if p := strings.SplitN(strings.TrimSpace(ln), "|", 2); len(p) == 2 {
				mp[p[0]] = p[1]
			}
		}
		return mp
	}
	b, code, err := m.apiReq("GET", "/containers/json?all=true", nil)
	if err != nil || code >= 400 {
		return mp
	}
	var raw []struct {
		ID      string `json:"Id"`
		ImageID string `json:"ImageID"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return mp
	}
	for _, c := range raw {
		id := c.ID
		if len(id) > 12 {
			id = id[:12]
		}
		if c.ImageID != "" {
			mp[id] = c.ImageID
		}
	}
	return mp
}

func (m *Manager) localImageDigests(imageRefOrID string) []string {
	ref := strings.TrimSpace(imageRefOrID)
	if ref == "" || !m.Available() {
		return nil
	}
	if runtime.GOOS == "windows" {
		out, err := exec.Command("docker", "image", "inspect", "--format", "{{json .RepoDigests}}", ref).Output()
		if err != nil {
			return nil
		}
		var rds []string
		if json.Unmarshal(out, &rds) != nil {
			return nil
		}
		return extractRepoDigests(rds)
	}
	b, code, err := m.apiReq("GET", "/images/"+url.PathEscape(ref)+"/json", nil)
	if err != nil || code >= 400 {
		return nil
	}
	var raw struct {
		RepoDigests []string `json:"RepoDigests"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return nil
	}
	return extractRepoDigests(raw.RepoDigests)
}

// CheckContainerImageUpdates compares each container's local RepoDigests against remote Registry v2 manifests.
func (m *Manager) CheckContainerImageUpdates(ctx context.Context, containers []ContainerSummary) []ContainerImageUpdate {
	now := time.Now().Unix()
	results := make([]ContainerImageUpdate, len(containers))
	if len(containers) == 0 {
		return results
	}

	type remoteResult struct {
		top      string
		platform string
		err      error
	}

	imgIDMap := m.containerImageIDMap()
	uniqueRefs := make(map[string]ImageRef)
	parsedPerIdx := make([]ImageRef, len(containers))
	parseErrs := make([]error, len(containers))

	for i, c := range containers {
		ref, err := ParseImageRef(c.Image)
		parsedPerIdx[i] = ref
		parseErrs[i] = err
		if err == nil && !ref.IsDigestPinned {
			uniqueRefs[ref.Raw] = ref
		}
	}

	remoteCache := make(map[string]remoteResult, len(uniqueRefs))
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	sem := make(chan struct{}, 4)
	client := proxyhttp.SafeClient(m.st, 10*time.Second)

	for key, ref := range uniqueRefs {
		wg.Add(1)
		go func(k string, r ImageRef) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				remoteCache[k] = remoteResult{err: ctx.Err()}
				mu.Unlock()
				return
			}
			rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			user, pass := m.lookupRegistryCreds(r.MatchHost)
			top, plat, err := resolveRemoteDigests(rctx, client, "https", r, runtime.GOARCH, user, pass)
			mu.Lock()
			remoteCache[k] = remoteResult{top: top, platform: plat, err: err}
			mu.Unlock()
		}(key, ref)
	}
	wg.Wait()

	for i, c := range containers {
		item := ContainerImageUpdate{
			ContainerID:   c.ID,
			ContainerName: c.Name,
			Image:         c.Image,
			CheckedAt:     now,
		}
		if parseErrs[i] != nil {
			item.Status = "error"
			item.Error = parseErrs[i].Error()
			results[i] = item
			continue
		}
		ref := parsedPerIdx[i]
		if ref.IsDigestPinned {
			item.Status = "pinned"
			item.LocalDigest = ref.Reference
			item.RemoteDigest = ref.Reference
			results[i] = item
			continue
		}
		inspectKey := c.Image
		if exactID := imgIDMap[c.ID]; exactID != "" {
			inspectKey = exactID
		}
		localDigests := m.localImageDigests(inspectKey)
		if len(localDigests) > 0 {
			item.LocalDigest = localDigests[0]
		}
		rr := remoteCache[ref.Raw]
		if rr.err != nil {
			item.Status = "error"
			item.Error = rr.err.Error()
			results[i] = item
			continue
		}
		item.RemoteDigest = rr.top
		if digestInSet(rr.top, localDigests) || digestInSet(rr.platform, localDigests) {
			item.Status = "up_to_date"
			item.UpdateAvailable = false
		} else {
			item.Status = "update_available"
			item.UpdateAvailable = true
		}
		results[i] = item
	}
	return results
}
