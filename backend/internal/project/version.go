package project

import (
	"runtime/debug"
	"strings"
)

// BuildVersion can be injected at release build time via:
//
//	-ldflags "-X github.com/Aelion-Solutions/aelion-cloud/backend/internal/project.BuildVersion=0.8.0-nightly.1"
//
// When empty, source builds with Go VCS build info automatically append
// "-dev+<shortsha>[.dirty]" so source binaries never masquerade as exact releases.
var BuildVersion = ""

var resolvedVersion = func() string {
	bi, ok := debug.ReadBuildInfo()
	return ResolveVersion(Version, BuildVersion, bi, ok)
}()

// ResolvedVersion returns the effective panel version for this binary.
func ResolvedVersion() string {
	return resolvedVersion
}

// ResolveVersion computes the effective version string from base, an optional
// release build override, and Go VCS build info.
func ResolveVersion(base, buildOverride string, bi *debug.BuildInfo, hasBI bool) string {
	if v := strings.TrimSpace(buildOverride); v != "" {
		return v
	}
	base = strings.TrimSpace(base)
	if !hasBI || bi == nil {
		return base
	}
	var rev string
	var modified bool
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = strings.TrimSpace(s.Value)
		case "vcs.modified":
			modified = strings.EqualFold(strings.TrimSpace(s.Value), "true")
		}
	}
	if rev == "" {
		return base
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	suffix := "-dev+" + rev
	if modified {
		suffix += ".dirty"
	}
	return base + suffix
}
