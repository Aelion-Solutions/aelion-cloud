package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/modules"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestFilterBaseEnvironment_StripsDaemonSecrets(t *testing.T) {
	rawEnv := []string{
		"PATH=/usr/local/bin:/usr/bin",
		"HOME=/home/aelion",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"TZ=UTC",
		"TMPDIR=/tmp",
		"TERM=xterm-256color",
		"AELION_DAEMON_TOKEN=super-secret",
		"JWT_SECRET=panel-jwt-secret",
		"DATABASE_URL=postgres://user:pass@db/aelion",
		"AWS_SECRET_ACCESS_KEY=aws-secret",
		"CUSTOM_SECRET_KEY=do-not-leak",
	}
	if runtime.GOOS == "windows" {
		rawEnv = append(rawEnv, `SYSTEMROOT=C:\Windows`, `WINDIR=C:\Windows`, `COMSPEC=C:\Windows\System32\cmd.exe`, `TEMP=C:\Temp`, `TMP=C:\Temp`)
	}

	filtered := filterBaseEnvironment(rawEnv)
	got := make(map[string]string, len(filtered))
	for _, entry := range filtered {
		k, v, ok := strings.Cut(entry, "=")
		if ok {
			got[strings.ToUpper(k)] = v
		}
	}

	for _, allowed := range []string{"PATH", "HOME", "LANG", "LC_ALL", "TZ", "TMPDIR", "TERM"} {
		if _, ok := got[allowed]; !ok {
			t.Errorf("allowed env var %q missing after filterBaseEnvironment", allowed)
		}
	}
	for _, leaked := range []string{"AELION_DAEMON_TOKEN", "JWT_SECRET", "DATABASE_URL", "AWS_SECRET_ACCESS_KEY", "CUSTOM_SECRET_KEY"} {
		if _, ok := got[leaked]; ok {
			t.Errorf("daemon secret %q leaked into child process environment", leaked)
		}
	}
}

func TestSanitizeProcessEnvironment_BlocksExpandedInjectionKeys(t *testing.T) {
	in := map[string]string{
		"IBM_JAVA_OPTIONS":    "-javaagent:/tmp/x.jar",
		"OPENJ9_JAVA_OPTIONS": "-agentpath:/tmp/x.so",
		"BASH_ENV":            "/tmp/pwn.sh",
		"ENV":                 "/tmp/pwn.sh",
		"GCONV_PATH":          "/tmp/gconv",
		"COMSPEC":             "C:\\evil.exe",
		"AELION_AERO_TOKEN":   "spoof",
		"BAD=KEY":             "1",
		"NULL\x00KEY":         "1",
		"NULL_VAL":            "abc\x00def",
		"SAFE_PLUGIN_OPT":     "enabled",
	}
	out := sanitizeProcessEnvironment(in)
	if len(out) != 1 || out["SAFE_PLUGIN_OPT"] != "enabled" {
		t.Fatalf("unexpected sanitized env: %+v", out)
	}
}

func TestValidateJavaBinary_StrictProductionPolicy(t *testing.T) {
	setupServerTestConfig(t)
	origAllowTemp := allowTempJavaInTests
	allowTempJavaInTests = false
	t.Cleanup(func() { allowTempJavaInTests = origAllowTemp })

	// Disallowed binaries & locations.
	badPaths := []string{
		"/bin/sh",
		"/bin/bash",
		"/usr/bin/python3",
		"cmd.exe",
		"./java",
		"sub/java",
		filepath.ToSlash(filepath.Join(config.C.Paths.Servers, "srv-1", "java")),
		filepath.ToSlash(filepath.Join(t.TempDir(), "java")),
	}
	for _, p := range badPaths {
		if err := validateJavaBinary(p); err == nil {
			t.Errorf("validateJavaBinary(%q) = nil, want rejection", p)
		}
	}

	// Symlink named java pointing to non-java binary must be rejected even if temp allowed.
	allowTempJavaInTests = true
	tmpDir := t.TempDir()
	fakeShell := filepath.Join(tmpDir, "sh")
	if err := os.WriteFile(fakeShell, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	symName := "java"
	if runtime.GOOS == "windows" {
		symName = "java.exe"
	}
	symPath := filepath.Join(tmpDir, symName)
	if err := os.Symlink(fakeShell, symPath); err == nil {
		if err := validateJavaBinary(filepath.ToSlash(symPath)); err == nil {
			t.Fatal("validateJavaBinary must reject symlink named java pointing to non-java executable")
		}
	}
}

func TestStartServer_RejectsUnsafeJvmArgs(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}
	srvDir := filepath.Join(config.C.Paths.Servers, "srv-jvm")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srvDir, "server.jar"), []byte("jar")); err != nil {
		t.Fatal(err)
	}

	badArgSets := [][]string{
		{"-Xmx16G"},
		{"-Xms4G"},
		{"-Xms512M", "-Xmx16G"},
		{"-XX:OnOutOfMemoryError=/bin/sh"},
		{"-javaagent:/tmp/evil.jar"},
		{"@/etc/passwd"},
		{"-Djava.security.policy=/tmp/all.policy"},
	}
	for _, args := range badArgSets {
		_, err := mgr.StartServer(Info{
			ID:       "srv-jvm",
			JavaPath: "java",
			Memory:   1024,
			JvmArgs:  args,
		})
		if err == nil {
			t.Errorf("StartServer allowed unsafe JvmArgs %v", args)
		}
	}

	// Legacy pre-hardening servers stored ["-Xms512M"] in Postgres; stripLegacyDefaultXms
	// must strip only that exact legacy default while preserving safe flags and rejecting others.
	got, stripped := stripLegacyDefaultXms([]string{"-Xms512M", "-XX:+UseG1GC"})
	if !stripped || len(got) != 1 || got[0] != "-XX:+UseG1GC" {
		t.Fatalf("stripLegacyDefaultXms(legacy) = %v, stripped=%v", got, stripped)
	}
	got2, stripped2 := stripLegacyDefaultXms([]string{"-Xms4G", "-Xmx8G"})
	if stripped2 || len(got2) != 2 {
		t.Fatalf("stripLegacyDefaultXms must not strip arbitrary -Xms/-Xmx: got=%v stripped=%v", got2, stripped2)
	}

	// Live StartServer with legacy ["-Xms512M", "-XX:+UseG1GC"] starts cleanly.
	javaBin := w3FakeJavaPath(t)
	statusCh := make(chan StatusEvent, 8)
	mgr.SetEventHandlers(nil, func(ev StatusEvent) {
		select {
		case statusCh <- ev:
		default:
		}
	}, nil)
	started, err := mgr.StartServer(Info{
		ID:       "srv-jvm",
		Name:     "LegacyXms",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		JavaPath: javaBin,
		Memory:   1024,
		JvmArgs:  []string{"-Xms512M", "-XX:+UseG1GC"},
	})
	if err != nil || !started {
		t.Fatalf("StartServer must allow legacy -Xms512M server to start: started=%v err=%v", started, err)
	}
	w3WaitStatus(t, statusCh, cloudv2.ServerStatus_SERVER_STATUS_RUNNING, 5*time.Second)
	_, _ = mgr.StopServer("srv-jvm", true)
}

func TestReadOutput_HandlesOversizedLineWithoutDeadlockAndDetectsReady(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	var mu sync.Mutex
	var lines []ConsoleMessage
	var statuses []StatusEvent
	mgr.OnConsole = func(msg ConsoleMessage) {
		mu.Lock()
		lines = append(lines, msg)
		mu.Unlock()
	}
	mgr.OnStatus = func(ev StatusEvent) {
		mu.Lock()
		statuses = append(statuses, ev)
		mu.Unlock()
	}

	rs := &runningServer{
		info:      Info{ID: "srv-bigline", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER},
		pid:       os.Getpid(),
		status:    cloudv2.ServerStatus_SERVER_STATUS_STARTING,
		startedAt: time.Now(),
	}
	mgr.servers["srv-bigline"] = rs

	// 256 KiB single line (4x bufio.Scanner's 64 KiB token limit) followed by Ready line.
	hugeLine := strings.Repeat("A", 256*1024)
	stream := hugeLine + "\n" + `[12:00:01 INFO]: Done (0.500s)! For help, type "help"` + "\n"
	mgr.readOutput("srv-bigline", strings.NewReader(stream), cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, rs)

	mu.Lock()
	defer mu.Unlock()
	if len(lines) != 2 {
		t.Fatalf("expected 2 emitted lines (truncated huge line + ready line), got %d", len(lines))
	}
	if !strings.HasSuffix(lines[0].Content, "... [truncated]") {
		t.Fatalf("expected oversized line truncation marker, got suffix %q", lines[0].Content[max(0, len(lines[0].Content)-24):])
	}
	if len(lines[0].Content) > maxConsoleLineBytes+32 {
		t.Fatalf("truncated line too large: %d", len(lines[0].Content))
	}
	if len(statuses) != 1 || statuses[0].Status != cloudv2.ServerStatus_SERVER_STATUS_RUNNING {
		t.Fatalf("expected RUNNING status after oversized line, got %+v", statuses)
	}
}

func TestKillStaleRuntimeServers_IgnoresLegacyUserFileAndVerifiesProcessIdentity(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	origAllowHelper := allowTestHelperKillInTests
	allowTestHelperKillInTests = false
	t.Cleanup(func() { allowTestHelperKillInTests = origAllowHelper })

	// 1. User-writable legacy .aelion-runtime.ae containing a live non-Java PID must
	// be removed as legacy cleanup WITHOUT signaling/killing that process.
	srvDir := filepath.Join(config.C.Paths.Servers, "srv-tamper")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	helper := spawnServerHelper(t, "sleep")
	legacyRec, _ := json.Marshal(runtimeRecord{
		ServerID:  "srv-tamper",
		PID:       helper.Process.Pid,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	})
	legacyPath := filepath.Join(srvDir, ".aelion-runtime.ae")
	if err := fsperm.WriteFile(legacyPath, legacyRec); err != nil {
		t.Fatal(err)
	}

	killed, err := mgr.KillStaleRuntimeServers()
	if err != nil {
		t.Fatalf("KillStaleRuntimeServers: %v", err)
	}
	if killed != 0 {
		t.Fatalf("must NOT kill PID from user-writable legacy .aelion-runtime.ae, killed=%d", killed)
	}
	if !processAlive(helper.Process.Pid) {
		t.Fatal("helper process was killed from tampered user-writable .aelion-runtime.ae")
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatal("expected legacy .aelion-runtime.ae removed from server dir")
	}

	// 2. Private runtime record pointing to a non-Java process (PID reuse by non-Java)
	// must NOT be killed in strict production mode.
	nonJavaRec, _ := json.Marshal(runtimeRecord{
		ServerID:  "srv-nonjava",
		PID:       helper.Process.Pid,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if err := fsperm.WriteFilePrivate(mgr.runtimeRecordPath("srv-nonjava"), nonJavaRec); err != nil {
		t.Fatal(err)
	}
	killed, err = mgr.KillStaleRuntimeServers()
	if err != nil || killed != 0 {
		t.Fatalf("must NOT kill non-Java PID on reuse: killed=%d err=%v", killed, err)
	}
	if !processAlive(helper.Process.Pid) {
		t.Fatal("non-Java process was killed despite identity mismatch")
	}

	// 3. Private runtime record pointing to a Java binary with a MISMATCHED start time
	// (PID reused by another Java process) must NOT be killed.
	javaBin := w3FakeJavaPath(t)
	javaCmd := exec.Command(javaBin)
	javaCmd.Env = append(os.Environ(), "W3_FAKE_JAVA_MODE=ignore_stop")
	configureHiddenCommand(javaCmd)
	if err := javaCmd.Start(); err != nil {
		t.Fatalf("start fake java: %v", err)
	}
	javaDone := make(chan struct{})
	go func() {
		_ = javaCmd.Wait()
		close(javaDone)
	}()
	t.Cleanup(func() {
		if javaCmd.Process != nil {
			_ = javaCmd.Process.Kill()
		}
		<-javaDone
	})

	mismatchRec, _ := json.Marshal(runtimeRecord{
		ServerID:       "srv-java-reused",
		PID:            javaCmd.Process.Pid,
		StartedAt:      time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339),
		ProcessStartNS: time.Now().Add(-2 * time.Hour).UTC().UnixNano(),
		ExecutablePath: javaBin,
	})
	if err := fsperm.WriteFilePrivate(mgr.runtimeRecordPath("srv-java-reused"), mismatchRec); err != nil {
		t.Fatal(err)
	}
	killed, err = mgr.KillStaleRuntimeServers()
	if err != nil || killed != 0 {
		t.Fatalf("must NOT kill Java PID with mismatched start time: killed=%d err=%v", killed, err)
	}
	if !processAlive(javaCmd.Process.Pid) {
		t.Fatal("Java process with mismatched start time was killed")
	}

	// 4. Private runtime record written by writeRuntimeRecord (matching Java exe + OS start time) IS killed.
	if err := mgr.writeRuntimeRecord(&runningServer{
		info:      Info{ID: "srv-java-stale"},
		pid:       javaCmd.Process.Pid,
		startedAt: time.Now(),
	}); err != nil {
		t.Fatalf("writeRuntimeRecord: %v", err)
	}
	// Verify runtime record was NOT placed inside user server dir.
	if _, err := os.Stat(filepath.Join(config.C.Paths.Servers, "srv-java-stale", ".aelion-runtime.ae")); !os.IsNotExist(err) {
		t.Fatal("runtime record must not be stored inside user server dir")
	}

	killed, err = mgr.KillStaleRuntimeServers()
	if err != nil || killed != 1 {
		t.Fatalf("expected matching stale Java process killed: killed=%d err=%v", killed, err)
	}
	select {
	case <-javaDone:
	case <-time.After(5 * time.Second):
		t.Fatal("matching stale Java process did not exit")
	}
}

func TestStartServerAppliesModuleSetFirst(t *testing.T) {
	setupServerTestConfig(t)
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	const id = "srv-modules"
	serverDir := filepath.Join(config.C.Paths.Servers, id)
	if err := os.MkdirAll(serverDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "server.jar"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	jar := []byte("jar")
	raw := sha256.Sum256(jar)
	sum := hex.EncodeToString(raw[:])
	if err := modules.Default().PutChunk(modules.Chunk{SHA256: sum, UploadID: "u1", Content: jar, Final: true}); err != nil {
		t.Fatal(err)
	}
	set := modules.Set{LoaderEnabled: true, Files: []modules.File{
		{ID: "signs", Version: "1.0.0", File: "signs-1.0.0.jar", SHA256: sum, Target: modules.TargetModule},
	}}
	if missing, err := modules.Default().Sync(id, set); err != nil || len(missing) > 0 {
		t.Fatalf("sync: %v %v", missing, err)
	}

	mgr := &Manager{servers: make(map[string]*runningServer)}
	started, err := mgr.StartServer(Info{
		ID: id, Name: "Modules", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		JavaPath: w3FakeJavaPath(t), Memory: 512,
	})
	if err != nil || !started {
		t.Fatalf("start: started=%v err=%v", started, err)
	}
	t.Cleanup(func() { _, _ = mgr.StopServer(id, true) })
	if _, err := os.Stat(filepath.Join(serverDir, "plugins", "AelionAero", "modules.json")); err != nil {
		t.Fatalf("modules.json must exist once the process runs: %v", err)
	}
}
