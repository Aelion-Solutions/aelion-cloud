// Daemon version - synchronized with panel releases or bumped via
// `yarn set-daemon-version <ver>`.
package version

import (
	"runtime/debug"
	"strings"
)

var (
	// Version is the effective daemon version. Release builds may set
	// BuildVersion via -ldflags to suppress source-build VCS metadata.
	Version = "0.8.0-nightly.3" // x-release-please-version

	// BuildVersion can be injected via:
	//   -ldflags "-X github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version.BuildVersion=0.8.0-nightly.1"
	BuildVersion = ""
)

const (
	VersionLabel     = "Alpha"
	ProductNameShort = "AEmon"
)

func init() {
	bi, ok := debug.ReadBuildInfo()
	Version = ResolveVersion(Version, BuildVersion, bi, ok)
}

// Resolved returns the effective daemon version string.
func Resolved() string {
	return Version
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
