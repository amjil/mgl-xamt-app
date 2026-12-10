package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var (
	ErrUnsafeURL = errors.New("unsafe_target_url")
	cgnatPrefix  = netip.MustParsePrefix("100.64.0.0/10")
)

// ValidateURL performs syntactic scheme/host checks before making an outbound request.
func ValidateURL(rawURL string, allowPrivate bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return nil, ErrUnsafeURL
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(allowPrivate && scheme == "http") {
		return nil, ErrUnsafeURL
	}
	if u.User != nil {
		return nil, ErrUnsafeURL
	}
	return u, nil
}

// NewSafeClient returns an HTTP client that pins TCP connections to validated
// public IPs and re-validates every redirect hop.
func NewSafeClient(timeout time.Duration, allowPrivate bool) *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	transport := &http.Transport{
		Proxy: nil, // Never inherit ambient proxies for SSRF-sensitive traffic
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrUnsafeURL, err)
			}

			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				return nil, fmt.Errorf("dns lookup failed: %w", err)
			}

			var safeIP netip.Addr
			for _, ip := range ips {
				ip = ip.Unmap()
				if allowPrivate || isPublicAddr(ip) {
					safeIP = ip
					break
				}
			}
			if !safeIP.IsValid() {
				return nil, ErrUnsafeURL
			}

			// Pin the dial directly to the verified IP to prevent DNS rebinding
			pinned := net.JoinHostPort(safeIP.String(), port)
			return dialer.DialContext(ctx, network, pinned)
		},
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			if _, err := ValidateURL(req.URL.String(), allowPrivate); err != nil {
				return err
			}
			return nil
		},
	}
}

func isPublicAddr(ip netip.Addr) bool {
	if !ip.IsValid() ||
		ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return false
	}
	if ip.Is4() && cgnatPrefix.Contains(ip) {
		return false
	}
	return true
}
