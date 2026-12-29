package server

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func init() {
	log.InitTest()
}

func setupServerTestConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	config.C.Paths.Servers = filepath.Join(dir, "servers")
	if err := fsperm.MkdirAll(config.C.Paths.Servers); err != nil {
		t.Fatal(err)
	}
	return dir
}

// --- isValidJavaPath tests ---

func TestIsValidJavaPath(t *testing.T) {
	tests := []struct {
		name  string
		path  string
		valid bool
	}{
		{"standard unix", "/usr/bin/java", true},
		{"standard windows", "C:/Program Files/Java/bin/java.exe", true},
		{"bare java", "java", true},
		{"empty rejected", "", false},
		{"too long rejected", string(make([]byte, 513)), false},
		{"semicolon rejected", "/usr/bin/java;rm -rf /", false},
		{"pipe rejected", "/usr/bin/java|cat", false},
		{"ampersand rejected", "/usr/bin/java&bg", false},
		{"dollar rejected", "/usr/bin/$JAVA", false},
		{"backtick rejected", "/usr/bin/`java`", false},
		{"backslash rejected", "/usr/bin\\java", false},
		{"newline rejected", "/usr/bin/java\n", false},
		{"null byte rejected", "/usr/bin/java\x00", false},
		{"traversal rejected", "/usr/../../../etc/passwd", false},
		{"non-java basename rejected", "/tmp/evil", false},
		{"uploaded binary named java still basename-ok", "/data/servers/s1/java", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isValidJavaPath(tt.path); got != tt.valid {
				t.Errorf("isValidJavaPath(%q) = %v, want %v", tt.path, got, tt.valid)
			}
		})
	}
}

func TestSanitizeProcessEnvironment(t *testing.T) {
	in := map[string]string{
		"LD_PRELOAD":        "./evil.so",
		"JAVA_TOOL_OPTIONS": "-agentpath:/tmp/x",
		"MINECRAFT_EULA":    "true",
		"ld_library_path":   "/evil",
	}
	out := sanitizeProcessEnvironment(in)
	if _, ok := out["LD_PRELOAD"]; ok {
		t.Fatal("LD_PRELOAD must be stripped")
	}
	if _, ok := out["JAVA_TOOL_OPTIONS"]; ok {
		t.Fatal("JAVA_TOOL_OPTIONS must be stripped")
	}
	if _, ok := out["ld_library_path"]; ok {
		t.Fatal("ld_library_path must be stripped")
	}
	if out["MINECRAFT_EULA"] != "true" {
		t.Fatalf("safe env var lost: %+v", out)
	}
}

func TestBuildProcessEnvironment_InjectsAuthoritativeServerIdentity(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"AELION_SERVER_ID=stale-id",
		"AELION_SERVER_NAME=stale-name",
	}
	userEnv := map[string]string{
		"AELION_SERVER_ID":   "spoofed-id",
		"AELION_SERVER_NAME": "spoofed-name",
		"MINECRAFT_EULA":     "true",
	}
	got := buildProcessEnvironment(base, userEnv, Info{ID: "srv_123", Name: "lobby-abc-1"})
	counts := map[string]int{}
	vals := map[string]string{}
	for _, entry := range got {
		for i := 0; i < len(entry); i++ {
			if entry[i] == '=' {
				k := entry[:i]
				counts[k]++
				vals[k] = entry[i+1:]
				break
			}
		}
	}
	if vals["AELION_SERVER_ID"] != "srv_123" || counts["AELION_SERVER_ID"] != 1 {
		t.Fatalf("unexpected AELION_SERVER_ID: val=%q count=%d", vals["AELION_SERVER_ID"], counts["AELION_SERVER_ID"])
	}
	if vals["AELION_SERVER_NAME"] != "lobby-abc-1" || counts["AELION_SERVER_NAME"] != 1 {
		t.Fatalf("unexpected AELION_SERVER_NAME: val=%q count=%d", vals["AELION_SERVER_NAME"], counts["AELION_SERVER_NAME"])
	}
	if vals["MINECRAFT_EULA"] != "true" {
		t.Fatalf("safe user env lost: %+v", vals)
	}
}

func TestJavaPathUnderManagedRoot(t *testing.T) {
	root := t.TempDir()
	under := filepath.Join(root, "srv1", "java")
	if !javaPathUnderManagedRoot(under, root) {
		t.Fatal("expected path under root to be detected")
	}
	if javaPathUnderManagedRoot("/usr/bin/java", root) {
		t.Fatal("system java must not be treated as under managed root")
	}
	if javaPathUnderManagedRoot("java", root) {
		t.Fatal("bare java must not be treated as under managed root")
	}
}

// --- sanitizeCommand tests ---

func TestSanitizeCommand(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"simple command", "say hello", "say hello"},
		{"strips newlines", "say hello\nworld", "say helloworld"},
		{"strips carriage return", "say\r\nhello", "sayhello"},
		{"strips control chars", "say\x00\x01hello", "sayhello"},
		{"trims whitespace", "  stop  ", "stop"},
		{"truncates at 1000 chars", string(make([]byte, 1100)), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeCommand(tt.input)
			if tt.name == "truncates at 1000 chars" {
				if len(got) > 1000 {
					t.Errorf("sanitizeCommand() length = %d, want <= 1000", len(got))
				}
				return
			}
			if got != tt.want {
				t.Errorf("sanitizeCommand(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// --- normalizeStartupJar tests ---

func TestNormalizeStartupJar(t *testing.T) {
	tests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{"server.jar", "server.jar", false},
		{"libs/custom.jar", "libs/custom.jar", false},
		{"libs\\custom.jar", "libs/custom.jar", false},
		{"  server.jar  ", "server.jar", false},
		{"", "", true},
		{"   ", "", true},
		{"/absolute.jar", "", true},
		{"../escape.jar", "", true},
		{"sub/../../../etc", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := normalizeStartupJar(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr = %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("result = %q, want %q", got, tt.want)
			}
		})
	}
}

// --- resolveStartupJar tests ---

func TestResolveStartupJar_DefaultWhenNoConfig(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	serverDir := filepath.Join(config.C.Paths.Servers, "srv-1")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "server.jar"), []byte("jar")); err != nil {
		t.Fatal(err)
	}

	jar, err := mgr.resolveStartupJar("srv-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if jar != "server.jar" {
		t.Errorf("jar = %q, want %q", jar, "server.jar")
	}
}

func TestResolveStartupJar_ReadsConfig(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	serverDir := filepath.Join(config.C.Paths.Servers, "srv-1")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "custom.jar"), []byte("jar")); err != nil {
		t.Fatal(err)
	}

	cfg := map[string]string{"startupJar": "custom.jar", "source": "test"}
	data, _ := json.Marshal(cfg)
	if err := fsperm.WriteFile(filepath.Join(serverDir, ".aelion-start.ae"), data); err != nil {
		t.Fatal(err)
	}

	jar, err := mgr.resolveStartupJar("srv-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if jar != "custom.jar" {
		t.Errorf("jar = %q, want %q", jar, "custom.jar")
	}
}

func TestResolveStartupJar_ErrorWhenJarMissing(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	serverDir := filepath.Join(config.C.Paths.Servers, "srv-1")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	// No server.jar exists.

	_, err := mgr.resolveStartupJar("srv-1")
	if err == nil {
		t.Fatal("expected error when jar file missing")
	}
}

func TestResolveStartupJar_RejectsTraversal(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	serverDir := filepath.Join(config.C.Paths.Servers, "srv-1")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}

	cfg := map[string]string{"startupJar": "../../../etc/passwd"}
	data, _ := json.Marshal(cfg)
	if err := fsperm.WriteFile(filepath.Join(serverDir, ".aelion-start.ae"), data); err != nil {
		t.Fatal(err)
	}

	_, err := mgr.resolveStartupJar("srv-1")
	if err == nil {
		t.Fatal("expected error for path traversal")
	}
}

// --- StartServer rejection tests ---

func TestStartServer_RejectsAlreadyRunningPID(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	// Inject a "running" server by using the current process PID (always alive).
	mgr.servers["srv-1"] = &runningServer{
		info:   Info{ID: "srv-1"},
		pid:    os.Getpid(),
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}

	ok, err := mgr.StartServer(Info{ID: "srv-1", JavaPath: "/usr/bin/java"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("StartServer() should return false for already running server")
	}
}

func TestStartServer_RejectsInvalidJavaPath(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	serverDir := filepath.Join(config.C.Paths.Servers, "srv-1")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "server.jar"), []byte("jar")); err != nil {
		t.Fatal(err)
	}

	_, err := mgr.StartServer(Info{ID: "srv-1", JavaPath: "/usr/bin/java;rm -rf /"})
	if err == nil {
		t.Fatal("expected error for unsafe java path")
	}
}

func TestStartServer_RejectsMissingServerDir(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	_, err := mgr.StartServer(Info{ID: "nonexistent", JavaPath: "/usr/bin/java"})
	if err == nil {
		t.Fatal("expected error for missing server directory")
	}
}

// --- SendCommand tests ---

func TestSendCommand_ReturnsFalseForUnknownServer(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	if mgr.SendCommand("unknown", "say hello") {
		t.Error("SendCommand() should return false for unknown server")
	}
}

func TestSendCommand_ReturnsFalseWithoutStdin(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	mgr.servers["srv-1"] = &runningServer{
		info:  Info{ID: "srv-1"},
		pid:   1,
		stdin: nil,
	}
	if mgr.SendCommand("srv-1", "say hello") {
		t.Error("SendCommand() should return false when stdin is nil")
	}
}

func TestSendCommand_ReturnsFalseForEmptyCommand(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	r, w, _ := os.Pipe()
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()
	mgr.servers["srv-1"] = &runningServer{
		info:  Info{ID: "srv-1"},
		stdin: w,
	}
	if mgr.SendCommand("srv-1", "") {
		t.Error("SendCommand() should return false for empty command")
	}
}

// --- GetServerStatus tests ---

func TestGetServerStatus_UnknownServer(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	_, found := mgr.GetServerStatus("unknown")
	if found {
		t.Error("GetServerStatus() should return false for unknown server")
	}
}

func TestGetServerStatus_KnownServer(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	mgr.servers["srv-1"] = &runningServer{
		info:   Info{ID: "srv-1"},
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}
	status, found := mgr.GetServerStatus("srv-1")
	if !found {
		t.Fatal("GetServerStatus() should return true for known server")
	}
	if status != cloudv2.ServerStatus_SERVER_STATUS_RUNNING {
		t.Errorf("status = %v, want RUNNING", status)
	}
}

// --- GetRunningServers tests ---

func TestGetRunningServers_Empty(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	ids := mgr.GetRunningServers()
	if len(ids) != 0 {
		t.Errorf("GetRunningServers() returned %d servers, want 0", len(ids))
	}
}

func TestGetRunningServers_MultipleServers(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	mgr.servers["srv-1"] = &runningServer{info: Info{ID: "srv-1"}}
	mgr.servers["srv-2"] = &runningServer{info: Info{ID: "srv-2"}}

	ids := mgr.GetRunningServers()
	if len(ids) != 2 {
		t.Errorf("GetRunningServers() returned %d servers, want 2", len(ids))
	}
}

func TestGetStartingServers_OnlyThoseStillBooting(t *testing.T) {
	mgr := &Manager{servers: map[string]*runningServer{
		"booting": {info: Info{ID: "booting"}, status: cloudv2.ServerStatus_SERVER_STATUS_STARTING},
		"ready":   {info: Info{ID: "ready"}, status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING},
	}}
	if ids := mgr.GetStartingServers(); len(ids) != 1 || ids[0] != "booting" {
		t.Errorf("GetStartingServers() = %v, want [booting]", ids)
	}
	if ids := mgr.GetRunningServers(); len(ids) != 2 {
		t.Errorf("GetRunningServers() = %v, want both servers", ids)
	}
}

// --- GetAllocatedResources tests ---

func TestGetAllocatedResources_SumsMemory(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	mgr.servers["srv-1"] = &runningServer{info: Info{ID: "srv-1", Memory: 1024}}
	mgr.servers["srv-2"] = &runningServer{info: Info{ID: "srv-2", Memory: 2048}}

	_, memory, _ := mgr.GetAllocatedResources()
	if memory != 3072 {
		t.Errorf("memory = %d, want 3072", memory)
	}

	cpuPct, memUsed, diskUsed := mgr.GetHostResourceUsage()
	if cpuPct < 0 || cpuPct > 100 || memUsed < 0 || diskUsed < 0 {
		t.Errorf("unexpected host resource usage: cpu=%v mem=%d disk=%d", cpuPct, memUsed, diskUsed)
	}
}

// --- Status event emission tests ---

func TestEmitStatus_CallsHandler(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	var received []StatusEvent
	mgr.OnStatus = func(ev StatusEvent) {
		received = append(received, ev)
	}
	mgr.emitStatus(StatusEvent{ServerID: "srv-1", Status: cloudv2.ServerStatus_SERVER_STATUS_STARTING})
	if len(received) != 1 {
		t.Fatalf("expected 1 event, got %d", len(received))
	}
	if received[0].ServerID != "srv-1" {
		t.Errorf("serverID = %q, want %q", received[0].ServerID, "srv-1")
	}
}

func TestEmitStatus_NilHandlerDoesNotPanic(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	mgr.OnStatus = nil
	mgr.emitStatus(StatusEvent{ServerID: "srv-1", Status: cloudv2.ServerStatus_SERVER_STATUS_STARTING})
}

// --- writeRuntimeRecord / removeRuntimeRecord tests ---

func TestWriteAndRemoveRuntimeRecord(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	serverDir := filepath.Join(config.C.Paths.Servers, "srv-1")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}

	rs := &runningServer{
		info:      Info{ID: "srv-1", Name: "Test"},
		pid:       12345,
		startedAt: time.Now(),
	}

	if err := mgr.writeRuntimeRecord(rs); err != nil {
		t.Fatalf("writeRuntimeRecord() error: %v", err)
	}

	path := mgr.runtimeRecordPath("srv-1")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("runtime record not written: %v", err)
	}
	var rec runtimeRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.PID != 12345 {
		t.Errorf("PID = %d, want 12345", rec.PID)
	}

	mgr.removeRuntimeRecord("srv-1")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("runtime record not removed")
	}
}

func TestWriteRuntimeRecord_SkipsZeroPID(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	rs := &runningServer{info: Info{ID: "srv-1"}, pid: 0}
	if err := mgr.writeRuntimeRecord(rs); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// --- KillStaleRuntimeServers tests ---

func TestKillStaleRuntimeServers_SkipsDeadProcesses(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	serverDir := filepath.Join(config.C.Paths.Servers, "srv-dead")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}

	rec := runtimeRecord{
		ServerID:   "srv-dead",
		PID:        99999999, // unlikely to be alive
		StartedAt:  time.Now().Format(time.RFC3339),
		ServerInfo: Info{ID: "srv-dead", Port: 25565},
	}
	data, _ := json.MarshalIndent(rec, "", "  ")
	if err := fsperm.WriteFile(mgr.runtimeRecordPath("srv-dead"), data); err != nil {
		t.Fatal(err)
	}

	count, err := mgr.KillStaleRuntimeServers()
	if err != nil {
		t.Fatalf("KillStaleRuntimeServers() error: %v", err)
	}
	if count != 0 {
		t.Errorf("killed = %d, want 0 (dead process)", count)
	}
	if _, err := os.Stat(mgr.runtimeRecordPath("srv-dead")); !os.IsNotExist(err) {
		t.Error("stale runtime record not cleaned up")
	}
}

func TestKillStaleRuntimeServers_DoesNotAdoptAlivePID(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	serverDir := filepath.Join(config.C.Paths.Servers, "srv-alive")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, ".aelion-server.ae"), []byte(`{}`)); err != nil {
		t.Fatal(err)
	}

	// Use an impossible-to-kill fake alive check path: write a record for a
	// non-existent PID that processAlive reports dead - adoption must not occur.
	rec := runtimeRecord{
		ServerID:   "srv-alive",
		PID:        99999998,
		StartedAt:  time.Now().Format(time.RFC3339),
		ServerInfo: Info{ID: "srv-alive", Port: 25565, Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER},
	}
	data, _ := json.MarshalIndent(rec, "", "  ")
	if err := fsperm.WriteFile(mgr.runtimeRecordPath("srv-alive"), data); err != nil {
		t.Fatal(err)
	}

	count, err := mgr.KillStaleRuntimeServers()
	if err != nil {
		t.Fatalf("KillStaleRuntimeServers() error: %v", err)
	}
	if count != 0 {
		t.Errorf("killed = %d, want 0", count)
	}
	if _, ok := mgr.servers["srv-alive"]; ok {
		t.Fatal("stale PID must not be adopted into the manager")
	}
	if _, err := os.Stat(mgr.runtimeRecordPath("srv-alive")); !os.IsNotExist(err) {
		t.Error("runtime record should be removed")
	}
}

// --- Concurrency safety ---

func TestConcurrentGetAndModify(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	mgr.servers["srv-1"] = &runningServer{
		info:   Info{ID: "srv-1", Memory: 1024},
		pid:    os.Getpid(),
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			mgr.GetServerStatus("srv-1")
		}()
		go func() {
			defer wg.Done()
			mgr.GetRunningServers()
		}()
	}
	wg.Wait()
}

func TestStopServer_NotRunning(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	ok, err := mgr.StopServer("missing", true)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if ok {
		t.Fatal("expected false when server not running")
	}
}

func TestStopServer_DeadPIDViaStopPID(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}
	var events []StatusEvent
	mgr.OnStatus = func(ev StatusEvent) { events = append(events, ev) }
	mgr.servers["srv-stop"] = &runningServer{
		info:   Info{ID: "srv-stop", Name: "StopMe"},
		pid:    999_999_991, // almost certainly not alive
		cmd:    nil,
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}
	ok, err := mgr.StopServer("srv-stop", true)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !ok {
		t.Fatal("expected stop success for dead pid")
	}
	if _, still := mgr.servers["srv-stop"]; still {
		t.Fatal("server should be removed from map")
	}
	if len(events) < 2 {
		t.Fatalf("expected STOPPING then STOPPED events, got %d", len(events))
	}
}

func TestKillServer_Unknown(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	if mgr.KillServer("missing") {
		t.Fatal("expected false")
	}
}

func TestStopAll_Empty(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	mgr.StopAll(context.Background())
	if n := len(mgr.GetRunningServers()); n != 0 {
		t.Fatalf("expected 0 servers, got %d", n)
	}
}

// TestStopAll_LiveProcess spawns a real long-running child process, registers
// it as a managed server, and verifies StopAll actually terminates it. This is
// the code path the daemon's gracefulShutdown relies on to stop Minecraft
// servers when the panel is offline - if this fails, `daemonctl stop` leaves
// managed servers alive.
func TestStopAll_LiveProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep binary; unix-only smoke")
	}
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	cmd := exec.Command("sleep", "600")
	if err := cmd.Start(); err != nil {
		t.Fatalf("spawn sleep: %v", err)
	}
	pid := cmd.Process.Pid
	go func() { _ = cmd.Wait() }()

	mgr.servers["srv-live"] = &runningServer{
		info:      Info{ID: "srv-live", Name: "Live"},
		pid:       pid,
		cmd:       cmd,
		status:    cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
		startedAt: time.Now(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mgr.StopAll(ctx)

	if processAlive(pid) {
		_ = cmd.Process.Kill()
		t.Fatalf("StopAll did not terminate managed server process pid=%d", pid)
	}
	if len(mgr.GetRunningServers()) != 0 {
		t.Fatalf("server map should be empty after StopAll, still have %v", mgr.GetRunningServers())
	}
}

// TestStopAll_GracefulViaStdin verifies StopAll writes the profile stop command
// to a managed server's stdin and lets it exit cleanly, instead of force-killing.
// This is the code path a Minecraft server needs to save the world on shutdown;
// if StopAll skipped it, `daemonctl stop` would look like a hard kill even when
// the graceful shutdown flow ran.
func TestStopAll_GracefulViaStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh; unix-only smoke")
	}
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	// Fake server: reads lines from stdin, exits 0 iff it receives "stop".
	// A force-kill (SIGKILL) shows up as a non-zero ProcessState.
	script := `while IFS= read -r line; do case "$line" in stop) exit 0 ;; esac; done; exit 99`
	cmd := exec.Command("/bin/sh", "-c", script)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("spawn sh: %v", err)
	}
	pid := cmd.Process.Pid
	waitDone := make(chan struct{})
	go func() { _ = cmd.Wait(); close(waitDone) }()

	mgr.servers["srv-graceful"] = &runningServer{
		info:      Info{ID: "srv-graceful", Name: "Graceful"},
		pid:       pid,
		cmd:       cmd,
		stdin:     stdin,
		status:    cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
		startedAt: time.Now(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	mgr.StopAll(ctx)

	select {
	case <-waitDone:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("child did not exit after StopAll")
	}

	if processAlive(pid) {
		_ = cmd.Process.Kill()
		t.Fatalf("process pid=%d still alive after StopAll", pid)
	}
	ps := cmd.ProcessState
	if ps == nil {
		t.Fatal("ProcessState nil")
	}
	if ps.ExitCode() != 0 {
		t.Fatalf("expected graceful exit code 0 (stdin 'stop' honored), got %d (signal=%v). Server was force-killed instead of gracefully asked to stop.", ps.ExitCode(), ps.Sys())
	}
}

func TestStopAll_DeadPIDs(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}
	mgr.servers["a"] = &runningServer{
		info: Info{ID: "a", Name: "A"}, pid: 999_999_992, cmd: nil,
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}
	mgr.servers["b"] = &runningServer{
		info: Info{ID: "b", Name: "B"}, pid: 999_999_993, cmd: nil,
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	mgr.StopAll(ctx)
	if len(mgr.GetRunningServers()) != 0 {
		t.Fatalf("expected all servers stopped, still have %v", mgr.GetRunningServers())
	}
}

func TestRestartServer_NotRunning(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	ok, err := mgr.RestartServer("missing")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if ok {
		t.Fatal("expected false")
	}
}

func TestSetEventHandlers_ConcurrentWithEmit(t *testing.T) {
	mgr := &Manager{servers: make(map[string]*runningServer)}
	var wg sync.WaitGroup
	wg.Add(4)

	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			prevC, prevS, prevSt := mgr.SetEventHandlers(
				func(ConsoleMessage) {},
				func(StatusEvent) {},
				func(Stats) {},
			)
			mgr.SetEventHandlers(prevC, prevS, prevSt)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			mgr.emitConsole(ConsoleMessage{ServerID: "s1", Content: "line"})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			mgr.emitStatus(StatusEvent{ServerID: "s1"})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			mgr.emitStats(Stats{ServerID: "s1"})
		}
	}()

	wg.Wait()
}

func TestCollectStats_ServerThatAnswersPingsIsReady(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			// One status response: packet length, packet ID 0, string length, JSON.
			body := `{"players":{"online":2,"max":20}}`
			_, _ = conn.Read(make([]byte, 512))
			_, _ = conn.Write(append([]byte{byte(len(body) + 2), 0, byte(len(body))}, body...))
			_, _ = conn.Read(make([]byte, 512))
			_ = conn.Close()
		}
	}()
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	starting := cloudv2.ServerStatus_SERVER_STATUS_STARTING
	member := func(id string, port int, age time.Duration) *runningServer {
		return &runningServer{info: Info{ID: id, Port: port}, status: starting, startedAt: time.Now().Add(-age)}
	}
	mgr := &Manager{servers: map[string]*runningServer{
		"custom": member("custom", port, time.Minute),
		"fresh":  member("fresh", port, time.Second),
		"hung":   member("hung", 1, time.Minute),
	}}
	mgr.collectStats()

	if s := mgr.servers["custom"]; s.status != cloudv2.ServerStatus_SERVER_STATUS_RUNNING || s.players == nil || s.players.Online != 2 {
		t.Errorf("custom = %v with players %+v, want RUNNING with 2 players", s.status, s.players)
	}
	for _, id := range []string{"fresh", "hung"} {
		if got := mgr.servers[id].status; got != starting {
			t.Errorf("%s = %v, want STARTING", id, got)
		}
	}
}
