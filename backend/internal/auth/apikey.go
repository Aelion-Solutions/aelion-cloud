package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// APIKeyPrefixLen is how many characters of the raw key are stored as prefix.
const APIKeyPrefixLen = 8

// HashAPIKey hashes a raw API key for storage comparison (sha256 hex),
// matching the TS middleware/auth.ts hashApiKey.
func HashAPIKey(rawKey string) string {
	sum := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(sum[:])
}

// StripAPIKeyPrefix removes the public "aelion_" prefix if present.
func StripAPIKeyPrefix(apiKey string) string {
	return strings.TrimPrefix(apiKey, "aelion_")
}

// GenerateAPIKey creates a new raw key (64 hex chars) plus its prefix,
// matching services/users/api-keys.ts (crypto.randomBytes(32).toString('hex')).
func GenerateAPIKey() (rawKey, prefix string) {
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	rawKey = hex.EncodeToString(buf)
	return rawKey, rawKey[:APIKeyPrefixLen]
}

// IsLegacyAPIKeyPermissions reports whether the stored permission list uses
// the legacy non-scoped format (e.g. ["read","write"]): every entry lacks a
// '.' and none is the '*' wildcard.
func IsLegacyAPIKeyPermissions(permissions []string) bool {
	if len(permissions) == 0 {
		return false
	}
	for _, p := range permissions {
		if strings.Contains(p, ".") || p == "*" {
			return false
		}
	}
	return true
}
