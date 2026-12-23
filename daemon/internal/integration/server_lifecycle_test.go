//go:build integration

package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/file"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
)

func ensureMinimalServerJar(t *testing.T, serverDir string) {
	t.Helper()
	jarPath := filepath.Join(serverDir, "server.jar")
	if _, err := os.Stat(jarPath); err == nil {
		return
	}
	src := filepath.Join(t.TempDir(), "SleepMain.java")
	code := `public class SleepMain { public static void main(String[] a) throws Exception { System.out.println("Done (0.5s)! For help, type help"); Thread.sleep(60000); } }`
	if err := fsperm.WriteFile(src, []byte(code)); err != nil {
		t.Skip("cannot write java source:", err)
	}
	javac := "javac"
	if runtime.GOOS == "windows" {
		javac = "javac.exe"
	}
	if _, err := exec.LookPath(javac); err != nil {
		t.Skip("javac not in PATH")
	}
	work := filepath.Dir(src)
	if out, err := exec.Command(javac, src).CombinedOutput(); err != nil {
		t.Skipf("javac failed: %v %s", err, out)
	}
	classFile := filepath.Join(work, "SleepMain.class")
	jar := "jar"
	if runtime.GOOS == "windows" {
		jar = "jar.exe"
	}
	if _, err := exec.LookPath(jar); err != nil {
		t.Skip("jar not in PATH")
	}
	if out, err := exec.Command(jar, "cfe", jarPath, "SleepMain", "-C", work, "SleepMain.class").CombinedOutput(); err != nil {
		t.Skipf("jar failed: %v %s", err, out)
	}
	_ = os.Remove(classFile)
	if err := fsperm.WriteFile(filepath.Join(serverDir, ".aelion-start.ae"), []byte(`{"startupJar":"server.jar","source":"test","generatedAt":"2026-01-01T00:00:00Z"}`)); err != nil {
		t.Fatal(err)
	}
}

func TestServerStartStopRestart(t *testing.T) {
	withDataDir(t)
	if _, err := exec.LookPath("java"); err != nil {
		t.Skip("java not in PATH")
	}

	serverID := "java-lifecycle"
	srvPath := filepath.Join(config.C.Paths.Servers, serverID)
	if err := fsperm.MkdirAll(srvPath); err != nil {
		t.Fatal(err)
	}
	ensureMinimalServerJar(t, srvPath)
	if err := file.Default.WriteFile(serverID, "eula.txt", "eula=true\n", "utf-8"); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srvPath, ".aelion-server.ae"), []byte(`{"software":1,"port":25598,"maxPlayers":20,"profileVersion":1}`)); err != nil {
		t.Fatal(err)
	}

	m := server.Default
	info := server.Info{
		ID: serverID, Name: "Java Lifecycle", Port: 25598, Memory: 512,
		Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		JavaPath: "java", JvmArgs: []string{}, ServerArgs: []string{},
	}

	ok, err := m.StartServer(info)
	if err != nil || !ok {
		t.Fatalf("start: ok=%v err=%v", ok, err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if st, ok := m.GetServerStatus(serverID); ok && st == cloudv2.ServerStatus_SERVER_STATUS_RUNNING {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if st, ok := m.GetServerStatus(serverID); !ok || st != cloudv2.ServerStatus_SERVER_STATUS_RUNNING {
		t.Fatalf("expected running, got %v ok=%v", st, ok)
	}

	if err := file.Default.WriteFile(serverID, "server.properties", "motd=live-modify\n", "utf-8"); err != nil {
		t.Fatal(err)
	}

	ok, err = m.RestartServer(serverID)
	if err != nil || !ok {
		t.Fatalf("restart: ok=%v err=%v", ok, err)
	}
	time.Sleep(2 * time.Second)

	ok, err = m.StopServer(serverID, false)
	if err != nil || !ok {
		t.Fatalf("stop after restart: ok=%v err=%v", ok, err)
	}
	for i := 0; i < 100; i++ {
		if _, running := m.GetServerStatus(serverID); !running {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	m.KillServer(serverID)
	if runtime.GOOS == "windows" {
		time.Sleep(2 * time.Second)
	}

	var delErr error
	for i := 0; i < 20; i++ {
		ok, delErr = m.DeleteServer(serverID, true)
		if delErr == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if delErr != nil {
		t.Fatalf("delete err: %v", delErr)
	}
}
