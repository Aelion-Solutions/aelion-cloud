package templates

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"../evil.txt", "evil.txt"},
		{"plugins/config.yml", "plugins/config.yml"},
		{"\\back\\slash.jar", "back/slash.jar"},
	}
	for _, tc := range cases {
		if got := SanitizeFilename(tc.in); got != tc.want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsFilenameValid(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"simple jar", "server.jar", true},
		{"traversal segment", "../secret", false},
		{"reserved name", "CON", false},
		{"bad extension", "payload.exe", false},
		{"deep path ok", "a/b/c/d.txt", true},
	}
	for _, tc := range cases {
		if got := IsFilenameValid(tc.in); got != tc.want {
			t.Errorf("%s: IsFilenameValid(%q) = %v, want %v", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestIsPathSafe(t *testing.T) {
	StorageDir = t.TempDir()
	templateID := "tpl-test"
	if err := os.MkdirAll(filepath.Join(StorageDir, templateID), 0o755); err != nil {
		t.Fatal(err)
	}
	if !IsPathSafe(templateID, "plugins/config.yml") {
		t.Fatal("expected safe nested path")
	}
	if IsPathSafe(templateID, "../outside.txt") {
		t.Fatal("expected traversal to be rejected")
	}
	if !IsPathSafeDescendant(templateID, "plugins/config.yml") {
		t.Fatal("expected safe descendant path allowed")
	}
	for _, blocked := range []string{"", ".", "./", ".manifest.json", ".archives", ".archives/a.tar.gz", ".upload-tmp/x", ".extract-staging-1/a.txt"} {
		if IsPathSafeDescendant(templateID, blocked) {
			t.Errorf("IsPathSafeDescendant(%q) = true, want false", blocked)
		}
	}
}

func TestComputeManifestChecksum(t *testing.T) {
	files := []FileMeta{
		{Checksum: "bbb", IsDirectory: false},
		{Checksum: "aaa", IsDirectory: false},
		{Checksum: "", IsDirectory: true},
	}
	got := ComputeManifestChecksum(files)
	if got == "" || len(got) != 64 {
		t.Fatalf("unexpected checksum: %q", got)
	}
	again := ComputeManifestChecksum([]FileMeta{{Checksum: "bbb"}, {Checksum: "aaa"}})
	if got != again {
		t.Fatalf("checksum should be order-independent: %s vs %s", got, again)
	}
}
