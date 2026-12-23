package auth_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
)

func TestGenerateKeyPairAndSign(t *testing.T) {
	pub, priv, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	if pub == "" || priv == "" {
		t.Fatal("expected non-empty keys")
	}
	challenge, err := auth.CreateAuthChallenge("node-1", priv)
	if err != nil {
		t.Fatal(err)
	}
	if challenge.Challenge == "" || challenge.Signature == "" {
		t.Fatal("expected challenge and signature")
	}
}

func TestCredentialsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	creds := &auth.Credentials{
		NodeID:           "id-1",
		NodeName:         "test",
		PublicKey:        "pub",
		PrivateKey:       "priv",
		BackendPublicKey: "bpub",
		BackendURL:       "http://localhost:3001",
		KeyCreatedAt:     "2026-01-01T00:00:00Z",
		KeyRotationDue:   "2027-01-01T00:00:00Z",
	}
	if err := auth.SaveCredentials(dir, creds); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		dirInfo, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if dirInfo.Mode().Perm() != 0o700 {
			t.Fatalf("expected credentials dir mode 0700, got %o", dirInfo.Mode().Perm())
		}
		info, err := os.Stat(filepath.Join(dir, "daemon-credentials.ae"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("expected credentials file mode 0600, got %o", info.Mode().Perm())
		}
	}
	loaded, err := auth.LoadCredentials(dir)
	if err != nil || loaded.NodeID != "id-1" {
		t.Fatalf("load failed: %v %+v", err, loaded)
	}
}
