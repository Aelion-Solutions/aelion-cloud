package netutil

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// HostResolver resolves a hostname to IP addresses (satisfied by *net.Resolver).
type HostResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// SafeDialOptions configures DNS-rebinding-safe outbound dialing.
type SafeDialOptions struct {
	// AllowPrivate permits RFC1918, loopback, ULA, and CGNAT targets when an
	// operator explicitly opts in (for example, self-hosted MinIO on a private
	// network). Cloud metadata endpoints, link-local ranges, unspecified
	// addresses, multicast, and reserved ranges are ALWAYS blocked.
	AllowPrivate bool
	// Timeout defaults to 15s when zero.
	Timeout time.Duration
	// KeepAlive defaults to 30s when zero.
	KeepAlive time.Duration
	// Resolver defaults to net.DefaultResolver when nil.
	Resolver HostResolver
}

// ValidatePublicHTTPURL rejects non-http(s) URLs and hosts that resolve to
// loopback, link-local, private, or otherwise non-public addresses (SSRF guard).
func ValidatePublicHTTPURL(raw string) error {
	_, err := ValidateHTTPURL(raw, false)
	return err
}

// ValidateHTTPURL parses raw as an http(s) URL and validates its host against
// the SSRF policy (blocking private/loopback unless allowPrivate is true, and
// always blocking cloud metadata, link-local, unspecified, and reserved ranges).
func ValidateHTTPURL(raw string, allowPrivate bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("URL must use http or https scheme, got %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("URL has empty host")
	}
	if err := ValidateHost(host, allowPrivate); err != nil {
		return nil, err
	}
	return u, nil
}

// ValidatePublicHost reports whether host (name or literal IP) is safe for
// server-side fetches. Hostnames are resolved; any non-public address fails.
func ValidatePublicHost(host string) error {
	return ValidateHost(host, false)
}

// ValidateHost validates a hostname or literal IP using net.DefaultResolver.
func ValidateHost(host string, allowPrivate bool) error {
	return ValidateHostWithResolver(context.Background(), host, allowPrivate, nil)
}

// ValidateHostWithResolver validates a hostname or literal IP using resolver
// (or net.DefaultResolver when nil). Every resolved address must be allowed.
func ValidateHostWithResolver(ctx context.Context, host string, allowPrivate bool, resolver HostResolver) error {
	_, err := resolveAndValidateHost(ctx, host, allowPrivate, resolver)
	return err
}

func resolveAndValidateHost(ctx context.Context, host string, allowPrivate bool, resolver HostResolver) ([]net.IP, error) {
	host = strings.TrimSpace(host)
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	if host == "" {
		return nil, fmt.Errorf("empty host")
	}
	if isForbiddenHostname(host, allowPrivate) {
		return nil, fmt.Errorf("host %q is not allowed", host)
	}

	if ip := net.ParseIP(host); ip != nil {
		if err := ValidateIP(ip, allowPrivate); err != nil {
			return nil, fmt.Errorf("host %q: %w", host, err)
		}
		return []net.IP{ip}, nil
	}

	if resolver == nil {
		resolver = net.DefaultResolver
	}
	addrs, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve host %q: %w", host, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("host %q resolved to no addresses", host)
	}

	ips := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		if err := ValidateIP(a.IP, allowPrivate); err != nil {
			return nil, fmt.Errorf("host %q: %w", host, err)
		}
		ips = append(ips, a.IP)
	}
	return ips, nil
}

func isForbiddenHostname(host string, allowPrivate bool) bool {
	lower := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if lower == "" {
		return true
	}
	// Cloud metadata hostnames are always blocked regardless of allowPrivate.
	switch lower {
	case "metadata.google.internal",
		"metadata.goog",
		"metadata.azure.com",
		"instance-data",
		"instance-data.ec2.internal":
		return true
	}
	if strings.HasSuffix(lower, ".metadata.google.internal") {
		return true
	}
	if !allowPrivate && (lower == "localhost" || strings.HasSuffix(lower, ".localhost")) {
		return true
	}
	return false
}

// IsCloudMetadataIP reports whether ip is a well-known cloud instance metadata
// address (AWS/GCP/Azure/DigitalOcean/Oracle/Alibaba IMDS).
func IsCloudMetadataIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 169.254.0.0/16 (IMDSv1/v2 169.254.169.254, ECS 169.254.170.2, etc.)
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		// Alibaba Cloud metadata 100.100.100.200
		if ip4[0] == 100 && ip4[1] == 100 && ip4[2] == 100 && ip4[3] == 200 {
			return true
		}
		// Oracle Cloud metadata 192.0.0.192
		if ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0 && ip4[3] == 192 {
			return true
		}
		return false
	}
	// AWS IPv6 IMDS fd00:ec2::254
	return ip.Equal(awsIPv6MetadataIP)
}

var (
	awsIPv6MetadataIP = net.ParseIP("fd00:ec2::254")
	ipv6DiscardNet    = mustParseCIDR("100::/64")
	ipv6NAT64WellNet  = mustParseCIDR("64:ff9b::/96")
	ipv6NAT64LocalNet = mustParseCIDR("64:ff9b:1::/48")
)

func mustParseCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// IsPublicIP reports whether ip is globally routable (not loopback, private,
// link-local, CGNAT, multicast, unspecified, benchmarking, or reserved).
func IsPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	if IsCloudMetadataIP(ip) {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 0.0.0.0/8 ("this network", routes to loopback on Linux)
		if ip4[0] == 0 {
			return false
		}
		// 100.64.0.0/10 shared address space (CGNAT)
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return false
		}
		// 192.0.0.0/24 IETF protocol assignments
		if ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0 {
			return false
		}
		// 198.18.0.0/15 benchmarking
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return false
		}
		// 240.0.0.0/4 reserved & limited broadcast 255.255.255.255
		if ip4[0] >= 240 {
			return false
		}
		return true
	}
	if ipv6DiscardNet.Contains(ip) || ipv6NAT64WellNet.Contains(ip) || ipv6NAT64LocalNet.Contains(ip) {
		return false
	}
	return true
}

func isPublicIP(ip net.IP) bool {
	return IsPublicIP(ip)
}

// ValidateIP checks whether ip is permitted under the SSRF policy.
// Even when allowPrivate is true, cloud metadata, link-local, unspecified,
// multicast, NAT64, and reserved IP ranges remain blocked.
func ValidateIP(ip net.IP, allowPrivate bool) error {
	if ip == nil {
		return errors.New("empty IP address")
	}
	if IsCloudMetadataIP(ip) {
		return fmt.Errorf("address %s is a blocked cloud metadata endpoint", ip.String())
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() ||
		ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return fmt.Errorf("address %s is not allowed", ip.String())
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 0 || ip4[0] >= 240 {
			return fmt.Errorf("address %s is in a reserved range", ip.String())
		}
	} else if ipv6NAT64WellNet.Contains(ip) || ipv6NAT64LocalNet.Contains(ip) || ipv6DiscardNet.Contains(ip) {
		return fmt.Errorf("address %s is in a blocked IPv6 range", ip.String())
	}
	if !allowPrivate && !IsPublicIP(ip) {
		return fmt.Errorf("resolves to a non-public address")
	}
	return nil
}

// SafeDialContext returns a DialContext function that resolves the host once,
// validates every resolved IP against the SSRF policy, and dials only the
// pinned validated IP address (eliminating DNS-rebinding TOCTOU races).
func SafeDialContext(opts SafeDialOptions) func(ctx context.Context, network, addr string) (net.Conn, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	keepAlive := opts.KeepAlive
	if keepAlive <= 0 {
		keepAlive = 30 * time.Second
	}

	dialer := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: keepAlive,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("invalid dial address %q: %w", address, err)
			}
			ip := net.ParseIP(host)
			return ValidateIP(ip, opts.AllowPrivate)
		},
	}

	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid address %q: %w", addr, err)
		}
		ips, err := resolveAndValidateHost(ctx, host, opts.AllowPrivate, opts.Resolver)
		if err != nil {
			return nil, err
		}

		var lastErr error
		for _, ip := range ips {
			target := net.JoinHostPort(ip.String(), port)
			conn, dialErr := dialer.DialContext(ctx, network, target)
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("failed to dial %q", addr)
	}
}

// SafeHTTPTransport returns an *http.Transport wired with SafeDialContext.
func SafeHTTPTransport(opts SafeDialOptions) *http.Transport {
	return &http.Transport{
		DialContext:           SafeDialContext(opts),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
}

// SafeRedirectTransport wraps an http.RoundTripper to reject unsafe redirect
// Location targets (non-http(s) schemes, https->http downgrades, or hosts
// forbidden by the SSRF policy) before the caller's http.Client follows them.
type SafeRedirectTransport struct {
	Base         http.RoundTripper
	AllowPrivate bool
	Resolver     HostResolver
}

func (t *SafeRedirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = SafeHTTPTransport(SafeDialOptions{AllowPrivate: t.AllowPrivate, Resolver: t.Resolver})
	}
	resp, err := base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if loc := strings.TrimSpace(resp.Header.Get("Location")); loc != "" {
			if err := validateRedirectTarget(req.Context(), req.URL, loc, t.AllowPrivate, t.Resolver); err != nil {
				_ = resp.Body.Close()
				return nil, err
			}
		}
	}
	return resp, nil
}

func validateRedirectTarget(ctx context.Context, baseURL *url.URL, location string, allowPrivate bool, resolver HostResolver) error {
	ref, err := url.Parse(location)
	if err != nil {
		return fmt.Errorf("invalid redirect location: %w", err)
	}
	target := ref
	if baseURL != nil {
		target = baseURL.ResolveReference(ref)
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return fmt.Errorf("blocked redirect to unsafe scheme %q", target.Scheme)
	}
	if baseURL != nil && baseURL.Scheme == "https" && target.Scheme != "https" {
		return fmt.Errorf("blocked redirect downgrade from https to %s", target.Scheme)
	}
	if err := ValidateHostWithResolver(ctx, target.Hostname(), allowPrivate, resolver); err != nil {
		return fmt.Errorf("blocked redirect target: %w", err)
	}
	return nil
}
