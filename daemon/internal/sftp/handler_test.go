package sftp

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	pkgsftp "github.com/pkg/sftp"
)

func TestCleanRel(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"/", "", false},
		{"/plugins", "plugins", false},
		{"plugins/a.jar", "plugins/a.jar", false},
		{"../escape", "", true},
		{"plugins/../../etc", "", true},
		{"./plugins", "plugins", false},
	}
	for _, tc := range cases {
		got, err := cleanRel(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%q: expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("%q: got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestHashPasswordStable(t *testing.T) {
	a := HashPassword("secret")
	b := HashPassword("secret")
	if a != b || a == "" {
		t.Fatal("hash mismatch")
	}
	if HashPassword("other") == a {
		t.Fatal("expected different hash")
	}
	if strings.Contains(a, "secret") {
		t.Fatal("hash leaked plaintext")
	}
}

func TestResolveAbs_BlocksSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink tests require elevated privileges on Windows")
	}
	log.InitTest()
	root := t.TempDir()
	config.C.Paths.Servers = root
	serverID := "srv-1"
	serverRoot := filepath.Join(root, serverID)
	if err := os.MkdirAll(serverRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(serverRoot, "escape")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	_, err := resolveAbs(serverID, "escape/secret.txt")
	if err == nil {
		t.Fatal("expected symlink escape to be blocked")
	}
}

func TestHandlerResolveMux(t *testing.T) {
	h := &sftpHandler{jails: []Jail{
		{ServerID: "a", Folder: "survival", Writable: true},
		{ServerID: "b", Folder: "creative", Writable: false},
	}}
	root, err := h.resolve("/")
	if err != nil || !root.root {
		t.Fatalf("root: err=%v loc=%v", err, root)
	}
	loc, err := h.resolve("/survival/plugins/x.jar")
	if err != nil || loc.jail == nil || loc.jail.ServerID != "a" || loc.rel != "plugins/x.jar" {
		t.Fatalf("survival: err=%v loc=%+v", err, loc)
	}
	loc, err = h.resolve("/creative")
	if err != nil || loc.jail == nil || loc.jail.Writable || loc.rel != "" {
		t.Fatalf("creative: err=%v loc=%+v", err, loc)
	}
	if _, err := h.resolve("/missing"); err == nil {
		t.Fatal("expected missing jail")
	}
	if _, err := h.resolve("/survival/../creative"); err == nil {
		t.Fatal("expected .. reject")
	}
}

func TestFilewriteRejectsReadOnly(t *testing.T) {
	h := &sftpHandler{jails: []Jail{{ServerID: "a", Folder: "lobby", Writable: false}}}
	_, err := h.Filewrite(&pkgsftp.Request{Method: "Put", Filepath: "/lobby/eula.txt"})
	if err == nil {
		t.Fatal("expected permission denied")
	}
}

func TestSetstatRequiresWritable(t *testing.T) {
	h := &sftpHandler{jails: []Jail{{ServerID: "a", Folder: "lobby", Writable: false}}}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Setstat", Filepath: "/lobby/eula.txt"}); err == nil {
		t.Fatal("expected permission denied")
	}
}

func TestFilecmdRejectsReadOnlyRemove(t *testing.T) {
	h := &sftpHandler{jails: []Jail{{ServerID: "a", Folder: "lobby", Writable: false}}}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Remove", Filepath: "/lobby/eula.txt"}); err == nil {
		t.Fatal("expected permission denied")
	}
}

func TestFilelistVirtualRoot(t *testing.T) {
	h := &sftpHandler{jails: []Jail{
		{ServerID: "a", Folder: "survival", Writable: true},
		{ServerID: "b", Folder: "creative", Writable: false},
	}}
	lister, err := h.Filelist(&pkgsftp.Request{Method: "List", Filepath: "/"})
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]os.FileInfo, 8)
	n, err := lister.ListAt(buf, 0)
	if n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	names := map[string]bool{buf[0].Name(): true, buf[1].Name(): true}
	if !names["survival"] || !names["creative"] {
		t.Fatalf("names=%v", names)
	}
	if !buf[0].IsDir() || !buf[1].IsDir() {
		t.Fatal("virtual root entries must be directories")
	}
}

func TestFilelistSeesLiveJailUpdates(t *testing.T) {
	s := &Server{accounts: map[string]Account{
		"alice": {
			Username: "alice", Enabled: true,
			Jails: []Jail{{ServerID: "a", Folder: "lobby", Writable: true}},
		},
	}}
	h := &sftpHandler{username: "alice", server: s}
	lister, err := h.Filelist(&pkgsftp.Request{Method: "List", Filepath: "/"})
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]os.FileInfo, 8)
	n, _ := lister.ListAt(buf, 0)
	if n != 1 || buf[0].Name() != "lobby" {
		t.Fatalf("before: n=%d name=%q", n, buf[0].Name())
	}

	s.SyncAccounts([]Account{{
		Username: "alice", Enabled: true,
		Jails: []Jail{
			{ServerID: "a", Folder: "lobby", Writable: true},
			{ServerID: "b", Folder: "group-1", Writable: true},
		},
	}})
	lister, err = h.Filelist(&pkgsftp.Request{Method: "List", Filepath: "/"})
	if err != nil {
		t.Fatal(err)
	}
	n, _ = lister.ListAt(buf, 0)
	if n != 2 {
		t.Fatalf("after: n=%d", n)
	}
	names := map[string]bool{buf[0].Name(): true, buf[1].Name(): true}
	if !names["lobby"] || !names["group-1"] {
		t.Fatalf("after names=%v", names)
	}
	loc, err := h.resolve("/group-1/plugins")
	if err != nil || loc.jail == nil || loc.jail.ServerID != "b" || loc.rel != "plugins" {
		t.Fatalf("resolve new jail: err=%v loc=%+v", err, loc)
	}
}

func TestSetstatWritableEmptyAttrs(t *testing.T) {
	log.InitTest()
	root := t.TempDir()
	config.C.Paths.Servers = root
	serverID := "srv-setstat"
	if err := os.MkdirAll(filepath.Join(root, serverID), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, serverID, "eula.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &sftpHandler{jails: []Jail{{ServerID: serverID, Folder: "lobby", Writable: true}}}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Setstat", Filepath: "/lobby/eula.txt"}); err != nil {
		t.Fatal(err)
	}
}

func TestFilecmdRejectsJailRootMutationsAndNonEmptyRmdir(t *testing.T) {
	log.InitTest()
	root := t.TempDir()
	config.C.Paths.Servers = root
	serverID := "srv-jail-root"
	srvRoot := filepath.Join(root, serverID)
	if err := os.MkdirAll(filepath.Join(srvRoot, "nonempty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srvRoot, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvRoot, "nonempty", "keep.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := &sftpHandler{jails: []Jail{{ServerID: serverID, Folder: "lobby", Writable: true}}}
	for _, method := range []string{"Remove", "Rmdir", "Mkdir", "Setstat"} {
		if err := h.Filecmd(&pkgsftp.Request{Method: method, Filepath: "/lobby"}); err == nil {
			t.Errorf("%s on jail root /lobby must fail", method)
		}
	}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Rename", Filepath: "/lobby", Target: "/lobby/other"}); err == nil {
		t.Fatal("Rename from jail root /lobby must fail")
	}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Rename", Filepath: "/lobby/empty", Target: "/lobby"}); err == nil {
		t.Fatal("Rename onto jail root /lobby must fail")
	}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Rmdir", Filepath: "/lobby/nonempty"}); err == nil {
		t.Fatal("Rmdir on non-empty directory must fail")
	}
	if _, err := os.Stat(filepath.Join(srvRoot, "nonempty", "keep.txt")); err != nil {
		t.Fatalf("non-empty dir contents must remain intact: %v", err)
	}
	if err := h.Filecmd(&pkgsftp.Request{Method: "Rmdir", Filepath: "/lobby/empty"}); err != nil {
		t.Fatalf("Rmdir on empty directory should succeed: %v", err)
	}
}
