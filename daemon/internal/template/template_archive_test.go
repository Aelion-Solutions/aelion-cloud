package template

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func buildManifestArchive(t *testing.T, files map[string]string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func TestSyncTemplateFromArchive(t *testing.T) {
	log.InitTest()
	tmp := t.TempDir()
	config.C.Paths.Templates = filepath.Join(tmp, "templates")

	content := []byte("jar-content")
	sum := fileChecksumString(content)

	archive := buildManifestArchive(t, map[string]string{
		"server.jar": string(content),
	})

	manifest := CachedTemplateManifest{
		TemplateID:   "tpl-1",
		TemplateName: "Test",
		Version:      "1.0.0",
		Files: []CachedTemplateFile{
			{Path: "server.jar", Size: int64(len(content)), Checksum: sum},
		},
		Checksum: "manifest-chk",
	}

	result := Default.SyncTemplateFromArchive(manifest, archive)
	if !result.Success {
		t.Fatalf("expected success, got error: %s", result.Error)
	}

	if !Default.HasTemplate("tpl-1") {
		t.Fatal("expected template to exist after archive sync")
	}
}

func fileChecksumString(data []byte) string {
	sum, err := fileChecksumFromBytes(data)
	if err != nil {
		panic(err)
	}
	return sum
}

func fileChecksumFromBytes(data []byte) (string, error) {
	tmp := filepath.Join(os.TempDir(), "checksum-test")
	if err := fsperm.WriteFile(tmp, data); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp) }()
	return fileChecksum(tmp)
}
