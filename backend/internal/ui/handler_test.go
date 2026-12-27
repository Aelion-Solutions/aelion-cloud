package ui

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandlerDoesNotStealAPIOrRPC(t *testing.T) {
	h := testHandler(t)
	for _, path := range []string{"/api/health", "/api/missing", "/rpc", "/rpc/aelion.cloud.v2.PanelService/Subscribe"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"success":false`) {
			t.Errorf("%s: expected JSON 404, got %q", path, body)
		}
		if strings.Contains(body, "Panel UI is not built") {
			t.Errorf("%s: served UI HTML for API/RPC path", path)
		}
	}
}

func TestHandlerServesIndex(t *testing.T) {
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Panel UI is not built") &&
		!strings.Contains(rec.Body.String(), "dashboard") &&
		!strings.Contains(rec.Body.String(), "Aelion Cloud") {
		t.Fatalf("unexpected body %q", rec.Body.String())
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("missing security headers")
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("unexpected CSP header: %q", csp)
	}
	if strings.Contains(csp, "upgrade-insecure-requests") {
		t.Fatalf("CSP must not emit upgrade-insecure-requests on HTTP deployments: %q", csp)
	}
	if strings.Contains(csp, "cdn.jsdelivr.net") {
		t.Fatalf("CSP must not allow unused cdn.jsdelivr.net origin: %q", csp)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("HSTS must not be emitted on plain HTTP, got %q", got)
	}
}

func TestHandlerConditionalHSTS(t *testing.T) {
	t.Run("emits HSTS on direct TLS request", func(t *testing.T) {
		h := testHandler(t)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.TLS = &tls.ConnectionState{}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Strict-Transport-Security"); got != StrictTransportSecurityValue {
			t.Fatalf("TLS HSTS = %q, want %q", got, StrictTransportSecurityValue)
		}
	})

	t.Run("ignores spoofed X-Forwarded-Proto when trustProxy is false", func(t *testing.T) {
		h := testHandler(t)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Strict-Transport-Security"); got != "" {
			t.Fatalf("untrusted forwarded proto must not emit HSTS, got %q", got)
		}
	})

	t.Run("emits HSTS on X-Forwarded-Proto https when trustProxy is true", func(t *testing.T) {
		h := testHandler(t)
		h.SetTrustProxy(true)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Forwarded-Proto", "https, http")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Strict-Transport-Security"); got != StrictTransportSecurityValue {
			t.Fatalf("trusted proxy HSTS = %q, want %q", got, StrictTransportSecurityValue)
		}
	})

	t.Run("nil request and nil receiver safety", func(t *testing.T) {
		var nilHandler *Handler
		nilHandler.SetTrustProxy(true)
		if isHTTPSRequest(nil, true) {
			t.Fatal("nil request must not be HTTPS")
		}
	})
}

func TestHandlerDummyIDFallback(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "index.html"), "<html>home</html>")
	writeFile(t, filepath.Join(dir, "servers", "__dynamic__", "index.html"), "<html>server-shell</html>")
	writeFile(t, filepath.Join(dir, "nodes", "__dynamic__", "index.html"), "<html>node-shell</html>")

	h, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path string
		want string
	}{
		{"/servers/abc-uuid", "server-shell"},
		{"/servers/abc-uuid/", "server-shell"},
		{"/nodes/node-1", "node-shell"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", tc.path, rec.Code)
			continue
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: got %q", tc.path, rec.Body.String())
		}
	}
}

func TestHandlerNodeAliasRedirect(t *testing.T) {
	h := testHandler(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/node/abc-uuid", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("status %d, want 302", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/nodes/abc-uuid" {
		t.Fatalf("Location = %q", loc)
	}
}

func TestHandlerNextExportRSCPrefetch(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "users", "index.html"), "<html>users</html>")
	writeFile(t, filepath.Join(dir, "users", "__next._tree.txt"), "tree")
	writeFile(t, filepath.Join(dir, "users", "__next.!KGRhc2hib2FyZCk", "users.txt"), "users-seg")
	writeFile(t, filepath.Join(dir, "users", "__next.!KGRhc2hib2FyZCk", "users", "__PAGE__.txt"), "users-page")

	h, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path string
		want string
	}{
		{"/users/__next._tree.txt", "tree"},
		{"/users/__next.!KGRhc2hib2FyZCk.users.txt", "users-seg"},
		{"/users/__next.!KGRhc2hib2FyZCk.users.__PAGE__.txt?_rsc=uyl9z", "users-page"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", tc.path, rec.Code)
			continue
		}
		if rec.Body.String() != tc.want {
			t.Errorf("%s: got %q, want %q", tc.path, rec.Body.String(), tc.want)
		}
	}
}

func TestHandlerDynamicRouteRSCPrefetchAndTabSwitch(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "index.html"), "<html>home</html>")
	writeFile(t, filepath.Join(dir, "servers", "__dynamic__", "index.html"), "<html>server-shell</html>")
	writeFile(t, filepath.Join(dir, "servers", "__dynamic__", "index.txt"), "server-rsc-index")
	writeFile(t, filepath.Join(dir, "servers", "__dynamic__", "__next._tree.txt"), "server-tree")
	writeFile(t, filepath.Join(dir, "servers", "__dynamic__", "__next.!KGRhc2hib2FyZCk", "servers", "__PAGE__.txt"), "server-page-rsc")
	writeFile(t, filepath.Join(dir, "nodes", "__dynamic__", "index.html"), "<html>node-shell</html>")
	writeFile(t, filepath.Join(dir, "nodes", "__dynamic__", "index.txt"), "node-rsc-index")
	writeFile(t, filepath.Join(dir, "nodes", "__dynamic__", "__next._tree.txt"), "node-tree")
	writeFile(t, filepath.Join(dir, "nodes", "__dynamic__", "__next.!KGRhc2hib2FyZCk", "nodes", "__PAGE__.txt"), "node-page-rsc")

	h, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}

	okCases := []struct {
		path string
		want string
	}{
		{"/servers/srv-123/index.txt?tab=files&_rsc=abc", "server-rsc-index"},
		{"/servers/srv-123/__next._tree.txt?_rsc=abc", "server-tree"},
		{"/servers/srv-123/__next.!KGRhc2hib2FyZCk.servers.__PAGE__.txt?_rsc=abc", "server-page-rsc"},
		{"/nodes/node-9/index.txt?tab=hardware&_rsc=xyz", "node-rsc-index"},
		{"/nodes/node-9/__next._tree.txt?_rsc=xyz", "node-tree"},
		{"/nodes/node-9/__next.!KGRhc2hib2FyZCk.nodes.__PAGE__.txt?_rsc=xyz", "node-page-rsc"},
	}
	for _, tc := range okCases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d, want 200", tc.path, rec.Code)
			continue
		}
		if rec.Body.String() != tc.want {
			t.Errorf("%s: got %q, want %q", tc.path, rec.Body.String(), tc.want)
		}
	}

	notFoundCases := []string{
		"/servers/srv-123/secret.txt",
		"/servers/srv-123/sub/index.txt",
		"/nodes/node-9/other.json",
		"/servers/srv-123/__next.missing.txt",
	}
	for _, p := range notFoundCases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, rec.Code)
		}
	}
}

func TestNextExportRSCName(t *testing.T) {
	got := nextExportRSCName("users/__next.!KGRhc2hib2FyZCk.users.__PAGE__.txt")
	want := "users/__next.!KGRhc2hib2FyZCk/users/__PAGE__.txt"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if nextExportRSCName("users/__next._tree.txt") != "" {
		t.Fatal("flat __next._tree.txt must not be rewritten")
	}
}

func TestHandlerMissingAssetIsNotSPA(t *testing.T) {
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/_next/static/missing.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if strings.Contains(string(body), "Panel UI is not built") {
		t.Fatal("SPA fallback stole a static asset 404")
	}
}

func TestServeUIFalseLeavesJSON404(t *testing.T) {
	// Documented contract: callers omit the UI handler so chi NotFound stays JSON.
	// This test asserts the reserved-path JSON 404 when a handler is mounted
	// (the router-level SERVE_UI=false case is covered in httpapi tests).
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
}

func testHandler(t *testing.T) *Handler {
	t.Helper()
	h, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
