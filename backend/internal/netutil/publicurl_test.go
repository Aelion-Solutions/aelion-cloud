package netutil

import (
	"net"
	"testing"
)

func TestValidatePublicHTTPURL(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"https public", "https://example.com/file.jar", false},
		{"http public", "http://example.com/a.jar", false},
		{"file scheme", "file:///etc/passwd", true},
		{"empty host", "https:///x", true},
		{"loopback ipv4", "http://127.0.0.1/x", true},
		{"loopback ipv6", "http://[::1]/x", true},
		{"link local metadata", "http://169.254.169.254/latest/meta-data", true},
		{"private 10", "http://10.0.0.1/jar", true},
		{"private 192", "http://192.168.1.1/jar", true},
		{"localhost name", "http://localhost/jar", true},
		{"cgnat", "http://100.64.0.1/jar", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePublicHTTPURL(tc.raw)
			if tc.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestIsPublicIP(t *testing.T) {
	if !isPublicIP(net.ParseIP("8.8.8.8")) {
		t.Fatal("8.8.8.8 should be public")
	}
	if isPublicIP(net.ParseIP("127.0.0.1")) {
		t.Fatal("127.0.0.1 should not be public")
	}
	if isPublicIP(net.ParseIP("100.64.1.2")) {
		t.Fatal("CGNAT should not be public")
	}
}
