package auth

import "strings"

// NormalizeRequiredPermissions mirrors the TS authorize() legacy two-argument
// form: ('servers', 'read') becomes ['servers.read'].
func NormalizeRequiredPermissions(required []string) []string {
	if len(required) == 2 && !strings.Contains(required[0], ".") && !strings.Contains(required[1], ".") {
		return []string{required[0] + "." + required[1]}
	}
	return required
}

// HasPermission reports whether perm is covered by the granted permission list,
// supporting global wildcard ("*") and resource wildcards ("servers.*").
func HasPermission(granted []string, perm string) bool {
	if perm == "" {
		return false
	}
	var resourceWildcard string
	if perm != "*" {
		if idx := strings.IndexByte(perm, '.'); idx > 0 {
			resourceWildcard = perm[:idx] + ".*"
		}
	}
	for _, g := range granted {
		if g == "*" || g == perm {
			return true
		}
		if resourceWildcard != "" && g == resourceWildcard {
			return true
		}
	}
	return false
}

// HasAllPermissions reports whether every required permission is present in
// the combined set (supporting '*' and '<resource>.*' wildcards).
func HasAllPermissions(required, combined []string) bool {
	if len(required) == 0 {
		return true
	}
	for _, p := range required {
		if !HasPermission(combined, p) {
			return false
		}
	}
	return true
}

// IntersectPermissions filters requested permissions to only those covered by
// allowed (respecting '*' and '<resource>.*' wildcards without escalating).
func IntersectPermissions(requested, allowed []string) []string {
	if len(requested) == 0 || len(allowed) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(requested))
	seen := make(map[string]struct{}, len(requested))
	for _, perm := range requested {
		p := strings.TrimSpace(perm)
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		if HasPermission(allowed, p) {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

// PermissionsSubset reports whether every permission in target is covered by
// callerGranted. An empty target set is always a subset.
func PermissionsSubset(callerGranted, target []string) bool {
	return HasAllPermissions(target, callerGranted)
}

// UnionPermissions dedupes role + user permissions preserving order
// (role permissions first, then user-specific additions).
func UnionPermissions(rolePermissions, userPermissions []string) []string {
	out := make([]string, 0, len(rolePermissions)+len(userPermissions))
	seen := make(map[string]struct{}, len(rolePermissions)+len(userPermissions))
	for _, list := range [][]string{rolePermissions, userPermissions} {
		for _, p := range list {
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}
