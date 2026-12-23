package provision

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
)

func TestCompareVersionParts(t *testing.T) {
	if compareVersionParts("1.21.1-52.0.16", "1.21.1-51.0.0") <= 0 {
		t.Fatal("expected newer forge build to compare greater")
	}
	if compareVersionParts("1.20.1", "1.21.1") >= 0 {
		t.Fatal("expected 1.20.1 < 1.21.1")
	}
	if compareVersionParts("1.21.1", "1.21.1") != 0 {
		t.Fatal("expected equal")
	}
}

func TestTruncateOutput(t *testing.T) {
	if got := truncateOutput("  short  ", 10); got != "short" {
		t.Fatalf("got %q", got)
	}
	long := strings.Repeat("a", 20)
	got := truncateOutput(long, 10)
	if got != "aaaaaaaaaa..." {
		t.Fatalf("got %q", got)
	}
}

func TestIsLikelyMinecraftOnly(t *testing.T) {
	if !isLikelyMinecraftOnly("1.21.1") {
		t.Fatal("expected mc-only")
	}
	if isLikelyMinecraftOnly("1.21.1-52.0.16") {
		t.Fatal("full forge id is not mc-only")
	}
	if isLikelyMinecraftOnly("latest") {
		t.Fatal("latest is not mc-only pattern")
	}
}

func TestResolveForgeVersion_FullID(t *testing.T) {
	got, err := resolveForgeVersion("1.21.1-52.0.16")
	if err != nil {
		t.Fatal(err)
	}
	if got != "1.21.1-52.0.16" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveForgeVersion_RequiresVersion(t *testing.T) {
	if _, err := resolveForgeVersion(""); err == nil {
		t.Fatal("expected error")
	}
	if _, err := resolveForgeVersion("latest"); err == nil {
		t.Fatal("expected error")
	}
}

func TestResolveForgeVersion_FromMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/maven-metadata.xml" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`<?xml version="1.0"?>
<metadata>
  <versioning>
    <versions>
      <version>1.21.1-51.0.33</version>
      <version>1.21.1-52.0.16</version>
      <version>1.20.1-47.3.0</version>
    </versions>
  </versioning>
</metadata>`))
	}))
	defer srv.Close()

	prev := forgeMavenBase
	forgeMavenBase = srv.URL
	defer func() { forgeMavenBase = prev }()

	got, err := resolveForgeVersion("1.21.1")
	if err != nil {
		t.Fatal(err)
	}
	if got != "1.21.1-52.0.16" {
		t.Fatalf("got %q, want newest 1.21.1 build", got)
	}
}

func TestResolveForgeVersion_NoCandidates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0"?><metadata><versioning><versions><version>1.20.1-47.0.0</version></versions></versioning></metadata>`))
	}))
	defer srv.Close()
	prev := forgeMavenBase
	forgeMavenBase = srv.URL
	defer func() { forgeMavenBase = prev }()
	if _, err := resolveForgeVersion("1.21.1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestFetchXML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0"?><metadata><versioning><versions><version>1.0</version></versions></versioning></metadata>`))
	}))
	defer srv.Close()
	var meta mavenMetadata
	if err := fetchXML(srv.URL+"/meta.xml", &meta); err != nil {
		t.Fatal(err)
	}
	if len(meta.Versioning.Versions.Version) != 1 || meta.Versioning.Versions.Version[0] != "1.0" {
		t.Fatalf("unexpected meta: %+v", meta)
	}
}

func TestFetchXML_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	if err := fetchXML(srv.URL+"/missing", &mavenMetadata{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestFindForgeStartupJar_Fallbacks(t *testing.T) {
	t.Run("universal", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "forge-1.21.1-52.0.16-universal.jar"), []byte("u"), 0o644); err != nil {
			t.Fatal(err)
		}
		jar, err := findForgeStartupJar(dir, "1.21.1-52.0.16")
		if err != nil {
			t.Fatal(err)
		}
		if jar != "forge-1.21.1-52.0.16-universal.jar" {
			t.Fatalf("got %q", jar)
		}
	})
	t.Run("anyForge", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "forge-client.jar"), []byte("c"), 0o644); err != nil {
			t.Fatal(err)
		}
		jar, err := findForgeStartupJar(dir, "1.21.1-52.0.16")
		if err != nil {
			t.Fatal(err)
		}
		if jar != "forge-client.jar" {
			t.Fatalf("got %q", jar)
		}
	})
	t.Run("serverJar", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "server.jar"), []byte("s"), 0o644); err != nil {
			t.Fatal(err)
		}
		jar, err := findForgeStartupJar(dir, "1.21.1-52.0.16")
		if err != nil {
			t.Fatal(err)
		}
		if jar != "server.jar" {
			t.Fatalf("got %q", jar)
		}
	})
	t.Run("missing", func(t *testing.T) {
		dir := t.TempDir()
		if _, err := findForgeStartupJar(dir, "1.21.1-52.0.16"); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestDownloadFill_FallsBackToFirstBuild(t *testing.T) {
	jarContent := []byte("velocity-jar")
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v3/projects/velocity/versions/3.3.0/builds":
			_, _ = fmt.Fprintf(w, `[{"id":1,"channel":"ALPHA","downloads":{"server:default":{"name":"v.jar","url":"%s/dl/v.jar"}}}]`, srv.URL)
		case "/dl/v.jar":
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
	_, err := mgr.downloadServerJar(SetupRequest{
		ServerID: "srv-1",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
		Version:  "3.3.0",
	}, dir)
	if err != nil {
		t.Fatal(err)
	}
}

func TestDownloadFill_MissingDefaultDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":1,"channel":"STABLE","downloads":{}}]`))
	}))
	defer srv.Close()
	prev := fillAPIBase
	fillAPIBase = srv.URL + "/v3"
	defer func() { fillAPIBase = prev }()
	mgr := &Manager{inProgress: make(map[string]struct{})}
	err := mgr.downloadFillProject("paper", "1.21.4", filepath.Join(t.TempDir(), "server.jar"))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDownloadFill_NoBuilds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	prev := fillAPIBase
	fillAPIBase = srv.URL + "/v3"
	defer func() { fillAPIBase = prev }()
	mgr := &Manager{inProgress: make(map[string]struct{})}
	if err := mgr.downloadFillProject("paper", "9.9.9", filepath.Join(t.TempDir(), "server.jar")); err == nil {
		t.Fatal("expected error")
	}
}

func TestDownloadBungeeCord(t *testing.T) {
	jarContent := []byte("bungee-jar")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/123/") || strings.HasSuffix(r.URL.Path, "BungeeCord.jar") {
			_, _ = w.Write(jarContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	prev := bungeeCIBase
	bungeeCIBase = srv.URL
	defer func() { bungeeCIBase = prev }()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dir := t.TempDir()
	_, err := mgr.downloadServerJar(SetupRequest{
		ServerID: "srv-1",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD,
		Version:  "123",
	}, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "server.jar"))
	if string(got) != string(jarContent) {
		t.Fatalf("content = %q", got)
	}

	dir2 := t.TempDir()
	_, err = mgr.downloadServerJar(SetupRequest{
		ServerID: "srv-2",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD,
		Version:  "latest",
	}, dir2)
	if err != nil {
		t.Fatal(err)
	}
}

func TestDownloadVanilla_NotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"versions":[{"id":"1.20.1","url":"http://example/x"}]}`))
	}))
	defer srv.Close()
	prev := mojangManifestURL
	mojangManifestURL = srv.URL
	defer func() { mojangManifestURL = prev }()
	mgr := &Manager{inProgress: make(map[string]struct{})}
	if err := mgr.downloadVanilla("9.9.9", filepath.Join(t.TempDir(), "server.jar")); err == nil {
		t.Fatal("expected error")
	}
}

func TestDownloadFabric_NoLoaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	prev := fabricMetaBase
	fabricMetaBase = srv.URL + "/v2"
	defer func() { fabricMetaBase = prev }()
	mgr := &Manager{inProgress: make(map[string]struct{})}
	if err := mgr.downloadFabric("1.21.1", filepath.Join(t.TempDir(), "server.jar")); err == nil {
		t.Fatal("expected error")
	}
}

func TestDownloadForge_WithFakeJava(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "forge-1.21.1-52.0.16-installer.jar") {
			_, _ = w.Write([]byte("installer-bytes"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	prevMaven := forgeMavenBase
	forgeMavenBase = srv.URL
	defer func() { forgeMavenBase = prevMaven }()

	fakeDir := t.TempDir()
	var fakeJava string
	if runtime.GOOS == "windows" {
		fakeJava = filepath.Join(fakeDir, "java.cmd")
		script := "@echo off\r\necho shim> forge-1.21.1-52.0.16-shim.jar\r\nexit /b 0\r\n"
		if err := os.WriteFile(fakeJava, []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
	} else {
		fakeJava = filepath.Join(fakeDir, "java")
		script := "#!/bin/sh\nprintf 'shim' > forge-1.21.1-52.0.16-shim.jar\n"
		if err := os.WriteFile(fakeJava, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prevJava := javaExecutable
	javaExecutable = fakeJava
	defer func() { javaExecutable = prevJava }()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dir := t.TempDir()
	jar, err := mgr.downloadServerJar(SetupRequest{
		ServerID: "srv-1",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_FORGE,
		Version:  "1.21.1-52.0.16",
	}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if jar != "forge-1.21.1-52.0.16-shim.jar" {
		t.Fatalf("got %q", jar)
	}
}
