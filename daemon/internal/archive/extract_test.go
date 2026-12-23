package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func buildTestArchive(t *testing.T, files map[string]string) io.Reader {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{
			Name: name,
			Mode: 0o600,
			Size: int64(len(content)),
		}); err != nil {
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

	return bytes.NewReader(buf.Bytes())
}

func TestExtractTarGzRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	dest := filepath.Join(tmp, "out")

	reader := buildTestArchive(t, map[string]string{
		"server.jar":      "jar-bytes",
		"world/level.dat": "world-data",
	})

	if err := ExtractTarGz(reader, dest); err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	jarData, err := os.ReadFile(filepath.Join(dest, "server.jar"))
	if err != nil {
		t.Fatal(err)
	}
	if string(jarData) != "jar-bytes" {
		t.Fatalf("unexpected jar content: %q", string(jarData))
	}

	worldData, err := os.ReadFile(filepath.Join(dest, "world", "level.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if string(worldData) != "world-data" {
		t.Fatalf("unexpected world content: %q", string(worldData))
	}
}
