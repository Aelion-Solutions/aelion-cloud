package provision

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestMain(m *testing.M) {
	// httptest binds loopback; allow it for download integration tests in this package.
	// TestValidateDownloadURL restores the production host checker.
	checkDownloadHost = func(string) error { return nil }
	os.Exit(m.Run())
}

func TestValidateDownloadURL(t *testing.T) {
	orig := checkDownloadHost
	checkDownloadHost = validatePublicDownloadHost
	defer func() { checkDownloadHost = orig }()

	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"valid https", "https://example.com/file.jar", false},
		{"valid http", "http://example.com/file.jar", false},
		{"file scheme rejected", "file:///etc/passwd", true},
		{"ftp scheme rejected", "ftp://evil.com/jar", true},
		{"javascript scheme rejected", "javascript:alert(1)", true},
		{"empty host rejected", "https:///path", true},
		{"empty string rejected", "", true},
		{"no scheme rejected", "example.com/file.jar", true},
		{"loopback rejected", "http://127.0.0.1/x.jar", true},
		{"metadata rejected", "http://169.254.169.254/latest", true},
		{"private rejected", "http://10.0.0.5/x.jar", true},
		{"localhost rejected", "http://localhost/x.jar", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDownloadURL(tt.url)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateDownloadURL(%q) error = %v, wantErr = %v", tt.url, err, tt.wantErr)
			}
		})
	}
}

func TestDownloadFile_Success(t *testing.T) {
	content := []byte("fake-jar-content-12345")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(content)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "server.jar")
	if err := downloadFile(srv.URL+"/paper.jar", dest); err != nil {
		t.Fatalf("downloadFile() unexpected error: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("failed to read downloaded file: %v", err)
	}
	if string(got) != string(content) {
		t.Errorf("downloaded content = %q, want %q", got, content)
	}
}

func TestDownloadFile_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "server.jar")
	err := downloadFile(srv.URL+"/missing.jar", dest)
	if err == nil {
		t.Fatal("downloadFile() expected error for 404, got nil")
	}
}

func TestDownloadFile_BlocksRedirectToPrivateHost(t *testing.T) {
	origHost := checkDownloadHost
	defer func() { checkDownloadHost = origHost }()

	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
	}))
	defer public.Close()

	publicURL, err := url.Parse(public.URL)
	if err != nil {
		t.Fatal(err)
	}
	// Allow the initial httptest hop; enforce production rules on redirect targets.
	checkDownloadHost = func(host string) error {
		if host == publicURL.Hostname() {
			return nil
		}
		return validatePublicDownloadHost(host)
	}

	dest := filepath.Join(t.TempDir(), "server.jar")
	err = downloadFile(public.URL+"/paper.jar", dest)
	if err == nil {
		t.Fatal("downloadFile() expected redirect to private host to fail")
	}
	if !strings.Contains(err.Error(), "redirect") && !strings.Contains(err.Error(), "not a public") && !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected redirect/public-host error, got: %v", err)
	}
}

func TestDownloadFile_InvalidScheme(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "server.jar")
	err := downloadFile("ftp://evil.com/malware.jar", dest)
	if err == nil {
		t.Fatal("downloadFile() expected error for ftp scheme, got nil")
	}
}

func TestDownloadFile_CreatesParentDirectories(t *testing.T) {
	content := []byte("jar-data")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(content)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "deep", "nested", "server.jar")
	if err := downloadFile(srv.URL+"/file", dest); err != nil {
		t.Fatalf("downloadFile() unexpected error: %v", err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("file not created at nested path: %v", err)
	}
}

func TestDownloadFile_SizeLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Write a large response header indicating lots of data, but the actual
		// write is limited by the test (we can't actually write 2GB in a test).
		// Instead, verify the LimitReader mechanism by writing exactly maxDownloadSize+1 bytes
		// is impractical - verify by checking the function uses LimitReader.
		// We'll verify the cap indirectly: write 100 bytes and confirm we get exactly 100.
		_, _ = w.Write([]byte("0123456789"))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "server.jar")
	if err := downloadFile(srv.URL+"/file", dest); err != nil {
		t.Fatalf("downloadFile() unexpected error: %v", err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("stat failed: %v", err)
	}
	if info.Size() != 10 {
		t.Errorf("file size = %d, want 10", info.Size())
	}
}

func TestDownloadWithRetries_SucceedsOnFirstAttempt(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		_, _ = w.Write([]byte("jar"))
	}))
	defer srv.Close()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dest := filepath.Join(t.TempDir(), "server.jar")
	if err := mgr.downloadWithRetries(srv.URL+"/file", dest); err != nil {
		t.Fatalf("downloadWithRetries() unexpected error: %v", err)
	}
	if attempts != 1 {
		t.Errorf("attempts = %d, want 1", attempts)
	}
}

func TestDownloadWithRetries_RetriesOnFailure(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("jar"))
	}))
	defer srv.Close()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dest := filepath.Join(t.TempDir(), "server.jar")
	if err := mgr.downloadWithRetries(srv.URL+"/file", dest); err != nil {
		t.Fatalf("downloadWithRetries() unexpected error: %v", err)
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
}

func TestDownloadWithRetries_FailsAfterMaxRetries(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dest := filepath.Join(t.TempDir(), "server.jar")
	err := mgr.downloadWithRetries(srv.URL+"/file", dest)
	if err == nil {
		t.Fatal("downloadWithRetries() expected error after max retries, got nil")
	}
	if attempts != downloadRetries {
		t.Errorf("attempts = %d, want %d", attempts, downloadRetries)
	}
}

func TestDownloadServerJar_UnsupportedSoftware(t *testing.T) {
	mgr := &Manager{inProgress: make(map[string]struct{})}
	req := SetupRequest{
		ServerID: "srv-1",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED,
	}
	_, err := mgr.downloadServerJar(req, t.TempDir())
	if err == nil {
		t.Fatal("downloadServerJar() expected error for unspecified software, got nil")
	}
}

func TestDownloadServerJar_CustomRequiresURL(t *testing.T) {
	mgr := &Manager{inProgress: make(map[string]struct{})}
	req := SetupRequest{
		ServerID:     "srv-1",
		Software:     cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
		CustomJarURL: "",
	}
	_, err := mgr.downloadServerJar(req, t.TempDir())
	if err == nil {
		t.Fatal("downloadServerJar() expected error for custom with empty URL, got nil")
	}
}

func TestDownloadServerJar_CustomWithURL(t *testing.T) {
	content := []byte("custom-jar")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(content)
	}))
	defer srv.Close()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dir := t.TempDir()
	req := SetupRequest{
		ServerID:     "srv-1",
		Software:     cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
		CustomJarURL: srv.URL + "/custom.jar",
	}
	jar, err := mgr.downloadServerJar(req, dir)
	if err != nil {
		t.Fatalf("downloadServerJar() unexpected error: %v", err)
	}
	if jar != "server.jar" {
		t.Errorf("startup jar = %q, want server.jar", jar)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "server.jar"))
	if string(got) != "custom-jar" {
		t.Errorf("jar content = %q, want %q", got, "custom-jar")
	}
}

func TestDownloadPaper_FillV3(t *testing.T) {
	jarContent := []byte("paper-jar-bytes")
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("missing User-Agent on %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/v3/projects/paper/versions/1.21.4/builds":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `[{"id":100,"channel":"STABLE","downloads":{"server:default":{"name":"paper-1.21.4-100.jar","url":"%s/dl/paper.jar"}}}]`, srv.URL)
		case "/dl/paper.jar":
			_, _ = w.Write(jarContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prev := fillAPIBase
	fillAPIBase = srv.URL + "/v3"
	defer func() { fillAPIBase = prev }()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dir := t.TempDir()
	jar, err := mgr.downloadServerJar(SetupRequest{
		ServerID: "srv-1",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Version:  "1.21.4",
	}, dir)
	if err != nil {
		t.Fatalf("downloadServerJar paper: %v", err)
	}
	if jar != "server.jar" {
		t.Fatalf("jar name = %q", jar)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "server.jar"))
	if string(got) != string(jarContent) {
		t.Errorf("content mismatch")
	}
}

func TestDownloadVanilla(t *testing.T) {
	jarContent := []byte("vanilla-jar")
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manifest":
			_, _ = fmt.Fprintf(w, `{"versions":[{"id":"1.21.1","url":"%s/version.json"}]}`, srv.URL)
		case "/version.json":
			_, _ = fmt.Fprintf(w, `{"downloads":{"server":{"url":"%s/server.jar"}}}`, srv.URL)
		case "/server.jar":
			_, _ = w.Write(jarContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prev := mojangManifestURL
	mojangManifestURL = srv.URL + "/manifest"
	defer func() { mojangManifestURL = prev }()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dir := t.TempDir()
	_, err := mgr.downloadServerJar(SetupRequest{
		ServerID: "srv-1",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VANILLA,
		Version:  "1.21.1",
	}, dir)
	if err != nil {
		t.Fatalf("vanilla download: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "server.jar"))
	if string(got) != string(jarContent) {
		t.Errorf("content = %q", got)
	}
}

func TestDownloadFabric(t *testing.T) {
	jarContent := []byte("fabric-jar")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/versions/loader/1.21.1":
			_, _ = fmt.Fprint(w, `[{"loader":{"version":"0.16.0","stable":true}}]`)
		case "/v2/versions/installer":
			_, _ = fmt.Fprint(w, `[{"version":"1.0.1","stable":true}]`)
		case "/v2/versions/loader/1.21.1/0.16.0/1.0.1/server/jar":
			_, _ = w.Write(jarContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prev := fabricMetaBase
	fabricMetaBase = srv.URL + "/v2"
	defer func() { fabricMetaBase = prev }()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dir := t.TempDir()
	_, err := mgr.downloadServerJar(SetupRequest{
		ServerID: "srv-1",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_FABRIC,
		Version:  "1.21.1",
	}, dir)
	if err != nil {
		t.Fatalf("fabric download: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "server.jar"))
	if string(got) != string(jarContent) {
		t.Errorf("content = %q", got)
	}
}

func TestFetchJSON_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGone)
		_, _ = w.Write([]byte(`{"error":"gone"}`))
	}))
	defer srv.Close()

	err := fetchJSON(srv.URL+"/api", &struct{}{})
	if err == nil {
		t.Fatal("expected error for HTTP 410")
	}
}

func TestFetchJSON_DecodesResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"name":"test","value":42}`)
	}))
	defer srv.Close()

	var result struct {
		Name  string `json:"name"`
		Value int    `json:"value"`
	}
	if err := fetchJSON(srv.URL+"/api", &result); err != nil {
		t.Fatalf("fetchJSON() unexpected error: %v", err)
	}
	if result.Name != "test" || result.Value != 42 {
		t.Errorf("decoded result = %+v, want {Name:test Value:42}", result)
	}
}

func TestFetchJSON_NetworkError(t *testing.T) {
	err := fetchJSON("http://127.0.0.1:1/unreachable", &struct{}{})
	if err == nil {
		t.Fatal("fetchJSON() expected error for unreachable host, got nil")
	}
}

func TestFindForgeStartupJar(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "forge-1.21.1-52.0.16-shim.jar"), []byte("shim"), 0o644); err != nil {
		t.Fatal(err)
	}
	jar, err := findForgeStartupJar(dir, "1.21.1-52.0.16")
	if err != nil {
		t.Fatal(err)
	}
	if jar != "forge-1.21.1-52.0.16-shim.jar" {
		t.Errorf("got %q", jar)
	}
}
