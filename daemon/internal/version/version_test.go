package version_test

import (
	"regexp"
	"runtime/debug"
	"strings"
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
	if strings.HasPrefix(version.Version, "0.5.") {
		t.Fatalf("Version %q should be synced past legacy 0.5.0", version.Version)
	}
	if version.Resolved() != version.Version {
		t.Fatalf("Resolved() = %q, want %q", version.Resolved(), version.Version)
	}
	if version.ProductNameShort == "" {
		t.Fatal("ProductNameShort must not be empty")
	}
	// VersionLabel may be empty for stable releases; Alpha is expected today.
	if version.VersionLabel == "" {
		t.Log("VersionLabel empty (stable release)")
	}
}

func TestResolveVersion(t *testing.T) {
	cleanBI := &debug.BuildInfo{
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "4f48436abcdef"},
			{Key: "vcs.modified", Value: "false"},
		},
	}
	dirtyBI := &debug.BuildInfo{
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "4f48436abcdef"},
			{Key: "vcs.modified", Value: "true"},
		},
	}
	if got := version.ResolveVersion("0.8.0-nightly.1", "0.8.0", dirtyBI, true); got != "0.8.0" {
		t.Fatalf("override = %q, want 0.8.0", got)
	}
	if got := version.ResolveVersion("0.8.0-nightly.1", "", cleanBI, true); got != "0.8.0-nightly.1-dev+4f48436" {
		t.Fatalf("clean = %q", got)
	}
	if got := version.ResolveVersion("0.8.0-nightly.1", "", dirtyBI, true); got != "0.8.0-nightly.1-dev+4f48436.dirty" {
		t.Fatalf("dirty = %q", got)
	}
	if got := version.ResolveVersion("0.8.0-nightly.1", "", nil, false); got != "0.8.0-nightly.1" {
		t.Fatalf("no build info = %q", got)
	}
}
