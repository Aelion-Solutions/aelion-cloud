package provision

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// checkDownloadHost validates that a URL host is safe for outbound fetches.
// Tests may replace this to allow httptest loopback servers.
var checkDownloadHost = validatePublicDownloadHost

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
	host = strings.TrimSpace(host)
	if host == "" {
		return fmt.Errorf("empty host")
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") || lower == "metadata.google.internal" {
		return fmt.Errorf("download host %q is not allowed", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicDownloadIP(ip) {
			return fmt.Errorf("download host %q is not a public address", host)
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("failed to resolve download host %q: %w", host, err)
	}
	if len(ips) == 0 {
		return fmt.Errorf("download host %q resolved to no addresses", host)
	}
	for _, ip := range ips {
		if !isPublicDownloadIP(ip) {
			return fmt.Errorf("download host %q resolves to a non-public address", host)
		}
	}
	return nil
}

func isPublicDownloadIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return false
		}
	}
	return true
}
