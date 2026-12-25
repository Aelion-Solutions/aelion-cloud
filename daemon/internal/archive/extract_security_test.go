package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildTarGzEntries(t *testing.T, writeFn func(tw *tar.Writer)) []byte {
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

func TestExtractTarGz_RejectsSymlinksAndHardlinks(t *testing.T) {
	t.Run("symlink rejected", func(t *testing.T) {
		data := buildTarGzEntries(t, func(tw *tar.Writer) {
			if err := tw.WriteHeader(&tar.Header{
				Name:     "escape",
				Typeflag: tar.TypeSymlink,
				Linkname: "/etc/passwd",
				Mode:     0o777,
			}); err != nil {
				t.Fatal(err)
			}
		})
		if err := ExtractTarGz(bytes.NewReader(data), t.TempDir()); err == nil {
			t.Fatal("expected symlink tar entry rejection")
		}
	})

	t.Run("hardlink rejected", func(t *testing.T) {
		data := buildTarGzEntries(t, func(tw *tar.Writer) {
			if err := tw.WriteHeader(&tar.Header{
				Name:     "hardlink",
				Typeflag: tar.TypeLink,
				Linkname: "/etc/shadow",
				Mode:     0o644,
			}); err != nil {
				t.Fatal(err)
			}
		})
		if err := ExtractTarGz(bytes.NewReader(data), t.TempDir()); err == nil {
			t.Fatal("expected hardlink tar entry rejection")
		}
	})

	t.Run("fifo rejected", func(t *testing.T) {
		data := buildTarGzEntries(t, func(tw *tar.Writer) {
			if err := tw.WriteHeader(&tar.Header{
				Name:     "pipe",
				Typeflag: tar.TypeFifo,
				Mode:     0o644,
			}); err != nil {
				t.Fatal(err)
			}
		})
		if err := ExtractTarGz(bytes.NewReader(data), t.TempDir()); err == nil {
			t.Fatal("expected fifo tar entry rejection")
		}
	})
}

func TestExtractTarGzWithLimits_EnforcesByteAndFileCountCaps(t *testing.T) {
	t.Run("max file count enforced", func(t *testing.T) {
		data := buildTarGzEntries(t, func(tw *tar.Writer) {
			for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
				_ = tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
				_, _ = tw.Write([]byte("x"))
			}
		})
		err := ExtractTarGzWithLimits(bytes.NewReader(data), t.TempDir(), ExtractLimits{
			MaxFiles:      2,
			MaxFileBytes:  1024,
			MaxTotalBytes: 1024,
		})
		if err == nil || !strings.Contains(err.Error(), "entry count") {
			t.Fatalf("expected max file count error, got %v", err)
		}
	})

	t.Run("max per-file bytes enforced", func(t *testing.T) {
		payload := bytes.Repeat([]byte("A"), 2048)
		data := buildTarGzEntries(t, func(tw *tar.Writer) {
			_ = tw.WriteHeader(&tar.Header{Name: "big.bin", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(payload))})
			_, _ = tw.Write(payload)
		})
		dest := t.TempDir()
		err := ExtractTarGzWithLimits(bytes.NewReader(data), dest, ExtractLimits{
			MaxFiles:      10,
			MaxFileBytes:  512,
			MaxTotalBytes: 4096,
		})
		if err == nil {
			t.Fatal("expected per-file size limit error")
		}
		if _, statErr := os.Stat(filepath.Join(dest, "big.bin")); !os.IsNotExist(statErr) {
			t.Fatal("oversized file should not be left behind")
		}
	})

	t.Run("max total bytes enforced across files", func(t *testing.T) {
		chunk := bytes.Repeat([]byte("B"), 400)
		data := buildTarGzEntries(t, func(tw *tar.Writer) {
			for _, name := range []string{"1.bin", "2.bin", "3.bin"} {
				_ = tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(chunk))})
				_, _ = tw.Write(chunk)
			}
		})
		err := ExtractTarGzWithLimits(bytes.NewReader(data), t.TempDir(), ExtractLimits{
			MaxFiles:      10,
			MaxFileBytes:  1000,
			MaxTotalBytes: 900,
		})
		if err == nil {
			t.Fatal("expected total extracted size limit error")
		}
	})

	t.Run("backslash and drive colon paths rejected", func(t *testing.T) {
		for _, bad := range []string{`sub\..\evil.txt`, `C:evil.txt`, "/abs/evil.txt"} {
			data := buildTarGzEntries(t, func(tw *tar.Writer) {
				_ = tw.WriteHeader(&tar.Header{Name: bad, Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
				_, _ = tw.Write([]byte("x"))
			})
			if err := ExtractTarGz(bytes.NewReader(data), t.TempDir()); err == nil {
				t.Errorf("expected invalid tar path %q rejected", bad)
			}
		}
		if _, _, _, err := validateTarEntryPath(t.TempDir(), "bad\x00name"); err == nil {
			t.Error("expected NUL byte tar path rejected")
		}
	})
}
