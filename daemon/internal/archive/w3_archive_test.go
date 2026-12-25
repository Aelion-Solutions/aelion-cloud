package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func w3BuildTarGz(t *testing.T, writeFn func(tw *tar.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	writeFn(tw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestW3ExtractTarGz_ErrorBranches(t *testing.T) {
	t.Run("corrupt tar header inside valid gzip", func(t *testing.T) {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		// Write invalid 512-byte tar header with bad checksum.
		badHdr := bytes.Repeat([]byte("X"), 512)
		if _, err := gz.Write(badHdr); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		if err := ExtractTarGz(bytes.NewReader(buf.Bytes()), t.TempDir()); err == nil {
			t.Fatal("expected tar header error")
		}
	})

	t.Run("TypeDir fails when destination is a regular file", func(t *testing.T) {
		data := w3BuildTarGz(t, func(tw *tar.Writer) {
			if err := tw.WriteHeader(&tar.Header{Name: "sub/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
				t.Fatal(err)
			}
		})
		blocker := filepath.Join(t.TempDir(), "blocker")
		if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := ExtractTarGz(bytes.NewReader(data), blocker); err == nil {
			t.Fatal("expected error creating directory under regular file")
		}
	})

	t.Run("TypeReg fails when parent directory is a regular file", func(t *testing.T) {
		data := w3BuildTarGz(t, func(tw *tar.Writer) {
			if err := tw.WriteHeader(&tar.Header{Name: "parent/child.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte("hi")); err != nil {
				t.Fatal(err)
			}
		})
		dest := t.TempDir()
		if err := os.WriteFile(filepath.Join(dest, "parent"), []byte("not-a-dir"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := ExtractTarGz(bytes.NewReader(data), dest); err == nil {
			t.Fatal("expected error creating parent dir over regular file")
		}
	})

	t.Run("TypeReg fails when target path is an existing directory", func(t *testing.T) {
		data := w3BuildTarGz(t, func(tw *tar.Writer) {
			if err := tw.WriteHeader(&tar.Header{Name: "conflict", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte("hi")); err != nil {
				t.Fatal(err)
			}
		})
		dest := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dest, "conflict"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := ExtractTarGz(bytes.NewReader(data), dest); err == nil {
			t.Fatal("expected error creating file over existing directory")
		}
	})

	t.Run("TypeReg fails on truncated file payload during copy", func(t *testing.T) {
		// Craft a tar stream whose header declares 100 bytes but closes gzip after 5 bytes.
		var rawTar bytes.Buffer
		tw := tar.NewWriter(&rawTar)
		if err := tw.WriteHeader(&tar.Header{Name: "trunc.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 100}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte("short")); err != nil {
			t.Fatal(err)
		}
		// Do not close tw (leaving payload truncated), wrap raw bytes in valid gzip.
		var gzBuf bytes.Buffer
		gz := gzip.NewWriter(&gzBuf)
		if _, err := gz.Write(rawTar.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		if err := ExtractTarGz(bytes.NewReader(gzBuf.Bytes()), t.TempDir()); err == nil {
			t.Fatal("expected unexpected EOF copying truncated tar entry")
		}
	})
}
