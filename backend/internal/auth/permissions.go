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

// HasAllPermissions reports whether every required permission is present in
// the combined set (or the '*' wildcard is).
func HasAllPermissions(required, combined []string) bool {
	set := make(map[string]struct{}, len(combined))
	for _, p := range combined {
		set[p] = struct{}{}
	}
	if _, ok := set["*"]; ok {
		return true
	}
	for _, p := range required {
		if _, ok := set[p]; !ok {
			return false
		}
	}
	return true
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
