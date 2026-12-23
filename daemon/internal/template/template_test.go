package template

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestDeleteTemplateRejectsEmptyID(t *testing.T) {
	tmp := t.TempDir()
	config.C.Paths.Templates = filepath.Join(tmp, "templates")
	if err := fsperm.MkdirAll(config.C.Paths.Templates); err != nil {
		t.Fatal(err)
	}

	result := Default.DeleteTemplate("")
	if result.Success {
		t.Fatal("expected delete to fail for empty id")
	}
	if _, err := os.Stat(config.C.Paths.Templates); err != nil {
		t.Fatalf("templates root should still exist: %v", err)
	}
}

func TestSyncTemplateRejectsEmptyID(t *testing.T) {
	tmp := t.TempDir()
	config.C.Paths.Templates = filepath.Join(tmp, "templates")

	result := Default.SyncTemplate(CachedTemplateManifest{TemplateName: "lobby"}, map[string][]byte{})
	if result.Success {
		t.Fatal("expected sync to fail for empty id")
	}
}

func TestListCachedRecreatesMissingDirectory(t *testing.T) {
	tmp := t.TempDir()
	config.C.Paths.Templates = filepath.Join(tmp, "templates")

	entries := Default.ListCached()
	if len(entries) != 0 {
		t.Fatalf("expected empty entries, got %d", len(entries))
	}
	if _, err := os.Stat(config.C.Paths.Templates); err != nil {
		t.Fatalf("expected templates dir to be recreated: %v", err)
	}
}
