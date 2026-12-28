package app

import (
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
)

func TestReconnectStableWindowExceedsDialTimeout(t *testing.T) {
	// rpcDialTimeout in internal/rpc is 15s; reconnectStableWindow must strictly
	// exceed it so slow/blackholed dials can never reset exponential backoff.
	if reconnectStableWindow <= 15*time.Second {
		t.Fatalf("reconnectStableWindow = %v, must exceed 15s dial timeout", reconnectStableWindow)
	}
	if shutdownTimeout >= 90*time.Second {
		t.Fatalf("shutdownTimeout = %v, must stay below systemd TimeoutStopSec=90s", shutdownTimeout)
	}
}

func TestRPCConnector_ReloadsRotatedCredentialsOnDisk(t *testing.T) {
	dataDir := t.TempDir()
	initial := &auth.Credentials{
		NodeID:     "node-rot",
		NodeName:   "rot",
		PrivateKey: "old-private-key",
		BackendURL: "https://panel.example.com",
	}
	if err := auth.SaveCredentials(dataDir, initial); err != nil {
		t.Fatal(err)
	}

	c := &rpcConnector{
		daemon: &Daemon{dataDir: dataDir},
		creds:  initial,
	}

	// Unchanged credentials on disk do not signal rotation.
	if c.reloadRotatedCredentials() {
		t.Fatal("expected reloadRotatedCredentials false when key unchanged")
	}

	// External `daemonctl rotate-keys` atomically replaces daemon-credentials.ae.
	rotated := &auth.Credentials{
		NodeID:     "node-rot",
		NodeName:   "rot",
		PrivateKey: "new-rotated-private-key",
		BackendURL: "https://panel.example.com",
	}
	if err := auth.SaveCredentials(dataDir, rotated); err != nil {
		t.Fatal(err)
	}

	if !c.reloadRotatedCredentials() {
		t.Fatal("expected reloadRotatedCredentials true after on-disk rotation")
	}
	if c.creds.PrivateKey != "new-rotated-private-key" {
		t.Fatalf("creds.PrivateKey = %q, want new-rotated-private-key", c.creds.PrivateKey)
	}

	// reloadCredentialsFromDisk also picks up subsequent disk changes on reconnect.
	rotated2 := &auth.Credentials{
		NodeID:     "node-rot",
		NodeName:   "rot",
		PrivateKey: "third-private-key",
		BackendURL: "https://panel.example.com",
	}
	if err := auth.SaveCredentials(dataDir, rotated2); err != nil {
		t.Fatal(err)
	}
	got := c.reloadCredentialsFromDisk()
	if got == nil || got.PrivateKey != "third-private-key" {
		t.Fatalf("reloadCredentialsFromDisk = %+v, want third-private-key", got)
	}
}
