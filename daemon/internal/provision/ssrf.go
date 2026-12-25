package provision

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"syscall"
	"time"
)

type hostResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// checkDownloadHost validates that a URL host is safe for outbound fetches.
// Tests may replace this to allow httptest loopback servers.
var (
	checkDownloadHost              = validatePublicDownloadHost
	downloadResolver  hostResolver = net.DefaultResolver
)

var (
	awsIPv6MetadataIP = net.ParseIP("fd00:ec2::254")
	ipv6DiscardNet    = mustParseDownloadCIDR("100::/64")
	ipv6NAT64WellNet  = mustParseDownloadCIDR("64:ff9b::/96")
	ipv6NAT64LocalNet = mustParseDownloadCIDR("64:ff9b:1::/48")
)

func mustParseDownloadCIDR(cidr string) *net.IPNet {
	_, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		panic(err)
	}
	return ipNet
}

func validateDownloadURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid download URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("download URL must use http or https scheme, got %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("download URL has empty host")
	}
	return checkDownloadHost(host)
}

func validatePublicDownloadHost(host string) error {
	_, err := resolvePublicDownloadHost(context.Background(), host, downloadResolver)
	return err
}

func resolvePublicDownloadHost(ctx context.Context, host string, resolver hostResolver) ([]net.IP, error) {
	host = strings.TrimSpace(host)
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	if host == "" {
		return nil, fmt.Errorf("empty host")
	}
	if isForbiddenDownloadHostname(host) {
		return nil, fmt.Errorf("download host %q is not allowed", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicDownloadIP(ip) {
			return nil, fmt.Errorf("download host %q is not a public address", host)
		}
		return []net.IP{ip}, nil
	}
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	addrs, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve download host %q: %w", host, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("download host %q resolved to no addresses", host)
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		if !isPublicDownloadIP(a.IP) {
			return nil, fmt.Errorf("download host %q resolves to a non-public address", host)
		}
		ips = append(ips, a.IP)
	}
	return ips, nil
}

func isForbiddenDownloadHostname(host string) bool {
	lower := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if lower == "" {
		return true
	}
	switch lower {
	case "localhost",
		"metadata.google.internal",
		"metadata.goog",
		"metadata.azure.com",
		"instance-data",
		"instance-data.ec2.internal":
		return true
	}
	return strings.HasSuffix(lower, ".localhost") ||
		strings.HasSuffix(lower, ".metadata.google.internal")
}

func isCloudMetadataDownloadIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		if ip4[0] == 100 && ip4[1] == 100 && ip4[2] == 100 && ip4[3] == 200 {
			return true
		}
		if ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0 && ip4[3] == 192 {
			return true
		}
		return false
	}
	return ip.Equal(awsIPv6MetadataIP)
}

func isPublicDownloadIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	if isCloudMetadataDownloadIP(ip) {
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
		// 240.0.0.0/4 reserved & limited broadcast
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

func isDefaultDownloadHostChecker() bool {
	if checkDownloadHost == nil {
		return false
	}
	return reflect.ValueOf(checkDownloadHost).Pointer() == reflect.ValueOf(validatePublicDownloadHost).Pointer()
}

// safeDownloadDialContext prevents DNS-rebinding TOCTOU attacks by resolving the
// target host once, validating every returned IP against isPublicDownloadIP, and
// dialing only the pinned validated IP with a socket-level Control guard.
func safeDownloadDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("invalid dial address %q: %w", addr, err)
	}
	if !isDefaultDownloadHostChecker() {
		if err := checkDownloadHost(host); err != nil {
			return nil, err
		}
		d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
		return d.DialContext(ctx, network, addr)
	}
	return dialValidatedPublicHost(ctx, network, host, port, downloadResolver)
}

func dialValidatedPublicHost(ctx context.Context, network, host, port string, resolver hostResolver) (net.Conn, error) {
	ips, err := resolvePublicDownloadHost(ctx, host, resolver)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			h, _, splitErr := net.SplitHostPort(address)
			if splitErr != nil {
				return fmt.Errorf("invalid dial address %q: %w", address, splitErr)
			}
			ip := net.ParseIP(h)
			if !isPublicDownloadIP(ip) {
				return fmt.Errorf("download target %q is not a public address", h)
			}
			return nil
		},
	}
	var lastErr error
	for _, ip := range ips {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("failed to dial %q", host)
}

func newSafeDownloadTransport() *http.Transport {
	return &http.Transport{
		DialContext:           safeDownloadDialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
}
