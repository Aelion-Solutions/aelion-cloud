package files

import (
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestParseMovePaths(t *testing.T) {
	t.Parallel()
	src, dst := ParseMovePaths(map[string]any{"sourcePath": "a.txt", "destPath": "b.txt"})
	if src != "a.txt" || dst != "b.txt" {
		t.Fatalf("got %q %q", src, dst)
	}
	src, dst = ParseMovePaths(map[string]any{"from": "x", "to": "y"})
	if src != "x" || dst != "y" {
		t.Fatalf("alias got %q %q", src, dst)
	}
}

func TestPathUnsafe(t *testing.T) {
	t.Parallel()
	if PathUnsafe("plugins/foo.jar") {
		t.Fatal("safe path rejected")
	}
	if !PathUnsafe("../etc/passwd") {
		t.Fatal("traversal allowed")
	}
}

func TestGroupManaged(t *testing.T) {
	t.Parallel()
	if err := GroupManaged(db.Server{ManagementType: db.ServerManagementTypeSTANDALONE}); err != nil {
		t.Fatalf("standalone blocked: %v", err)
	}
	err := GroupManaged(db.Server{ManagementType: db.ServerManagementTypeGROUP})
	if err == nil || err.Code != "GROUP_MANAGED_SERVER" {
		t.Fatalf("expected GROUP_MANAGED_SERVER, got %+v", err)
	}
}
