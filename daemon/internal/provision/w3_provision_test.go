package provision

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
)

func TestW3SSRFAndRedirectValidation(t *testing.T) {
	// Direct validatePublicDownloadHost & isPublicDownloadIP checks.
	if err := validatePublicDownloadHost(""); err == nil {
		t.Fatal("expected empty host error")
	}
	if err := validatePublicDownloadHost("localhost"); err == nil {
		t.Fatal("expected localhost rejection")
	}
	if err := validatePublicDownloadHost("sub.localhost"); err == nil {
		t.Fatal("expected .localhost rejection")
	}
	if err := validatePublicDownloadHost("metadata.google.internal"); err == nil {
		t.Fatal("expected metadata host rejection")
	}
	// RFC 5737 TEST-NET-3 public IP literal must be accepted.
	if err := validatePublicDownloadHost("203.0.113.10"); err != nil {
		t.Fatalf("expected TEST-NET-3 public IP allowed, got %v", err)
	}
	if err := validatePublicDownloadHost("127.0.0.1"); err == nil {
		t.Fatal("expected loopback IP rejection")
	}
	if err := validatePublicDownloadHost("nonexistent.w3.invalid"); err == nil {
		t.Fatal("expected unresolvable host error")
	}
	if isPublicDownloadIP(nil) {
		t.Fatal("nil IP must not be public")
	}
	if isPublicDownloadIP(net.IPv4(100, 64, 1, 1)) {
		t.Fatal("CGNAT 100.64.0.0/10 must not be public")
	}
	if !isPublicDownloadIP(net.IPv4(203, 0, 113, 10)) {
		t.Fatal("TEST-NET-3 IP should be public")
	}

	// validateDownloadURL edge errors.
	if err := validateDownloadURL("://bad-url"); err == nil {
		t.Fatal("expected invalid URL error")
	}
	if err := validateDownloadURL("ftp://203.0.113.10/server.jar"); err == nil {
		t.Fatal("expected non-http scheme rejection")
	}
	if err := validateDownloadURL("https:///no-host.jar"); err == nil {
		t.Fatal("expected empty host rejection")
	}

	// Redirect validation: too many redirects + redirect to blocked host.
	origCheck := checkDownloadHost
	t.Cleanup(func() { checkDownloadHost = origCheck })

	checkDownloadHost = func(_ string) error { return nil }
	loopSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	}))
	defer loopSrv.Close()
	client := newDownloadHTTPClient()
	if _, err := client.Get(loopSrv.URL + "/start"); err == nil || !strings.Contains(err.Error(), "too many redirects") {
		t.Fatalf("expected too many redirects error, got %v", err)
	}

	// Redirect blocked when checkDownloadHost rejects target.
	hop := 0
	checkDownloadHost = func(_ string) error {
		hop++
		if hop > 1 {
			return fmt.Errorf("blocked redirect host")
		}
		return nil
	}
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/target", http.StatusFound)
	}))
	defer redirSrv.Close()
	if _, err := client.Get(redirSrv.URL + "/start"); err == nil || !strings.Contains(err.Error(), "redirect blocked") {
		t.Fatalf("expected redirect blocked error, got %v", err)
	}
}

func TestW3VarsAndInterpolationBranches(t *testing.T) {
	// parseJavaMemoryMB / memoryMinFromJvmArgs branches: G, M, K, invalid K, invalid raw, empty.
	if got := memoryMinFromJvmArgs([]string{"-XX:+UseG1GC", "-Xms2G"}, 512); got != "2048" {
		t.Fatalf("-Xms2G = %q, want 2048", got)
	}
	if got := memoryMinFromJvmArgs([]string{"-Xms4096k"}, 512); got != "4" {
		t.Fatalf("-Xms4096k = %q, want 4", got)
	}
	if got := memoryMinFromJvmArgs([]string{"-Xmsbadk", "-Xms", "-Xmsabc"}, 768); got != "768" {
		t.Fatalf("invalid -Xms fallback = %q, want 768", got)
	}

	// varsFromSetup skips invalid env key names.
	vars := varsFromSetup(SetupRequest{
		ServerID: "s1", Name: "N", Memory: 512,
		Environment: map[string]string{"lowercase_ignored": "1", "VALID_KEY": "ok"},
	})
	if _, ok := vars["lowercase_ignored"]; ok {
		t.Fatal("lowercase key should not be added to vars")
	}
	if vars["VALID_KEY"] != "ok" {
		t.Fatalf("VALID_KEY = %q", vars["VALID_KEY"])
	}

	// InterpolateServerFiles + interpolateTextFiles edge branches.
	dir := t.TempDir()
	if err := fsperm.MkdirAll(filepath.Join(dir, ".manifest.ae")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, ".manifest.ae", "skip.txt"), []byte("{{SERVER_NAME}}")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, "unchanged.txt"), []byte("static text")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, "with-unknown.yml"), []byte("n={{SERVER_NAME}} u={{NO_SUCH_VAR}}")); err != nil {
		t.Fatal(err)
	}

	// Empty vars is a no-op.
	interpolateTextFiles(dir, nil)
	// Non-existent root does not panic.
	interpolateTextFiles(filepath.Join(dir, "missing"), map[string]string{"SERVER_NAME": "X"})

	InterpolateServerFiles(dir, SetupRequest{ServerID: "s1", Name: "Hub", Memory: 512})
	gotSkip, _ := os.ReadFile(filepath.Join(dir, ".manifest.ae", "skip.txt"))
	if string(gotSkip) != "{{SERVER_NAME}}" {
		t.Fatalf(".manifest.ae should be skipped, got %q", gotSkip)
	}
	gotYml, _ := os.ReadFile(filepath.Join(dir, "with-unknown.yml"))
	if string(gotYml) != "n=Hub u={{NO_SUCH_VAR}}" {
		t.Fatalf("with-unknown.yml = %q", gotYml)
	}
}

func TestW3DownloadErrorBranches(t *testing.T) {
	origCheck := checkDownloadHost
	origFill := fillAPIBase
	origMojang := mojangManifestURL
	origFabric := fabricMetaBase
	origForge := forgeMavenBase
	origJava := javaExecutable
	t.Cleanup(func() {
		checkDownloadHost = origCheck
		fillAPIBase = origFill
		mojangManifestURL = origMojang
		fabricMetaBase = origFabric
		forgeMavenBase = origForge
		javaExecutable = origJava
	})
	checkDownloadHost = func(_ string) error { return nil }

	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/vanilla-manifest-bad-detail":
			_, _ = fmt.Fprintf(w, `{"versions":[{"id":"1.21","url":"http://%s/status-500"}]}`, r.Host)
		case "/vanilla-manifest-empty-url":
			_, _ = fmt.Fprintf(w, `{"versions":[{"id":"1.21","url":"http://%s/vanilla-empty-detail"}]}`, r.Host)
		case "/vanilla-empty-detail":
			_, _ = w.Write([]byte(`{"downloads":{"server":{"url":""}}}`))
		case "/fabric/versions/loader/1.21":
			_, _ = w.Write([]byte(`[{"loader":{"version":"0.16.0","stable":true}}]`))
		case "/fabric/versions/installer":
			_, _ = w.Write([]byte(`[]`))
		case "/fabric-err/versions/loader/1.21":
			_, _ = w.Write([]byte(`[{"loader":{"version":"0.16.0","stable":true}}]`))
		case "/fabric-err/versions/installer":
			http.Error(w, "boom", http.StatusInternalServerError)
		case "/forge/1.21.1-52.0.16/forge-1.21.1-52.0.16-installer.jar":
			_, _ = w.Write([]byte("inst"))
		default:
			http.Error(w, "boom", http.StatusInternalServerError)
		}
	}))
	defer errSrv.Close()

	mgr := &Manager{inProgress: make(map[string]struct{})}
	dstDir := t.TempDir()

	// Paper & Velocity fetchJSON failure.
	fillAPIBase = errSrv.URL
	if _, err := mgr.downloadServerJar(SetupRequest{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, Version: "1.21"}, dstDir); err == nil {
		t.Fatal("expected paper error")
	}
	if _, err := mgr.downloadServerJar(SetupRequest{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, Version: "3.3"}, dstDir); err == nil {
		t.Fatal("expected velocity error")
	}

	// Vanilla: manifest 500, detail 500, detail empty server URL.
	mojangManifestURL = errSrv.URL + "/status-500"
	if _, err := mgr.downloadServerJar(SetupRequest{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VANILLA, Version: "1.21"}, dstDir); err == nil {
		t.Fatal("expected vanilla manifest error")
	}
	mojangManifestURL = errSrv.URL + "/vanilla-manifest-bad-detail"
	if err := mgr.downloadVanilla("1.21", filepath.Join(dstDir, "s.jar")); err == nil {
		t.Fatal("expected vanilla detail 500 error")
	}
	mojangManifestURL = errSrv.URL + "/vanilla-manifest-empty-url"
	if err := mgr.downloadVanilla("1.21", filepath.Join(dstDir, "s.jar")); err == nil {
		t.Fatal("expected vanilla empty server url error")
	}

	// Fabric: loader 500, installer 500, empty installer list.
	fabricMetaBase = errSrv.URL + "/status-500"
	if _, err := mgr.downloadServerJar(SetupRequest{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_FABRIC, Version: "1.21"}, dstDir); err == nil {
		t.Fatal("expected fabric loader error")
	}
	fabricMetaBase = errSrv.URL + "/fabric-err"
	if err := mgr.downloadFabric("1.21", filepath.Join(dstDir, "s.jar")); err == nil {
		t.Fatal("expected fabric installer 500 error")
	}
	fabricMetaBase = errSrv.URL + "/fabric"
	if err := mgr.downloadFabric("1.21", filepath.Join(dstDir, "s.jar")); err == nil {
		t.Fatal("expected fabric empty installer error")
	}

	// Forge: resolveForgeVersion error, maven XML 500, java exec failure, no startup jar after install.
	forgeMavenBase = errSrv.URL + "/status-500"
	if _, err := mgr.downloadServerJar(SetupRequest{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_FORGE, Version: ""}, dstDir); err == nil {
		t.Fatal("expected forge empty version error")
	}
	if _, err := resolveForgeVersion("1.21.1"); err == nil {
		t.Fatal("expected forge maven XML error")
	}
	forgeMavenBase = errSrv.URL + "/forge"
	javaExecutable = filepath.Join(t.TempDir(), "nonexistent-java")
	if _, err := mgr.downloadForge("1.21.1-52.0.16", t.TempDir()); err == nil {
		t.Fatal("expected forge installer exec error")
	}

	// Forge installer exits 0 without producing any jar -> hits findForgeStartupJar error.
	var noopJava string
	if runtime.GOOS == "windows" {
		noopJava = filepath.Join(t.TempDir(), "noop.cmd")
		_ = os.WriteFile(noopJava, []byte("@echo off\r\nexit /b 0\r\n"), 0o644)
	} else {
		noopJava = filepath.Join(t.TempDir(), "noop.sh")
		_ = os.WriteFile(noopJava, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	}
	javaExecutable = noopJava
	if _, err := mgr.downloadForge("1.21.1-52.0.16", t.TempDir()); err == nil {
		t.Fatal("expected forge missing startup jar error")
	}

	// findForgeStartupJar skips dirs, non-jars, installer jars; errors on missing dir.
	if _, err := findForgeStartupJar(filepath.Join(t.TempDir(), "missing"), "1.21"); err == nil {
		t.Fatal("expected missing dir error")
	}
	fDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(fDir, "subdir"), 0o755)
	_ = os.WriteFile(filepath.Join(fDir, "readme.txt"), []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(fDir, "forge-installer.jar"), []byte("x"), 0o600)
	if _, err := findForgeStartupJar(fDir, "1.21"); err == nil {
		t.Fatal("expected no startup jar error when only dir/txt/installer present")
	}

	// compareVersionParts with len(pb) > len(pa).
	if compareVersionParts("1.21", "1.21.1") >= 0 {
		t.Fatal("expected 1.21 < 1.21.1")
	}

	// downloadFile, fetchJSON, fetchXML low-level error branches.
	if err := downloadFile("://bad", filepath.Join(dstDir, "a.jar")); err == nil {
		t.Fatal("expected invalid URL error")
	}
	if err := downloadFile(errSrv.URL+"/status-500", filepath.Join(dstDir, "a.jar")); err == nil {
		t.Fatal("expected HTTP 500 error")
	}
	blocker := filepath.Join(t.TempDir(), "blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	if err := downloadFile(errSrv.URL+"/forge/1.21.1-52.0.16/forge-1.21.1-52.0.16-installer.jar", filepath.Join(blocker, "a.jar")); err == nil {
		t.Fatal("expected MkdirAll error in downloadFile")
	}
	if err := downloadFile(errSrv.URL+"/forge/1.21.1-52.0.16/forge-1.21.1-52.0.16-installer.jar", t.TempDir()); err == nil {
		t.Fatal("expected CreateFile dir error in downloadFile")
	}
	if err := fetchJSON("://bad", &map[string]any{}); err == nil {
		t.Fatal("expected fetchJSON invalid URL error")
	}
	if err := fetchXML("://bad", &mavenMetadata{}); err == nil {
		t.Fatal("expected fetchXML invalid URL error")
	}
	if err := fetchXML("http://127.0.0.1:1/unreachable", &mavenMetadata{}); err == nil {
		t.Fatal("expected fetchXML dial error")
	}
}

func TestW3CacheAndProvisionBranches(t *testing.T) {
	setupTestConfig(t)
	origCheck := checkDownloadHost
	t.Cleanup(func() { checkDownloadHost = origCheck })
	checkDownloadHost = func(_ string) error { return nil }

	// 1. Cache error and edge branches.
	cacheDir := groupImageCacheDir()
	if err := fsperm.MkdirAll(cacheDir); err != nil {
		t.Fatal(err)
	}
	// Regular file at cachedImagePath returns false from hasCachedImage.
	if err := os.WriteFile(cachedImagePath("file-key"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if hasCachedImage("file-key") {
		t.Fatal("expected false when cached path is a file")
	}
	// PurgeImageCacheForTemplate skips subdirs, non-.ae files, invalid JSON .ae files.
	_ = fsperm.MkdirAll(filepath.Join(cacheDir, "some-subdir"))
	_ = os.WriteFile(filepath.Join(cacheDir, "ignore.txt"), []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(cacheDir, "broken.ae"), []byte("{not-json"), 0o600)
	PurgeImageCacheForTemplate("tpl-any")
	// Missing cache dir returns early.
	_ = PurgeImageCache()
	PurgeImageCacheForTemplate("tpl-any")

	// restoreFromCache / saveToCache / copyDirSelective error paths.
	blocker := filepath.Join(t.TempDir(), "blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	if err := restoreFromCache("missing", filepath.Join(blocker, "dst")); err == nil {
		t.Fatal("expected restoreFromCache MkdirAll error")
	}
	if err := saveToCache("k-bad-src", SetupRequest{}, filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected saveToCache copy error")
	}
	// saveToCache meta WriteFile failure when key.ae is a directory.
	srcOk := t.TempDir()
	_ = os.WriteFile(filepath.Join(srcOk, "server.jar"), []byte("jar"), 0o600)
	_ = fsperm.MkdirAll(cachedImageMetaPath("k-meta-dir"))
	if err := saveToCache("k-meta-dir", SetupRequest{}, srcOk); err == nil {
		t.Fatal("expected saveToCache meta WriteFile error")
	}
	if err := copyDirSelective(filepath.Join(t.TempDir(), "missing"), t.TempDir()); err == nil {
		t.Fatal("expected copyDirSelective missing src error")
	}
	nestedSrc := t.TempDir()
	_ = os.MkdirAll(filepath.Join(nestedSrc, "plugins"), 0o755)
	_ = os.WriteFile(filepath.Join(nestedSrc, "plugins", "a.jar"), []byte("a"), 0o600)
	nestedDst := t.TempDir()
	_ = os.WriteFile(filepath.Join(nestedDst, "plugins"), []byte("file"), 0o600)
	if err := copyDirSelective(nestedSrc, nestedDst); err == nil {
		t.Fatal("expected copyDirSelective subdir error")
	}
	nestedDst2 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(nestedDst2, "plugins", "a.jar"), 0o755)
	if err := copyDirSelective(nestedSrc, nestedDst2); err == nil {
		t.Fatal("expected copyDirSelective file error")
	}

	// 2. Provision SetupServer with group cache hit + template world dirs + Aero env + ProxyMode.
	jarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("fake-jar-bytes"))
	}))
	defer jarSrv.Close()

	// Create cached template with EntryPointJar, world/ dir, and config file.
	tplID := "tpl-w3-group"
	tplDir := filepath.Join(config.C.Paths.Templates, tplID)
	_ = fsperm.MkdirAll(filepath.Join(tplDir, "world"))
	_ = fsperm.WriteFile(filepath.Join(tplDir, "world", "level.dat"), []byte("world-bytes"))
	_ = fsperm.WriteFile(filepath.Join(tplDir, "custom-entry.jar"), []byte("entry-jar"))
	_ = fsperm.WriteFile(filepath.Join(tplDir, "motd.txt"), []byte("hello {{SERVER_NAME}}"))
	_ = template.Default.SyncTemplate(template.CachedTemplateManifest{
		TemplateID:    tplID,
		TemplateName:  "W3Group",
		Checksum:      "chk1",
		EntryPointJar: "custom-entry.jar",
	}, nil)

	mgr := &Manager{inProgress: make(map[string]struct{})}
	var stages []string
	mgr.SetProgressHandler(func(p SetupProgress) { stages = append(stages, p.Stage) })

	envWithAero := map[string]string{
		"AELION_AERO_PANEL_URL":     "http://127.0.0.1:8080",
		"AELION_AERO_SERVER_ID":     "grp-1",
		"AELION_AERO_TOKEN":         "tok-1",
		"AELION_AERO_CONTROL_PORT":  "25581",
		"AELION_AERO_CONTROL_TOKEN": "ctrl-1",
		"EXTRA_ENV":                 "val1",
	}

	// First group server populates cache (and writes Aero config + remaining .aelion-environment.ae).
	res1 := mgr.SetupServer(SetupRequest{
		ServerID:       "grp-1",
		Name:           "Lobby-1",
		Software:       cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Version:        "1.21.4",
		Memory:         1024,
		Port:           25565,
		MaxPlayers:     20,
		TemplateID:     tplID,
		ProxyMode:      true,
		LegacyBungee:   true,
		Environment:    envWithAero,
		ManagementType: cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP,
	})
	if !res1.Success {
		t.Fatalf("first group SetupServer failed: %s", res1.Error)
	}

	// Second group server restores from golden cache + restores template world/ dir!
	res2 := mgr.SetupServer(SetupRequest{
		ServerID:       "grp-2",
		Name:           "Lobby-2",
		Software:       cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Version:        "1.21.4",
		Memory:         1024,
		Port:           25566,
		MaxPlayers:     20,
		TemplateID:     tplID,
		ProxyMode:      true,
		LegacyBungee:   true,
		Environment:    envWithAero,
		ManagementType: cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP,
	})
	if !res2.Success {
		t.Fatalf("second group SetupServer (cached) failed: %s", res2.Error)
	}
	if _, err := os.Stat(filepath.Join(config.C.Paths.Servers, "grp-2", "world", "level.dat")); err != nil {
		t.Fatalf("expected template world dir restored after cache hit: %v", err)
	}

	// 3. Invalid template EntryPointJar in manifest fails SetupServer & writeInstanceConfig.
	badTplID := "tpl-bad-entry"
	_ = template.Default.SyncTemplate(template.CachedTemplateManifest{
		TemplateID:    badTplID,
		EntryPointJar: "../escape.jar",
	}, nil)
	resBad := mgr.SetupServer(SetupRequest{
		ServerID:   "srv-bad-entry",
		Software:   cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		TemplateID: badTplID,
	})
	if resBad.Success {
		t.Fatal("expected SetupServer failure for invalid EntryPointJar")
	}

	// Missing template EntryPointJar file on disk fails SetupServer.
	missTplID := "tpl-miss-entry"
	_ = template.Default.SyncTemplate(template.CachedTemplateManifest{
		TemplateID:    missTplID,
		EntryPointJar: "not-in-dir.jar",
	}, nil)
	resMiss := mgr.SetupServer(SetupRequest{
		ServerID:   "srv-miss-entry",
		Software:   cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		TemplateID: missTplID,
	})
	if resMiss.Success {
		t.Fatal("expected SetupServer failure when EntryPointJar file missing")
	}

	// 4. ApplyTemplateToServer strict/non-strict missing template + progress callback + skipExisting.
	if err := mgr.ApplyTemplateToServer("does-not-exist", t.TempDir(), false, true, nil); err == nil {
		t.Fatal("expected strict missing template error")
	}
	if err := mgr.ApplyTemplateToServer("does-not-exist", t.TempDir(), false, false, nil); err != nil {
		t.Fatalf("non-strict missing template: %v", err)
	}
	applyDest := t.TempDir()
	_ = fsperm.WriteFile(filepath.Join(applyDest, "motd.txt"), []byte("keep-me"))
	var applyEvents int
	if err := mgr.ApplyTemplateToServer(tplID, applyDest, false, true, func(_ TemplateApplyProgress) {
		applyEvents++
	}); err != nil {
		t.Fatalf("ApplyTemplateToServer: %v", err)
	}
	if applyEvents < 2 {
		t.Fatalf("expected progress events, got %d", applyEvents)
	}
	kept, _ := os.ReadFile(filepath.Join(applyDest, "motd.txt"))
	if string(kept) != "keep-me" {
		t.Fatalf("expected existing file preserved when overwrite=false, got %q", kept)
	}

	// 5. ReplaceServerJar validation & conflict & missing dir & error paths.
	if r := mgr.ReplaceServerJar(SetupRequest{}); r.Success {
		t.Fatal("expected server_id required error")
	}
	if r := mgr.ReplaceServerJar(SetupRequest{ServerID: "s1", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER}); r.Success {
		t.Fatal("expected version required error")
	}
	mgr.mu.Lock()
	mgr.inProgress["busy-srv"] = struct{}{}
	mgr.mu.Unlock()
	if r := mgr.ReplaceServerJar(SetupRequest{ServerID: "busy-srv", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM, CustomJarURL: jarSrv.URL}); r.Success {
		t.Fatal("expected setup already in progress error")
	}
	mgr.mu.Lock()
	delete(mgr.inProgress, "busy-srv")
	mgr.mu.Unlock()
	if r := mgr.ReplaceServerJar(SetupRequest{ServerID: "no-dir-srv", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM, CustomJarURL: jarSrv.URL}); r.Success {
		t.Fatal("expected server directory not found error")
	}
	// ReplaceServerJar success with custom jar URL.
	if r := mgr.ReplaceServerJar(SetupRequest{ServerID: "grp-1", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM, CustomJarURL: jarSrv.URL}); !r.Success {
		t.Fatalf("ReplaceServerJar custom failed: %s", r.Error)
	}
	// ReplaceServerJar download error (empty custom URL).
	if r := mgr.ReplaceServerJar(SetupRequest{ServerID: "grp-1", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM}); r.Success {
		t.Fatal("expected ReplaceServerJar download error")
	}

	// 6. Helper error branches: restoreTemplateWorldDirs, createDirectories, copyDirectory, countFiles, copyFile, applyProvisionProxyForwarding.
	if err := mgr.restoreTemplateWorldDirs("missing-tpl", t.TempDir()); err != nil {
		t.Fatalf("restoreTemplateWorldDirs missing should return nil: %v", err)
	}
	if err := mgr.createDirectories(blocker); err == nil {
		t.Fatal("expected createDirectories error over file")
	}
	if err := copyDirectory(filepath.Join(t.TempDir(), "missing"), t.TempDir(), false, func() {}); err == nil {
		t.Fatal("expected copyDirectory missing error")
	}
	if _, err := countFiles(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected countFiles missing error")
	}
	if err := copyFile(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "dst")); err == nil {
		t.Fatal("expected copyFile missing src error")
	}
	if err := copyFile(filepath.Join(tplDir, "motd.txt"), filepath.Join(blocker, "dst")); err == nil {
		t.Fatal("expected copyFile MkdirAll error")
	}
	if err := copyFile(filepath.Join(tplDir, "motd.txt"), t.TempDir()); err == nil {
		t.Fatal("expected copyFile dst-is-dir error")
	}
	// applyProvisionProxyForwarding error when server.properties is a directory.
	badPropsDir := t.TempDir()
	_ = fsperm.MkdirAll(filepath.Join(badPropsDir, "server.properties"))
	if err := applyProvisionProxyForwarding(SetupRequest{ProxyMode: true}, badPropsDir); err == nil {
		t.Fatal("expected applyProvisionProxyForwarding error")
	}
	if err := applyProvisionProxyForwarding(SetupRequest{ProxyMode: true}, t.TempDir()); err != nil {
		t.Fatalf("applyProvisionProxyForwarding without secret or legacy bungee: %v", err)
	}
}
