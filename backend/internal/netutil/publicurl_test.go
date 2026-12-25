package netutil

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type stubResolver struct {
	ips   []net.IPAddr
	err   error
	calls atomic.Int32
}

func (r *stubResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	r.calls.Add(1)
	if r.err != nil {
		return nil, r.err
	}
	return r.ips, nil
}

func TestValidatePublicHTTPURL(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"https public", "https://example.com/file.jar", false},
		{"http public", "http://example.com/a.jar", false},
		{"file scheme", "file:///etc/passwd", true},
		{"gopher scheme", "gopher://127.0.0.1:70/_", true},
		{"empty host", "https:///x", true},
		{"loopback ipv4", "http://127.0.0.1/x", true},
		{"loopback ipv6", "http://[::1]/x", true},
		{"link local metadata", "http://169.254.169.254/latest/meta-data", true},
		{"alibaba metadata", "http://100.100.100.200/latest/meta-data", true},
		{"oracle metadata", "http://192.0.0.192/opc/v2/instance/", true},
		{"aws ipv6 metadata", "http://[fd00:ec2::254]/latest/meta-data", true},
		{"gcp metadata hostname", "http://metadata.google.internal/computeMetadata/v1/", true},
		{"gcp metadata trailing dot", "http://metadata.google.internal./computeMetadata/v1/", true},
		{"private 10", "http://10.0.0.1/jar", true},
		{"private 172", "http://172.16.0.1/jar", true},
		{"private 192", "http://192.168.1.1/jar", true},
		{"localhost name", "http://localhost/jar", true},
		{"sub localhost", "http://foo.localhost/jar", true},
		{"cgnat", "http://100.64.0.1/jar", true},
		{"zero network", "http://0.1.2.3/jar", true},
		{"benchmarking", "http://198.18.0.1/jar", true},
		{"reserved 240", "http://240.0.0.1/jar", true},
		{"nat64 embedded metadata", "http://[64:ff9b::169.254.169.254]/", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePublicHTTPURL(tc.raw)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %q", tc.raw)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.raw, err)
			}
		})
	}
}

func TestValidateHTTPURLAllowPrivateStillBlocksMetadata(t *testing.T) {
	allowed := []string{
		"http://127.0.0.1:9000",
		"http://localhost:9000",
		"http://10.0.0.1:9000",
		"http://172.16.0.1:9000",
		"http://192.168.1.1:9000",
		"http://100.64.0.10:9000",
		"https://[::1]:9000",
	}
	for _, raw := range allowed {
		if _, err := ValidateHTTPURL(raw, true); err != nil {
			t.Fatalf("allowPrivate=true should allow %q, got %v", raw, err)
		}
	}

	alwaysBlocked := []string{
		"http://169.254.169.254/latest/meta-data",
		"http://169.254.170.2/v2/credentials",
		"http://100.100.100.200/latest/meta-data",
		"http://192.0.0.192/opc/v2/instance/",
		"http://[fd00:ec2::254]/latest/meta-data",
		"http://[fe80::1]/",
		"http://metadata.google.internal/",
		"http://foo.metadata.google.internal/",
		"http://metadata.goog/",
		"http://metadata.azure.com/",
		"http://instance-data/",
		"http://0.0.0.0/",
		"http://0.1.2.3/",
		"http://240.0.0.1/",
		"http://255.255.255.255/",
		"http://[64:ff9b::a9fe:a9fe]/",
		"http://[100::1]/",
		"file:///etc/passwd",
		"ftp://10.0.0.1/file",
	}
	for _, raw := range alwaysBlocked {
		if _, err := ValidateHTTPURL(raw, true); err == nil {
			t.Fatalf("allowPrivate=true MUST STILL BLOCK %q", raw)
		}
	}
}

func TestIsPublicIP(t *testing.T) {
	public := []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"}
	for _, s := range public {
		if !isPublicIP(net.ParseIP(s)) {
			t.Fatalf("%s should be public", s)
		}
	}
	nonPublic := []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"100.64.1.2", "169.254.169.254", "0.0.0.0", "0.1.2.3",
		"192.0.0.1", "198.18.0.1", "198.19.255.1", "240.0.0.1", "255.255.255.255",
		"::1", "::", "fe80::1", "fd00:ec2::254", "fc00::1", "100::1",
		"64:ff9b::169.254.169.254", "64:ff9b:1::1", "::ffff:127.0.0.1", "::ffff:169.254.169.254",
	}
	for _, s := range nonPublic {
		if isPublicIP(net.ParseIP(s)) {
			t.Fatalf("%s should NOT be public", s)
		}
	}
	if isPublicIP(nil) {
		t.Fatal("nil IP must not be public")
	}
	if IsCloudMetadataIP(nil) {
		t.Fatal("nil IP must not be metadata")
	}
	if err := ValidatePublicHost("127.0.0.1"); err == nil {
		t.Fatal("ValidatePublicHost should reject loopback")
	}
	if err := ValidatePublicHost("8.8.8.8"); err != nil {
		t.Fatalf("ValidatePublicHost(8.8.8.8): %v", err)
	}
	if err := ValidateHost("", false); err == nil {
		t.Fatal("ValidateHost should reject empty host")
	}
	if err := ValidatePublicHTTPURL("://bad"); err == nil {
		t.Fatal("ValidatePublicHTTPURL should reject malformed URL")
	}

	// SafeHTTPTransport + SafeRedirectTransport with nil Base both work end-to-end.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	tr := SafeHTTPTransport(SafeDialOptions{AllowPrivate: true})
	defer tr.CloseIdleConnections()
	cli := &http.Client{Transport: &SafeRedirectTransport{AllowPrivate: true}}
	resp, err := cli.Get(srv.URL)
	if err != nil {
		t.Fatalf("SafeRedirectTransport nil base GET failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", resp.StatusCode)
	}
}

func TestSafeDialContextBlocksRebindingAndMultiRecord(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	// Default (allowPrivate=false): hostname resolving to 127.0.0.1 is rejected.
	rLoop := &stubResolver{ips: []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}}
	dialPublic := SafeDialContext(SafeDialOptions{AllowPrivate: false, Resolver: rLoop})
	if _, err := dialPublic(context.Background(), "tcp", net.JoinHostPort("rebind.example", port)); err == nil {
		t.Fatal("expected SafeDialContext(allowPrivate=false) to block loopback IP")
	}

	// Multi-record response containing one public IP + one metadata IP MUST fail closed.
	rMixed := &stubResolver{ips: []net.IPAddr{
		{IP: net.ParseIP("8.8.8.8")},
		{IP: net.ParseIP("169.254.169.254")},
	}}
	if _, err := SafeDialContext(SafeDialOptions{AllowPrivate: true, Resolver: rMixed})(context.Background(), "tcp", "dual.example:80"); err == nil {
		t.Fatal("expected multi-record response containing metadata IP to be rejected")
	}

	// Empty resolution & resolver errors fail cleanly.
	rEmpty := &stubResolver{}
	if _, err := SafeDialContext(SafeDialOptions{AllowPrivate: true, Resolver: rEmpty})(context.Background(), "tcp", "empty.example:80"); err == nil {
		t.Fatal("expected error for empty DNS result")
	}
	rErr := &stubResolver{err: errors.New("dns down")}
	if _, err := SafeDialContext(SafeDialOptions{AllowPrivate: true, Resolver: rErr})(context.Background(), "tcp", "err.example:80"); err == nil {
		t.Fatal("expected error for DNS lookup error")
	}
	if _, err := dialPublic(context.Background(), "tcp", "missing-port"); err == nil {
		t.Fatal("expected error for missing port")
	}

	// allowPrivate=true resolves ONCE and dials the pinned IP directly.
	rPin := &stubResolver{ips: []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}}
	dialPriv := SafeDialContext(SafeDialOptions{AllowPrivate: true, Timeout: 5 * time.Second, KeepAlive: 5 * time.Second, Resolver: rPin})
	conn, err := dialPriv(context.Background(), "tcp", net.JoinHostPort("minio.internal", port))
	if err != nil {
		t.Fatalf("expected SafeDialContext(allowPrivate=true) to dial local test server: %v", err)
	}
	_ = conn.Close()
	if rPin.calls.Load() != 1 {
		t.Fatalf("expected exactly 1 DNS lookup (pinned IP), got %d", rPin.calls.Load())
	}
}

type staticRT struct {
	resp *http.Response
}

func (s staticRT) RoundTrip(_ *http.Request) (*http.Response, error) {
	return s.resp, nil
}

func TestSafeRedirectTransport(t *testing.T) {
	makeResp := func(status int, loc string) *http.Response {
		h := http.Header{}
		if loc != "" {
			h.Set("Location", loc)
		}
		return &http.Response{
			StatusCode: status,
			Header:     h,
			Body:       http.NoBody,
		}
	}

	cases := []struct {
		name         string
		reqURL       string
		loc          string
		allowPrivate bool
		resolver     HostResolver
		wantErr      bool
	}{
		{
			name:         "blocks metadata redirect even with allowPrivate",
			reqURL:       "https://s3.example.com/bucket/key",
			loc:          "http://169.254.169.254/latest/meta-data/",
			allowPrivate: true,
			wantErr:      true,
		},
		{
			name:         "blocks file scheme redirect",
			reqURL:       "https://s3.example.com/bucket/key",
			loc:          "file:///etc/passwd",
			allowPrivate: true,
			wantErr:      true,
		},
		{
			name:         "blocks https to http downgrade",
			reqURL:       "https://s3.example.com/bucket/key",
			loc:          "http://8.8.8.8/bucket/key",
			allowPrivate: false,
			wantErr:      true,
		},
		{
			name:         "blocks private redirect when allowPrivate=false",
			reqURL:       "https://s3.example.com/bucket/key",
			loc:          "https://127.0.0.1:9000/bucket/key",
			allowPrivate: false,
			wantErr:      true,
		},
		{
			name:         "allows public https redirect",
			reqURL:       "https://s3.example.com/bucket/key",
			loc:          "https://s3.eu-central-1.example.com/bucket/key",
			allowPrivate: false,
			resolver:     &stubResolver{ips: []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}},
			wantErr:      false,
		},
		{
			name:         "allows relative redirect on same allowed host",
			reqURL:       "http://127.0.0.1:9000/a",
			loc:          "/b",
			allowPrivate: true,
			wantErr:      false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rt := &SafeRedirectTransport{
				Base:         staticRT{resp: makeResp(http.StatusTemporaryRedirect, tc.loc)},
				AllowPrivate: tc.allowPrivate,
				Resolver:     tc.resolver,
			}
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, tc.reqURL, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = rt.RoundTrip(req)
			if tc.wantErr && err == nil {
				t.Fatalf("expected redirect to %q to be blocked", tc.loc)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("expected redirect to %q to be allowed, got %v", tc.loc, err)
			}
		})
	}
}
