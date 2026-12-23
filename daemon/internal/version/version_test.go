package version_test

import (
	"regexp"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
)

func TestVersionConstants(t *testing.T) {
	if version.Version == "" {
		t.Fatal("Version must not be empty")
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+`).MatchString(version.Version) {
		t.Fatalf("Version %q is not semver-like", version.Version)
	}
	if version.ProductNameShort == "" {
		t.Fatal("ProductNameShort must not be empty")
	}
	// VersionLabel may be empty for stable releases; Alpha is expected today.
	if version.VersionLabel == "" {
		t.Log("VersionLabel empty (stable release)")
	}
}
