package provision

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func init() {
	log.InitTest()
}

func setupTestConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	config.C.Paths.Servers = filepath.Join(dir, "servers")
	config.C.Paths.Templates = filepath.Join(dir, "templates")
	config.C.Paths.Cache = filepath.Join(dir, ".cache")
	if err := fsperm.MkdirAll(config.C.Paths.Servers); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(config.C.Paths.Templates); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(config.C.Paths.Cache); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSetupServer_RejectsConcurrentSetupForSameServer(t *testing.T) {
	setupTestConfig(t)
	mgr := &Manager{inProgress: make(map[string]struct{})}

	// Manually lock a server ID.
	mgr.mu.Lock()
	mgr.inProgress["srv-1"] = struct{}{}
	mgr.mu.Unlock()

	result := mgr.SetupServer(SetupRequest{ServerID: "srv-1"})
	if result.Success {
		t.Fatal("expected setup to fail for concurrent request")
	}
	if result.Error != "setup already in progress" {
		t.Errorf("error = %q, want %q", result.Error, "setup already in progress")
	}
}

func TestSetupServer_AllowsDifferentServers(t *testing.T) {
	setupTestConfig(t)
	mgr := &Manager{inProgress: make(map[string]struct{})}

	// Lock srv-1
	mgr.mu.Lock()
	mgr.inProgress["srv-1"] = struct{}{}
	mgr.mu.Unlock()

	// srv-2 should not be rejected due to srv-1 lock.
	// It will fail for other reasons (no software), but not "already in progress".
	result := mgr.SetupServer(SetupRequest{
		ServerID: "srv-2",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED,
	})
	if result.Error == "setup already in progress" {
		t.Fatal("srv-2 should not be rejected by srv-1's lock")
	}
}

func TestSetupServer_ProgressHandlerCalled(t *testing.T) {
	setupTestConfig(t)
	mgr := &Manager{inProgress: make(map[string]struct{})}

	var stages []string
	mgr.SetProgressHandler(func(p SetupProgress) {
		stages = append(stages, p.Stage)
	})

	// Will fail at download stage (unsupported software), but progress should still fire.
	mgr.SetupServer(SetupRequest{
		ServerID: "srv-progress",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED,
	})

	if len(stages) < 2 {
		t.Fatalf("expected at least 2 progress events, got %d: %v", len(stages), stages)
	}
	if stages[0] != "download" {
		t.Errorf("first stage = %q, want %q", stages[0], "download")
	}
	// Last event should be "error" since download fails.
	last := stages[len(stages)-1]
	if last != "error" {
		t.Errorf("last stage = %q, want %q", last, "error")
	}
}

func TestSetupServer_ReleasesLockOnCompletion(t *testing.T) {
	setupTestConfig(t)
	mgr := &Manager{inProgress: make(map[string]struct{})}

	// Run setup (will fail, but should release lock).
	mgr.SetupServer(SetupRequest{
		ServerID: "srv-lock",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED,
	})

	if mgr.IsSetupInProgress("srv-lock") {
		t.Fatal("server lock not released after failed setup")
	}
}

func TestSetupServer_ReleasesLockConcurrently(t *testing.T) {
	setupTestConfig(t)
	mgr := &Manager{inProgress: make(map[string]struct{})}

	var wg sync.WaitGroup
	var successCount atomic.Int32
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			result := mgr.SetupServer(SetupRequest{
				ServerID: "srv-concurrent",
				Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED,
			})
			// One might fail with "already in progress", others fail at download.
			if result.Error == "setup already in progress" {
				return
			}
			successCount.Add(1)
		}(i)
	}
	wg.Wait()

	if mgr.IsSetupInProgress("srv-concurrent") {
		t.Fatal("server lock not released after concurrent setup attempts")
	}
}

func TestIsSetupInProgress(t *testing.T) {
	mgr := &Manager{inProgress: make(map[string]struct{})}

	if mgr.IsSetupInProgress("srv-1") {
		t.Fatal("expected false for untracked server")
	}

	mgr.mu.Lock()
	mgr.inProgress["srv-1"] = struct{}{}
	mgr.mu.Unlock()

	if !mgr.IsSetupInProgress("srv-1") {
		t.Fatal("expected true for tracked server")
	}
}

func TestNormalizeStartupJar(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"simple jar", "server.jar", "server.jar", false},
		{"nested path", "libs/paper.jar", "libs/paper.jar", false},
		{"backslash normalized", "libs\\paper.jar", "libs/paper.jar", false},
		{"whitespace trimmed", "  server.jar  ", "server.jar", false},
		{"empty string rejected", "", "", true},
		{"whitespace only rejected", "   ", "", true},
		{"absolute path rejected", "/root/server.jar", "", true},
		{"traversal rejected", "../server.jar", "", true},
		{"nested traversal rejected", "libs/../../../etc/passwd", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeStartupJar(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("normalizeStartupJar(%q) error = %v, wantErr = %v", tt.input, err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("normalizeStartupJar(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestWriteStartupConfig(t *testing.T) {
	mgr := &Manager{inProgress: make(map[string]struct{})}
	dir := t.TempDir()

	if err := mgr.writeStartupConfig(dir, "custom.jar", "template-entrypoint"); err != nil {
		t.Fatalf("writeStartupConfig() unexpected error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, startupConfigFile))
	if err != nil {
		t.Fatalf("failed to read startup config: %v", err)
	}

	var cfg map[string]string
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("invalid JSON in startup config: %v", err)
	}
	if cfg["startupJar"] != "custom.jar" {
		t.Errorf("startupJar = %q, want %q", cfg["startupJar"], "custom.jar")
	}
	if cfg["source"] != "template-entrypoint" {
		t.Errorf("source = %q, want %q", cfg["source"], "template-entrypoint")
	}
	if cfg["generatedAt"] == "" {
		t.Error("generatedAt is empty")
	}
}

func TestCreateEula(t *testing.T) {
	mgr := &Manager{inProgress: make(map[string]struct{})}
	dir := t.TempDir()

	if err := mgr.createEula(dir); err != nil {
		t.Fatalf("createEula() unexpected error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
	if err != nil {
		t.Fatalf("failed to read eula.txt: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "eula=true") {
		t.Error("eula.txt does not contain 'eula=true'")
	}
}

func TestCreateDirectories(t *testing.T) {
	mgr := &Manager{inProgress: make(map[string]struct{})}
	dir := t.TempDir()

	if err := mgr.createDirectories(dir); err != nil {
		t.Fatalf("createDirectories() unexpected error: %v", err)
	}

	for _, sub := range []string{"plugins", "logs"} {
		path := filepath.Join(dir, sub)
		info, err := os.Stat(path)
		if err != nil {
			t.Errorf("directory %q not created: %v", sub, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("%q is not a directory", sub)
		}
	}
}

func TestCopyDirectory(t *testing.T) {
	src := t.TempDir()
	dest := t.TempDir()

	// Create source structure.
	if err := fsperm.WriteFile(filepath.Join(src, "file1.txt"), []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(src, "subdir")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(src, "subdir", "file2.txt"), []byte("world")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(src, ".manifest.ae"), []byte("skip-me")); err != nil {
		t.Fatal(err)
	}

	filesCopied := 0
	err := copyDirectory(src, dest, false, func() { filesCopied++ })
	if err != nil {
		t.Fatalf("copyDirectory() unexpected error: %v", err)
	}

	// Verify files copied.
	data, err := os.ReadFile(filepath.Join(dest, "file1.txt"))
	if err != nil || string(data) != "hello" {
		t.Errorf("file1.txt not copied correctly")
	}
	data, err = os.ReadFile(filepath.Join(dest, "subdir", "file2.txt"))
	if err != nil || string(data) != "world" {
		t.Errorf("subdir/file2.txt not copied correctly")
	}

	// .manifest.ae should be skipped.
	if _, err := os.Stat(filepath.Join(dest, ".manifest.ae")); err == nil {
		t.Error(".manifest.ae should have been skipped")
	}

	if filesCopied != 2 {
		t.Errorf("filesCopied = %d, want 2", filesCopied)
	}
}

func TestCopyDirectory_SkipExisting(t *testing.T) {
	src := t.TempDir()
	dest := t.TempDir()

	if err := fsperm.WriteFile(filepath.Join(src, "existing.txt"), []byte("new-content")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dest, "existing.txt"), []byte("old-content")); err != nil {
		t.Fatal(err)
	}

	err := copyDirectory(src, dest, true, func() {})
	if err != nil {
		t.Fatalf("copyDirectory() unexpected error: %v", err)
	}

	// File should retain old content when skipExisting=true.
	data, _ := os.ReadFile(filepath.Join(dest, "existing.txt"))
	if string(data) != "old-content" {
		t.Errorf("existing file overwritten, got %q", data)
	}
}

func TestCopyFile(t *testing.T) {
	src := filepath.Join(t.TempDir(), "source.jar")
	dest := filepath.Join(t.TempDir(), "nested", "dest.jar")
	if err := fsperm.WriteFile(src, []byte("binary-data")); err != nil {
		t.Fatal(err)
	}

	if err := copyFile(src, dest); err != nil {
		t.Fatalf("copyFile() unexpected error: %v", err)
	}
	data, _ := os.ReadFile(dest)
	if string(data) != "binary-data" {
		t.Errorf("copied content = %q, want %q", data, "binary-data")
	}
}

func TestCountFiles(t *testing.T) {
	dir := t.TempDir()
	if err := fsperm.WriteFile(filepath.Join(dir, "a.txt"), []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, "b.txt"), []byte("b")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, "sub", "c.txt"), []byte("c")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(dir, ".manifest.ae"), []byte("skip")); err != nil {
		t.Fatal(err)
	}

	count, err := countFiles(dir)
	if err != nil {
		t.Fatalf("countFiles() unexpected error: %v", err)
	}
	if count != 3 {
		t.Errorf("countFiles() = %d, want 3 (skipping .manifest.ae)", count)
	}
}
