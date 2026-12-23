//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/file"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, f, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(f), "..", "..", ".."))
}

func daemonBin(t *testing.T, name string) string {
	t.Helper()
	root := repoRoot(t)
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	p := filepath.Join(root, "daemon", "bin", name+ext)
	if _, err := os.Stat(p); err != nil {
		t.Skipf("binary not built: %s (run go build)", p)
	}
	return p
}

func withDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	for _, sub := range []string{"daemon", "servers", "logs", "templates", "backups"} {
		if err := fsperm.MkdirAll(filepath.Join(data, sub)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("AELION_DATA_DIR", data)
	log.InitTest()
	config.Load()
	return data
}

func runCLI(t *testing.T, bin string, args ...string) (stdout, stderr string, exit int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	exit = 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exit = ee.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	return out.String(), errb.String(), exit
}

func TestDaemonctlHealthWhenStopped(t *testing.T) {
	withDataDir(t)
	ctl := daemonBin(t, "daemonctl")

	_, _, exit := runCLI(t, ctl, "health")
	if exit == 0 {
		t.Fatal("health should fail when daemon is not running")
	}
}

func TestAdminAPIRoundTrip(t *testing.T) {
	withDataDir(t)
	sock := filepath.Join(paths.DataDir(), "admin.sock")
	t.Setenv("AELION_ADMIN_BIND", "unix:"+sock)

	srv, err := admin.NewServer("unix:"+sock, admin.RuntimeStatus{
		NodeID: "integ-node", NodeName: "integ", RpcStatus: admin.RpcStatusConnected,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	st, err := admin.GetStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.NodeID != "integ-node" || st.RpcStatus != admin.RpcStatusConnected {
		t.Fatalf("status: %+v", st)
	}
	if err := admin.CheckHealth(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestDaemonctlHelpAndStatus(t *testing.T) {
	withDataDir(t)
	ctl := daemonBin(t, "daemonctl")

	out, _, exit := runCLI(t, ctl, "help")
	if exit != 0 {
		t.Fatalf("help exit %d", exit)
	}
	for _, want := range []string{"register", "start", "stop", "restart", "status", "health", "logs", "reset", "unregister", "kill"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help missing %q", want)
		}
	}

	out, _, exit = runCLI(t, ctl, "status")
	if exit != 0 {
		t.Fatalf("status exit %d: %s", exit, out)
	}
	if !strings.Contains(out, "not registered") && !strings.Contains(strings.ToLower(out), "registration") {
		t.Logf("status output: %s", out)
	}
}

func TestDaemonctlReset(t *testing.T) {
	data := withDataDir(t)
	ctl := daemonBin(t, "daemonctl")

	srvDir := filepath.Join(data, "servers", "test-srv")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srvDir, "server.properties"), []byte("motd=hi")); err != nil {
		t.Fatal(err)
	}

	_, _, exit := runCLI(t, ctl, "reset", "--servers", "--yes")
	if exit != 0 {
		t.Fatal("reset failed")
	}
	if _, err := os.Stat(srvDir); !os.IsNotExist(err) {
		t.Fatal("server dir should be removed")
	}
}

func TestFileHandlingCRUD(t *testing.T) {
	withDataDir(t)
	serverID := "file-test-server"
	base := filepath.Join(config.C.Paths.Servers, serverID)
	if err := fsperm.MkdirAll(base); err != nil {
		t.Fatal(err)
	}

	m := file.Default

	if err := m.CreateDirectory(serverID, "plugins"); err != nil {
		t.Fatal(err)
	}
	if err := m.WriteFile(serverID, "server.properties", "motd=integration\n", "utf-8"); err != nil {
		t.Fatal(err)
	}
	if err := m.WriteFile(serverID, "plugins/test.txt", "hello", "utf-8"); err != nil {
		t.Fatal(err)
	}

	entries, err := m.ListDirectory(serverID, "")
	if err != nil || len(entries) < 2 {
		t.Fatalf("list root: %v len=%d", err, len(entries))
	}

	content, err := m.ReadFile(serverID, "server.properties")
	if err != nil || !strings.Contains(content.Content, "integration") {
		t.Fatalf("read: %v %+v", err, content)
	}

	if err := m.MoveFile(serverID, "plugins/test.txt", "plugins/moved.txt"); err != nil {
		t.Fatal(err)
	}
	if err := m.CopyFile(serverID, "plugins/moved.txt", "plugins/copy.txt"); err != nil {
		t.Fatal(err)
	}

	if _, err := m.ListDirectory(serverID, "../escape"); err == nil {
		t.Fatal("path escape should fail")
	}

	if err := m.DeleteFile(serverID, "plugins/copy.txt"); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteFile(serverID, "plugins/moved.txt"); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrationMockBackend(t *testing.T) {
	dataDir := filepath.Join(withDataDir(t), "daemon")

	var gotPubKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/nodes/register" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Token     string `json:"token"`
			PublicKey string `json:"publicKey"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		gotPubKey = body.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": map[string]any{
				"nodeId":           "node-mock-1",
				"nodeName":         "mock-node",
				"backendPublicKey": "-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA\n-----END PUBLIC KEY-----\n",
				"keyRotationDue":   time.Now().Add(90 * 24 * time.Hour).UTC().Format(time.RFC3339),
			},
		})
	}))
	defer srv.Close()

	if err := auth.HandleRegister("test-token", srv.URL, dataDir, false); err != nil {
		t.Fatal(err)
	}
	if gotPubKey == "" {
		t.Fatal("backend did not receive public key")
	}
	creds, err := auth.LoadCredentials(dataDir)
	if err != nil || creds.NodeID != "node-mock-1" {
		t.Fatalf("credentials: %v %+v", err, creds)
	}

	ctl := daemonBin(t, "daemonctl")
	out, _, exit := runCLI(t, ctl, "status")
	if exit != 0 {
		t.Fatalf("status after register: %d %s", exit, out)
	}
	if !strings.Contains(out, "node-mock-1") && !strings.Contains(out, "mock-node") {
		t.Logf("status: %s", out)
	}
}

func TestServerLifecycleWithoutJava(t *testing.T) {
	withDataDir(t)
	m := server.Default
	m.OnStatus = func(e server.StatusEvent) {
		t.Logf("status %s -> %v", e.ServerID, e.Status)
	}

	serverID := "lifecycle-test"
	srvPath := filepath.Join(config.C.Paths.Servers, serverID)
	if err := fsperm.MkdirAll(srvPath); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srvPath, "server.properties"), []byte("motd=test")); err != nil {
		t.Fatal(err)
	}

	// Start will fail without Java/JAR - verify graceful error, not panic.
	info := server.Info{
		ID:       serverID,
		Name:     "Lifecycle Test",
		Port:     25599,
		Memory:   512,
		JavaPath: "java-nonexistent-for-test",
		JvmArgs:  []string{},
	}
	ok, err := m.StartServer(info)
	if err == nil && ok {
		t.Log("server started unexpectedly (java present?)")
		_, _ = m.StopServer(serverID, true)
	}

	// Modify via file manager
	if err := file.Default.WriteFile(serverID, "server.properties", "motd=modified\n", "utf-8"); err != nil {
		t.Fatal(err)
	}

	deleted, err := m.DeleteServer(serverID, true)
	if err != nil || !deleted {
		t.Fatalf("delete server: ok=%v err=%v", deleted, err)
	}
	if _, err := os.Stat(srvPath); !os.IsNotExist(err) {
		t.Fatal("server directory should be gone")
	}
}

func TestLiveRegistrationOptional(t *testing.T) {
	backend := os.Getenv("AELION_PANEL_URL")
	apiKey := os.Getenv("AELION_API_KEY")
	if backend == "" || apiKey == "" {
		t.Skip("set AELION_PANEL_URL and AELION_API_KEY for live registration test")
	}

	data := withDataDir(t)
	nodeName := fmt.Sprintf("go-integ-%d", time.Now().Unix())

	// Create node + registration token via API
	createBody, _ := json.Marshal(map[string]any{"name": nodeName, "hostname": "127.0.0.1"})
	req, _ := http.NewRequest(http.MethodPost, strings.TrimRight(backend, "/")+"/api/nodes", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var createEnv struct {
		Success bool `json:"success"`
		Data    struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&createEnv); err != nil || !createEnv.Success {
		t.Fatalf("create node: %v %+v", err, createEnv)
	}
	nodeID := createEnv.Data.ID

	tokenReq, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/nodes/%s/registration-token", strings.TrimRight(backend, "/"), nodeID), nil)
	tokenReq.Header.Set("X-API-Key", apiKey)
	tokenResp, err := http.DefaultClient.Do(tokenReq)
	if err != nil {
		t.Fatal(err)
	}
	defer tokenResp.Body.Close()
	var tokenEnv struct {
		Success bool `json:"success"`
		Data    struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(tokenResp.Body).Decode(&tokenEnv); err != nil || tokenEnv.Data.Token == "" {
		t.Fatalf("token: %v %+v", err, tokenEnv)
	}

	dataDir := filepath.Join(data, "daemon")
	if err := auth.HandleRegister(tokenEnv.Data.Token, backend, dataDir, true); err != nil {
		t.Fatal(err)
	}

	_ = paths.DataDir() // ensure paths resolve
	t.Logf("registered node %s", nodeID)
}
