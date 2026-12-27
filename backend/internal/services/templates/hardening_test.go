package templates

import (
	"strings"
	"testing"
)

func TestSanitizeFilenameLongExtensionDoesNotPanic(t *testing.T) {
	longExt := "." + strings.Repeat("a", 300)
	got := SanitizeFilename("file" + longExt)
	if len(got) > maxFilenameLength {
		t.Fatalf("SanitizeFilename returned length %d > %d", len(got), maxFilenameLength)
	}
}

func TestComputeManifestChecksumIsPathAndDirectoryAware(t *testing.T) {
	a := ComputeManifestChecksum([]FileMeta{
		{Path: "plugins/a.jar", Checksum: "abc123", IsDirectory: false},
	})
	b := ComputeManifestChecksum([]FileMeta{
		{Path: "plugins/b.jar", Checksum: "abc123", IsDirectory: false},
	})
	if a == b {
		t.Fatal("expected ComputeManifestChecksum to change when file path changes")
	}

	withDir := ComputeManifestChecksum([]FileMeta{
		{Path: "plugins/a.jar", Checksum: "abc123", IsDirectory: false},
		{Path: "worlds/empty", IsDirectory: true},
	})
	if a == withDir {
		t.Fatal("expected ComputeManifestChecksum to change when directory is added")
	}
}
