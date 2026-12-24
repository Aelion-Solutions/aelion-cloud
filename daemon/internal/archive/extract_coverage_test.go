package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractTarGz_DirectoriesAndErrors(t *testing.T) {
	// Invalid gzip header.
	if err := ExtractTarGz(bytes.NewReader([]byte("not gzip")), t.TempDir()); err == nil {
		t.Fatal("expected invalid gzip error")
	}

	// Archive containing explicit TypeDir + file.
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "plugins/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "plugins/test.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	_ = tw.Close()
	_ = gz.Close()

	dest := t.TempDir()
	if err := ExtractTarGz(bytes.NewReader(buf.Bytes()), dest); err != nil {
		t.Fatalf("ExtractTarGz with dir: %v", err)
	}
	if st, err := os.Stat(filepath.Join(dest, "plugins")); err != nil || !st.IsDir() {
		t.Fatalf("expected plugins dir: err=%v", err)
	}

	// Path traversal in tar header must be rejected.
	var evil bytes.Buffer
	gz2 := gzip.NewWriter(&evil)
	tw2 := tar.NewWriter(gz2)
	if err := tw2.WriteHeader(&tar.Header{Name: "../escape.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw2.Write([]byte("x"))
	_ = tw2.Close()
	_ = gz2.Close()

	if err := ExtractTarGz(bytes.NewReader(evil.Bytes()), t.TempDir()); err == nil {
		t.Fatal("expected traversal rejection")
	}
}
