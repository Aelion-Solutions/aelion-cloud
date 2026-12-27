package project

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	t.Parallel()

	cleanBI := &debug.BuildInfo{
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "4f484361234567890"},
			{Key: "vcs.modified", Value: "false"},
		},
	}
	dirtyBI := &debug.BuildInfo{
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "4f484361234567890"},
			{Key: "vcs.modified", Value: "true"},
		},
	}
	shortBI := &debug.BuildInfo{
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abc12"},
		},
	}

	if got := ResolveVersion("0.8.0-nightly.1", "0.8.0-nightly.1", dirtyBI, true); got != "0.8.0-nightly.1" {
		t.Fatalf("release override failed: got %q", got)
	}
	if got := ResolveVersion("0.8.0-nightly.1", "", cleanBI, true); got != "0.8.0-nightly.1-dev+4f48436" {
		t.Fatalf("clean source build version = %q", got)
	}
	if got := ResolveVersion("0.8.0-nightly.1", "", dirtyBI, true); got != "0.8.0-nightly.1-dev+4f48436.dirty" {
		t.Fatalf("dirty source build version = %q", got)
	}
	if got := ResolveVersion("0.8.0", "", shortBI, true); got != "0.8.0-dev+abc12" {
		t.Fatalf("short sha version = %q", got)
	}
	if got := ResolveVersion("0.8.0-nightly.1", "", &debug.BuildInfo{}, true); got != "0.8.0-nightly.1" {
		t.Fatalf("no vcs revision should return base, got %q", got)
	}
	if got := ResolveVersion("0.8.0-nightly.1", "", nil, false); got != "0.8.0-nightly.1" {
		t.Fatalf("missing build info should return base, got %q", got)
	}
	if !strings.HasPrefix(ResolvedVersion(), Version) {
		t.Fatalf("ResolvedVersion() = %q, want prefix %q", ResolvedVersion(), Version)
	}
}
