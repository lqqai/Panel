package proxyhttp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"

	"panel/internal/store"
)

var (
	trMu          sync.RWMutex
	trCache       = make(map[string]*http.Transport)
	badProxyWarn  = make(map[string]bool)
	directDefault = cloneDefaultTransport()

	aliyunMetadataIP = net.ParseIP("100.100.100.200")
	awsIMDSv6IP      = net.ParseIP("fd00:ec2::254")
)

func cloneDefaultTransport() *http.Transport {
	if dt, ok := http.DefaultTransport.(*http.Transport); ok && dt != nil {
		return dt.Clone()
	}
	return &http.Transport{
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

func getTransportForProxy(rawProxy string) *http.Transport {
	rawProxy = strings.TrimSpace(rawProxy)
	if rawProxy == "" {
		return directDefault
	}
	trMu.RLock()
	tr, ok := trCache[rawProxy]
	trMu.RUnlock()
	if ok {
		return tr
	}

	u, err := url.Parse(rawProxy)
	if err != nil || u.Scheme == "" || u.Host == "" {
		trMu.Lock()
		if !badProxyWarn[rawProxy] {
			badProxyWarn[rawProxy] = true
			log.Printf("[PROXY] invalid outbound_proxy %q: falling back to direct", rawProxy)
		}
		trMu.Unlock()
		return directDefault
	}

	built := cloneDefaultTransport()
	scheme := strings.ToLower(u.Scheme)
	switch {
	case strings.HasPrefix(scheme, "socks5"):
		dialer, serr := proxy.FromURL(u, proxy.Direct)
		if serr != nil {
			trMu.Lock()
			if !badProxyWarn[rawProxy] {
				badProxyWarn[rawProxy] = true
				log.Printf("[PROXY] socks5 proxy init error (%v): falling back to direct", serr)
			}
			trMu.Unlock()
			return directDefault
		}
		if cd, ok := dialer.(proxy.ContextDialer); ok {
			built.DialContext = cd.DialContext
		}
	case scheme == "http" || scheme == "https":
		built.Proxy = http.ProxyURL(u)
	default:
		trMu.Lock()
		if !badProxyWarn[rawProxy] {
			badProxyWarn[rawProxy] = true
			log.Printf("[PROXY] unsupported proxy scheme %q: falling back to direct", scheme)
		}
		trMu.Unlock()
		return directDefault
	}

	trMu.Lock()
	if existing, ok := trCache[rawProxy]; ok {
		trMu.Unlock()
		return existing
	}
	if len(trCache) >= 16 {
		for k, old := range trCache {
			old.CloseIdleConnections()
			delete(trCache, k)
			if len(trCache) < 12 {
				break
			}
		}
	}
	trCache[rawProxy] = built
	trMu.Unlock()
	return built
}

// ClientDirect builds an *http.Client that always connects directly without outbound_proxy.
func ClientDirect(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &http.Client{Timeout: timeout, Transport: directDefault}
}

// Client builds an *http.Client honoring settings.outbound_proxy (http://, https://, socks5://, socks5h://).
func Client(st *store.Store, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	rawProxy := ""
	if st != nil {
		rawProxy = strings.TrimSpace(st.GetSetting("outbound_proxy"))
	}
	return &http.Client{Timeout: timeout, Transport: getTransportForProxy(rawProxy)}
}

// IsBlockedMetadataIP reports whether ip points to a cloud metadata, link-local, unspecified, or multicast address.
func IsBlockedMetadataIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if aliyunMetadataIP != nil && ip.Equal(aliyunMetadataIP) {
		return true
	}
	if awsIMDSv6IP != nil && ip.Equal(awsIMDSv6IP) {
		return true
	}
	return false
}

// IsPrivateOrLoopbackIP reports whether ip belongs to loopback or RFC1918/ULA private ranges.
func IsPrivateOrLoopbackIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate()
}

// BlockPrivateOutbound reads settings.block_private_outbound (default false).
func BlockPrivateOutbound(st *store.Store) bool {
	if st == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(st.GetSetting("block_private_outbound")), "true")
}

// ValidateOutboundHost rejects well-known cloud metadata hostnames and disallowed IP literals.
func ValidateOutboundHost(host string, blockPrivate bool) error {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	h = strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
	if h == "" {
		return errors.New("outbound host is empty")
	}
	switch h {
	case "metadata.google.internal", "metadata.goog", "instance-data", "169.254.169.254", "100.100.100.200", "fd00:ec2::254":
		return fmt.Errorf("disallowed cloud metadata host: %s", host)
	}
	if ip := net.ParseIP(h); ip != nil {
		if IsBlockedMetadataIP(ip) {
			return fmt.Errorf("disallowed metadata or link-local IP: %s", ip.String())
		}
		if blockPrivate && IsPrivateOrLoopbackIP(ip) {
			return fmt.Errorf("disallowed private or loopback IP: %s", ip.String())
		}
	}
	return nil
}

// SafeDialContext resolves hostnames first, validates every resolved IP, and dials only the validated IP literal
// to prevent DNS rebinding and cloud metadata SSRF.
func SafeDialContext(blockPrivate bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	baseDialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid outbound address %q: %w", addr, err)
		}
		if err := ValidateOutboundHost(host, blockPrivate); err != nil {
			return nil, err
		}
		if ip := net.ParseIP(strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")); ip != nil {
			return baseDialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		}
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(addrs) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %s", host)
		}
		for _, a := range addrs {
			if IsBlockedMetadataIP(a.IP) {
				return nil, fmt.Errorf("host %s resolves to disallowed metadata/link-local IP %s", host, a.IP.String())
			}
			if blockPrivate && IsPrivateOrLoopbackIP(a.IP) {
				return nil, fmt.Errorf("host %s resolves to disallowed private/loopback IP %s", host, a.IP.String())
			}
		}
		var lastErr error
		for _, a := range addrs {
			conn, derr := baseDialer.DialContext(ctx, network, net.JoinHostPort(a.IP.String(), port))
			if derr == nil {
				return conn, nil
			}
			lastErr = derr
		}
		return nil, lastErr
	}
}

type validatedRoundTripper struct {
	base         http.RoundTripper
	blockPrivate bool
}

func (rt *validatedRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req != nil && req.URL != nil {
		if err := ValidateOutboundHost(req.URL.Hostname(), rt.blockPrivate); err != nil {
			return nil, err
		}
	}
	return rt.base.RoundTrip(req)
}

// SafeClient builds an *http.Client that blocks cloud metadata / link-local targets (and private/loopback targets
// when settings.block_private_outbound=true) at dial time (or pre-request when routed through an outbound proxy).
func SafeClient(st *store.Store, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	rawProxy := ""
	if st != nil {
		rawProxy = strings.TrimSpace(st.GetSetting("outbound_proxy"))
	}
	blockPrivate := BlockPrivateOutbound(st)
	baseTr := getTransportForProxy(rawProxy).Clone()
	if rawProxy == "" || (baseTr.Proxy == nil && !strings.HasPrefix(strings.ToLower(rawProxy), "socks5")) {
		baseTr.DialContext = SafeDialContext(blockPrivate)
		return &http.Client{Timeout: timeout, Transport: baseTr}
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &validatedRoundTripper{
			base:         baseTr,
			blockPrivate: blockPrivate,
		},
	}
}
