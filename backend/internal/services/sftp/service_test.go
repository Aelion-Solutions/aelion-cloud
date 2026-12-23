package sftp

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

func TestShortID(t *testing.T) {
	got := shortID("nawttajn1tcdp14w4g48ysmh")
	if len(got) != 12 {
		t.Fatalf("len=%d want 12 (%q)", len(got), got)
	}
	if got != "nawttajn1tcd" {
		t.Fatalf("got %q", got)
	}
}

func TestSftpUsernameShape(t *testing.T) {
	got := sftpUsername("Alice User", "node-id-xyz", "acct-id-abc")
	want := "alice-user-nodeidxyz-acctidabc"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestAssignFoldersCollision(t *testing.T) {
	out := assignFolders([]namedServer{
		{ID: "aaaaaaaaaaaa", Name: "Lobby", Writable: true},
		{ID: "bbbbbbbbbbbb", Name: "Lobby", Writable: false},
	})
	if len(out) != 2 {
		t.Fatalf("len=%d", len(out))
	}
	if out[0].Folder == out[1].Folder {
		t.Fatalf("collision: %q", out[0].Folder)
	}
	if out[0].Folder == "Lobby" && out[1].Folder == "Lobby" {
		t.Fatal("did not disambiguate")
	}
}

func TestSanitizeFolder(t *testing.T) {
	if sanitizeFolder(`bad/name:*`) == `bad/name:*` {
		t.Fatal("expected sanitization")
	}
	if sanitizeFolder("  ") != "server" {
		t.Fatalf("empty: %q", sanitizeFolder("  "))
	}
}

func TestGeneratePasswordLength(t *testing.T) {
	p := generatePassword()
	if len(p) != 48 {
		t.Fatalf("password len=%d want 48", len(p))
	}
}

func TestPasswordHashMatchesDaemonSHA256(t *testing.T) {
	raw := "once-only-password"
	sum := sha256.Sum256([]byte(raw))
	want := hex.EncodeToString(sum[:])
	if got := auth.HashAPIKey(raw); got != want {
		t.Fatalf("HashAPIKey drift: got %q want %q", got, want)
	}
	if auth.HashAPIKey("rotated") == want {
		t.Fatal("rotate must produce a different hash")
	}
}

func TestProtoAccountJails(t *testing.T) {
	req := protoAccount("alice-node-acct", "deadbeef", []JailInfo{
		{ID: "srv-a", Name: "Survival", Folder: "survival", Writable: true},
		{ID: "srv-b", Name: "Creative", Folder: "creative", Writable: false},
	})
	if req.Username != "alice-node-acct" || req.PasswordHash != "deadbeef" || !req.Enabled {
		t.Fatalf("account fields: %+v", req)
	}
	if len(req.Jails) != 2 || req.Jails[0].Folder != "survival" || req.Jails[1].Writable {
		t.Fatalf("jails=%v", req.Jails)
	}
}

func TestIgnoreUnavailable(t *testing.T) {
	if ignoreUnavailable(nil) != nil {
		t.Fatal("nil")
	}
	if ignoreUnavailable(common.Err("down", "FILE_NODE_UNAVAILABLE")) != nil {
		t.Fatal("unavailable should be ignored")
	}
	if ignoreUnavailable(common.Err("boom", "INTERNAL_ERROR")) == nil {
		t.Fatal("other errors must remain")
	}
}
