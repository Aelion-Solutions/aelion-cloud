package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
)

const w3FakeJavaSource = `package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

func readVarInt(r io.Reader) (int, error) {
	var numRead, result int
	buf := make([]byte, 1)
	for {
		if _, err := io.ReadFull(r, buf); err != nil {
			return 0, err
		}
		val := int(buf[0] & 0x7f)
		result |= val << (7 * numRead)
		numRead++
		if numRead > 5 {
			return 0, fmt.Errorf("varint too big")
		}
		if (buf[0] & 0x80) == 0 {
			break
		}
	}
	return result, nil
}

func writeVarInt(v int) []byte {
	var out []byte
	u := uint32(v)
	for {
		b := byte(u & 0x7f)
		u >>= 7
		if u != 0 {
			b |= 0x80
		}
		out = append(out, b)
		if u == 0 {
			break
		}
	}
	return out
}

func serveStatusPing(port string) {
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return
	}
	go func() {
		defer ln.Close()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				// Read handshake packet
				if n, err := readVarInt(c); err == nil && n > 0 {
					_, _ = io.CopyN(io.Discard, c, int64(n))
				}
				// Read status request packet
				if n, err := readVarInt(c); err == nil && n > 0 {
					_, _ = io.CopyN(io.Discard, c, int64(n))
				}
				payload := "{\"players\":{\"max\":20,\"online\":7}}"
				var body []byte
				body = append(body, writeVarInt(0)...)
				body = append(body, writeVarInt(len(payload))...)
				body = append(body, []byte(payload)...)
				pkt := append(writeVarInt(len(body)), body...)
				_, _ = c.Write(pkt)
				_ = binary.BigEndian
			}(conn)
		}
	}()
}

func main() {
	mode := os.Getenv("W3_FAKE_JAVA_MODE")
	if port := os.Getenv("W3_STATUS_PORT"); port != "" {
		serveStatusPing(port)
	}
	switch mode {
	case "exit_stderr":
		fmt.Fprintln(os.Stderr, "fatal jvm init failure")
		os.Exit(3)
	case "crash_once":
		fmt.Println("[12:00:00 INFO]: Done (0.250s)! For help, type \"help\"")
		marker := os.Getenv("W3_CRASH_MARKER")
		if _, err := os.Stat(marker); os.IsNotExist(err) {
			_ = os.WriteFile(marker, []byte("1"), 0o600)
			os.Exit(2)
		}
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			if strings.TrimSpace(sc.Text()) == "stop" {
				os.Exit(0)
			}
		}
		os.Exit(0)
	case "ignore_stop":
		fmt.Println("[12:00:00 INFO]: Done (0.123s)! For help, type \"help\"")
		<-time.After(60 * time.Second)
	default:
		fmt.Println("[12:00:00 INFO]: Done (0.456s)! For help, type \"help\"")
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "stop" || line == "end" {
				fmt.Println("[12:00:01 INFO]: Stopping server")
				os.Exit(0)
			}
			fmt.Println("echo:" + line)
		}
		os.Exit(0)
	}
}
`

var (
	w3FakeJavaOnce  sync.Once
	w3FakeJavaBytes []byte
	w3FakeJavaErr   error
)

func w3FakeJavaPath(t *testing.T) string {
	t.Helper()
	w3FakeJavaOnce.Do(func() {
		tmp, err := os.MkdirTemp("", "w3-fakejava-build-*")
		if err != nil {
			w3FakeJavaErr = err
			return
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module w3fakejava\n\ngo 1.21\n"), 0o600); err != nil {
			w3FakeJavaErr = err
			return
		}
		if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(w3FakeJavaSource), 0o600); err != nil {
			w3FakeJavaErr = err
			return
		}
		outName := "java"
		if runtime.GOOS == "windows" {
			outName = "java.exe"
		}
		outPath := filepath.Join(tmp, outName)
		cmd := exec.Command("go", "build", "-o", outPath, ".")
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			w3FakeJavaErr = fmt.Errorf("build fake java: %w: %s", err, string(out))
			return
		}
		w3FakeJavaBytes, w3FakeJavaErr = os.ReadFile(outPath)
	})
	if w3FakeJavaErr != nil {
		t.Fatal(w3FakeJavaErr)
	}
	binName := "java"
	if runtime.GOOS == "windows" {
		binName = "java.exe"
	}
	dst := filepath.Join(t.TempDir(), binName)
	if err := os.WriteFile(dst, w3FakeJavaBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(dst)
}

func w3CreateServerDirWithJar(t *testing.T, serverID string) string {
	t.Helper()
	srvDir := filepath.Join(config.C.Paths.Servers, serverID)
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srvDir, "server.jar"), []byte("jar")); err != nil {
		t.Fatal(err)
	}
	return srvDir
}

func w3WaitStatus(t *testing.T, ch <-chan StatusEvent, want cloudv2.ServerStatus, timeout time.Duration) StatusEvent {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case ev := <-ch:
			if ev.Status == want {
				return ev
			}
		case <-timer.C:
			t.Fatalf("timed out waiting for status %v", want)
		}
	}
}

func TestW3StartStopRestartAndStatsLiveFakeJava(t *testing.T) {
	setupServerTestConfig(t)
	javaBin := w3FakeJavaPath(t)

	// Pick a free port for our fake Minecraft status-ping listener.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mcPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	srvID := "w3-live-1"
	srvDir := w3CreateServerDirWithJar(t, srvID)
	if err := servermetadata.Write(srvID, servermetadata.Record{
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Port:     mcPort,
	}); err != nil {
		t.Fatal(err)
	}

	// Set up a 200 OK Aero control endpoint so StopServer(true) covers tryAeroPluginShutdown success path.
	aeroTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer aeroTS.Close()
	_, aeroPortStr, _ := net.SplitHostPort(aeroTS.Listener.Addr().String())
	aeroPort, _ := strconv.Atoi(aeroPortStr)
	if err := aero.WriteConfig(srvDir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, aero.Config{
		ServerID: srvID,
		Token:    "tok",
		Control:  aero.Control{Enabled: true, Bind: "127.0.0.1", Port: aeroPort, Token: "ctrl"},
	}); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{servers: make(map[string]*runningServer)}
	statusCh := make(chan StatusEvent, 16)
	consoleCh := make(chan ConsoleMessage, 16)
	statsCh := make(chan Stats, 4)
	mgr.OnStatus = func(ev StatusEvent) { statusCh <- ev }
	mgr.OnConsole = func(msg ConsoleMessage) {
		select {
		case consoleCh <- msg:
		default:
		}
	}
	mgr.OnStats = func(st Stats) {
		select {
		case statsCh <- st:
		default:
		}
	}

	// Pre-populate a dead tracked entry so StartServer exercises stale-entry eviction.
	mgr.servers[srvID] = &runningServer{info: Info{ID: srvID}, pid: 99999998}

	// Leave Software unspecified and Port 0 so StartServer loads them from servermetadata.
	info := Info{
		ID:       srvID,
		Name:     "LivePaper",
		Memory:   512,
		JavaPath: javaBin,
		Environment: map[string]string{
			"W3_FAKE_JAVA_MODE": "ready_wait_stop",
			"W3_STATUS_PORT":    strconv.Itoa(mcPort),
		},
	}

	ok, err := mgr.StartServer(info)
	if err != nil || !ok {
		t.Fatalf("StartServer: ok=%v err=%v", ok, err)
	}

	w3WaitStatus(t, statusCh, cloudv2.ServerStatus_SERVER_STATUS_STARTING, 5*time.Second)
	readyEv := w3WaitStatus(t, statusCh, cloudv2.ServerStatus_SERVER_STATUS_RUNNING, 5*time.Second)
	if readyEv.BootDurationMs == nil || *readyEv.BootDurationMs != 456 {
		t.Fatalf("BootDurationMs = %v, want 456", readyEv.BootDurationMs)
	}

	// Duplicate StartServer while alive returns (false, nil).
	if ok2, err2 := mgr.StartServer(info); err2 != nil || ok2 {
		t.Fatalf("duplicate StartServer: ok=%v err=%v", ok2, err2)
	}

	// EnqueueStart on already running hits soft-reject branch.
	mgr.EnqueueStart(info)

	// Force info.Port = 0 on the tracked server to also cover stats.go metadata fallback + live status ping.
	mgr.mu.Lock()
	mgr.servers[srvID].info.Port = 0
	mgr.mu.Unlock()
	mgr.collectStats()
	select {
	case st := <-statsCh:
		if st.Players == nil || st.Players.Online != 7 || st.Players.Max != 20 {
			t.Fatalf("expected players 7/20 from live status ping, got %+v", st.Players)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for collected stats")
	}

	// SendCommand to live stdin.
	if !mgr.SendCommand(srvID, "say hello") {
		t.Fatal("expected SendCommand to succeed")
	}

	// RestartServer stops gracefully (hits Aero 200 OK + stdin stop) and restarts cleanly.
	if ok, err := mgr.RestartServer(srvID); err != nil || !ok {
		t.Fatalf("RestartServer: ok=%v err=%v", ok, err)
	}
	w3WaitStatus(t, statusCh, cloudv2.ServerStatus_SERVER_STATUS_RUNNING, 10*time.Second)

	// StopAll with live server (and nil ctx branch).
	var nilCtx context.Context
	mgr.StopAll(nilCtx)
	if st, running := mgr.GetServerStatus(srvID); running {
		t.Fatalf("expected server stopped after StopAll, still %v", st)
	}
}

func TestW3ForceStopAndStopPIDLiveProcess(t *testing.T) {
	setupServerTestConfig(t)
	javaBin := w3FakeJavaPath(t)

	mgr := &Manager{servers: make(map[string]*runningServer)}
	statusCh := make(chan StatusEvent, 8)
	mgr.OnStatus = func(ev StatusEvent) { statusCh <- ev }

	// 1. Force stop (graceful=false) on live process that ignores stop.
	srvID := "w3-force"
	w3CreateServerDirWithJar(t, srvID)
	ok, err := mgr.StartServer(Info{
		ID:       srvID,
		Name:     "ForceTest",
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Memory:   256,
		JavaPath: javaBin,
		Environment: map[string]string{
			"W3_FAKE_JAVA_MODE": "ignore_stop",
		},
	})
	if err != nil || !ok {
		t.Fatalf("StartServer: ok=%v err=%v", ok, err)
	}
	w3WaitStatus(t, statusCh, cloudv2.ServerStatus_SERVER_STATUS_RUNNING, 5*time.Second)

	if stopped, err := mgr.StopServer(srvID, false); err != nil || !stopped {
		t.Fatalf("StopServer(force): stopped=%v err=%v", stopped, err)
	}

	// 2. stopPID on live process with s.cmd == nil (covers signalStopProcess + deadline/terminate).
	cmd := exec.Command(javaBin)
	cmd.Env = append(os.Environ(), "W3_FAKE_JAVA_MODE=ignore_stop")
	configureHiddenCommand(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-done
	})

	mgr.servers["w3-pid-only"] = &runningServer{
		info:   Info{ID: "w3-pid-only", Name: "PIDOnly"},
		pid:    cmd.Process.Pid,
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}
	if stopped, err := mgr.StopServer("w3-pid-only", false); err != nil || !stopped {
		t.Fatalf("StopServer(pid-only): stopped=%v err=%v", stopped, err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("pid-only process did not exit")
	}
}

func TestW3WaitProcessAutoRestartOnCrash(t *testing.T) {
	setupServerTestConfig(t)
	javaBin := w3FakeJavaPath(t)

	srvID := "w3-autorestart"
	srvDir := w3CreateServerDirWithJar(t, srvID)
	marker := filepath.Join(srvDir, "crashed.once")

	mgr := &Manager{servers: make(map[string]*runningServer)}
	statusCh := make(chan StatusEvent, 16)
	mgr.OnStatus = func(ev StatusEvent) { statusCh <- ev }

	ok, err := mgr.StartServer(Info{
		ID:             srvID,
		Name:           "CrashRestart",
		Software:       cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Memory:         256,
		JavaPath:       javaBin,
		RestartOnCrash: true,
		MaxRestarts:    1,
		Environment: map[string]string{
			"W3_FAKE_JAVA_MODE": "crash_once",
			"W3_CRASH_MARKER":   marker,
		},
	})
	if err != nil || !ok {
		t.Fatalf("StartServer: ok=%v err=%v", ok, err)
	}

	// First run crashes -> waitProcess emits RESTARTING and restarts after 5s.
	w3WaitStatus(t, statusCh, cloudv2.ServerStatus_SERVER_STATUS_RESTARTING, 5*time.Second)
	// Second run sees marker and stays running until stopped.
	w3WaitStatus(t, statusCh, cloudv2.ServerStatus_SERVER_STATUS_RUNNING, 10*time.Second)

	if stopped, err := mgr.StopServer(srvID, true); err != nil || !stopped {
		t.Fatalf("StopServer after restart: stopped=%v err=%v", stopped, err)
	}
}

func TestW3ServerEdgeBranchesAndHelpers(t *testing.T) {
	setupServerTestConfig(t)

	// sanitizeProcessEnvironment empty + LD_/DYLD_ prefix filtering.
	if got := sanitizeProcessEnvironment(nil); got != nil {
		t.Fatalf("expected nil for empty env, got %v", got)
	}
	sanitized := sanitizeProcessEnvironment(map[string]string{
		"LD_CUSTOM":   "bad",
		"DYLD_CUSTOM": "bad",
		"SAFE_VAR":    "ok",
	})
	if _, ok := sanitized["LD_CUSTOM"]; ok {
		t.Fatal("LD_CUSTOM should be stripped")
	}
	if _, ok := sanitized["DYLD_CUSTOM"]; ok {
		t.Fatal("DYLD_CUSTOM should be stripped")
	}
	if sanitized["SAFE_VAR"] != "ok" {
		t.Fatalf("SAFE_VAR lost: %v", sanitized)
	}

	// buildProcessEnvironment skips malformed entries without '=' and daemon vars.
	env := buildProcessEnvironment([]string{"NOEQUALS", "AELION_SERVER_ID=old", "KEEP=1"}, nil, Info{ID: "id1", Name: "n1"})
	if !strings.Contains(strings.Join(env, "\n"), "KEEP=1") || strings.Contains(strings.Join(env, "\n"), "NOEQUALS") {
		t.Fatalf("unexpected env: %v", env)
	}

	// javaPathUnderManagedRoot empty/relative.
	if javaPathUnderManagedRoot("", config.C.Paths.Servers) {
		t.Fatal("empty javaPath should return false")
	}
	if javaPathUnderManagedRoot("java", config.C.Paths.Servers) {
		t.Fatal("relative javaPath should return false")
	}

	// sanitizeCommand truncation > 1000 chars.
	longCmd := strings.Repeat("a", 1200)
	if got := sanitizeCommand(longCmd); len(got) != 1000 {
		t.Fatalf("sanitizeCommand len = %d, want 1000", len(got))
	}

	// process helper zero/invalid PID guards.
	if processAlive(0) || processAlive(-1) {
		t.Fatal("non-positive PID must not be alive")
	}
	if err := terminateProcess(0); err != nil {
		t.Fatalf("terminateProcess(0): %v", err)
	}
	if err := signalStopProcess(0); err != nil {
		t.Fatalf("signalStopProcess(0): %v", err)
	}
	waitProcessExit(0, 10*time.Millisecond)
	// Dead PID terminate/signal does not fail.
	_ = terminateProcess(99999999)
	_ = signalStopProcess(99999999)

	// resolveStartupJar non-IsNotExist error (directory where .aelion-start.ae should be a file).
	mgr := &Manager{servers: make(map[string]*runningServer)}
	badCfgSrv := "w3-bad-start-cfg"
	if err := fsperm.MkdirAll(filepath.Join(config.C.Paths.Servers, badCfgSrv, ".aelion-start.ae")); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.resolveStartupJar(badCfgSrv); err == nil {
		t.Fatal("expected error reading directory as .aelion-start.ae")
	}

	// StartServer cmd.Start error when java path is a directory named java/java.exe.
	badJavaSrv := "w3-bad-java-exec"
	w3CreateServerDirWithJar(t, badJavaSrv)
	binName := "java"
	if runtime.GOOS == "windows" {
		binName = "java.exe"
	}
	javaDir := filepath.Join(t.TempDir(), binName)
	if err := os.MkdirAll(javaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.StartServer(Info{ID: badJavaSrv, JavaPath: filepath.ToSlash(javaDir), Memory: 256}); err == nil {
		t.Fatal("expected cmd.Start error when javaPath is a directory")
	}

	// StartServerQueued with MaxConcurrentStarts < 1 defaults to 2.
	origMax := config.C.Servers.MaxConcurrentStarts
	config.C.Servers.MaxConcurrentStarts = 0
	t.Cleanup(func() { config.C.Servers.MaxConcurrentStarts = origMax })
	qMgr := &Manager{servers: make(map[string]*runningServer)}
	qMgr.ensureStartQueue()
	if cap(qMgr.startQueue.sem) != 2 {
		t.Fatalf("start queue cap = %d, want 2", cap(qMgr.startQueue.sem))
	}

	// EnqueueStart suppresses ERROR status when shuttingDown is set.
	qMgr.BeginShutdown()
	errEmitted := make(chan StatusEvent, 1)
	qMgr.OnStatus = func(ev StatusEvent) { errEmitted <- ev }
	doneSync := make(chan struct{})
	qMgr.EnqueueStart(Info{ID: "nonexistent-shutdown-srv", JavaPath: "java"})
	time.AfterFunc(80*time.Millisecond, func() { close(doneSync) })
	select {
	case ev := <-errEmitted:
		t.Fatalf("unexpected status event during shutdown: %+v", ev)
	case <-doneSync:
	}

	// StopAll with already-cancelled context.
	cMgr := &Manager{servers: make(map[string]*runningServer)}
	cMgr.servers["s1"] = &runningServer{info: Info{ID: "s1"}, pid: 99999996}
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	cMgr.StopAll(cctx)

	// KillStaleRuntimeServers error when Servers root does not exist + non-dir file skipped.
	if err := os.WriteFile(filepath.Join(config.C.Paths.Servers, "plain-file.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.KillStaleRuntimeServers(); err != nil {
		t.Fatalf("KillStaleRuntimeServers with plain file: %v", err)
	}

	// CleanupOrphanServers & RemoveEphemeralServerData with plain file & missing/blocked root.
	if _, err := mgr.CleanupOrphanServers(nil, true); err != nil {
		t.Fatalf("CleanupOrphanServers with plain file: %v", err)
	}
	if err := mgr.RemoveEphemeralServerData(); err != nil {
		t.Fatalf("RemoveEphemeralServerData with plain file: %v", err)
	}

	// Missing Servers root causes ReadDir error in CleanupOrphanServers and KillStaleRuntimeServers.
	missingRoot := filepath.Join(t.TempDir(), "missing-servers")
	config.C.Paths.Servers = missingRoot
	if _, err := mgr.KillStaleRuntimeServers(); err == nil {
		t.Fatal("expected KillStaleRuntimeServers error on missing root")
	}
	if _, err := mgr.CleanupOrphanServers(nil, true); err == nil {
		t.Fatal("expected CleanupOrphanServers error on missing root")
	}
	// Invalid path with NUL causes non-IsNotExist ReadDir error on both Windows and Linux.
	config.C.Paths.Servers = filepath.Join(t.TempDir(), "invalid\x00dir")
	if err := mgr.RemoveEphemeralServerData(); err == nil {
		t.Fatal("expected RemoveEphemeralServerData error on invalid path")
	}

	// Avoid unused imports warning check.
	var _ bytes.Buffer
	var _ io.Reader
	_ = binary.BigEndian
	_ = json.Valid
}
