// Package compat ports backend/services/plugins/compat/*.
package compat

import (
	"regexp"
	"strings"
)

var floatingVersionRE = regexp.MustCompile(`(?i)^(latest|stable|snapshot|recommended)$`)

// ParseVersionParts ports parseVersionParts.
func ParseVersionParts(raw string) []int {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(strings.ToLower(cleaned), "v")
	cleaned = regexp.MustCompile(`(?i)[._-]?(?:build|snapshot|rc|pre|beta|alpha).*$`).ReplaceAllString(cleaned, "")
	parts := regexp.MustCompile(`[^0-9]+`).Split(cleaned, -1)
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		n := 0
		for _, ch := range p {
			if ch < '0' || ch > '9' {
				n = 0
				break
			}
			n = n*10 + int(ch-'0')
		}
		if n > 0 || p == "0" {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return []int{0}
	}
	return out
}

// IsComparableVersion ports isComparableVersion.
func IsComparableVersion(version string) bool {
	trimmed := strings.TrimSpace(version)
	if trimmed == "" || floatingVersionRE.MatchString(trimmed) {
		return false
	}
	return strings.ContainsAny(trimmed, "0123456789")
}

// CompareVersions ports compareVersions.
func CompareVersions(a, b string) int {
	pa := ParseVersionParts(a)
	pb := ParseVersionParts(b)
	maxLen := len(pa)
	if len(pb) > maxLen {
		maxLen = len(pb)
	}
	for i := 0; i < maxLen; i++ {
		da, db := 0, 0
		if i < len(pa) {
			da = pa[i]
		}
		if i < len(pb) {
			db = pb[i]
		}
		if da < db {
			return -1
		}
		if da > db {
			return 1
		}
	}
	return 0
}

// VersionInRange ports versionInRange.
func VersionInRange(version, min, max string) bool {
	return CompareVersions(version, min) >= 0 && CompareVersions(version, max) <= 0
}

// NormalizeSoftware ports normalizeSoftware.
func NormalizeSoftware(software string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(software)), " ", ""), "_", "")
}

// SoftwareAliases ports softwareAliases.
func SoftwareAliases(software string) []string {
	switch NormalizeSoftware(software) {
	case "paper":
		return []string{"paper", "purpur"}
	case "spigot":
		return []string{"spigot", "craftbukkit", "paper"}
	case "purpur":
		return []string{"purpur", "paper"}
	case "velocity":
		return []string{"velocity"}
	case "bungeecord", "waterfall":
		return []string{"bungeecord", "waterfall"}
	default:
		key := NormalizeSoftware(software)
		if key == "" {
			return nil
		}
		return []string{key}
	}
}
