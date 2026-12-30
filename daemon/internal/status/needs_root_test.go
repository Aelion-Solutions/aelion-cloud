package status

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNeedsRoot(t *testing.T) {
	unit := filepath.Join(t.TempDir(), "aelion-daemon.service")
	if needsRoot(1000, false, unit) {
		t.Fatal("without a service the user's own data directory counts")
	}
	if err := os.WriteFile(unit, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !needsRoot(1000, false, unit) {
		t.Fatal("expected a sudo hint for a normal user")
	}
	if needsRoot(0, false, unit) || needsRoot(1000, true, unit) || needsRoot(-1, false, unit) {
		t.Fatal("no sudo hint for root, a registered user or Windows")
	}
}
