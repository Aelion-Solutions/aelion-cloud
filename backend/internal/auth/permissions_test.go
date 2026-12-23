package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeRequiredPermissions(t *testing.T) {
	// Legacy two-argument form ('servers', 'read').
	assert.Equal(t, []string{"servers.read"}, NormalizeRequiredPermissions([]string{"servers", "read"}))
	// Already-dotted permissions stay untouched.
	assert.Equal(t, []string{"servers.read", "servers.update"},
		NormalizeRequiredPermissions([]string{"servers.read", "servers.update"}))
	assert.Equal(t, []string{"settings.read"}, NormalizeRequiredPermissions([]string{"settings.read"}))
}

func TestHasAllPermissions(t *testing.T) {
	assert.True(t, HasAllPermissions([]string{"servers.read"}, []string{"servers.read", "nodes.read"}))
	assert.True(t, HasAllPermissions(
		[]string{"servers.read", "nodes.read"},
		[]string{"servers.read", "nodes.read"},
	))
	assert.False(t, HasAllPermissions(
		[]string{"servers.read", "servers.delete"},
		[]string{"servers.read"},
	))
	// Wildcard grants everything.
	assert.True(t, HasAllPermissions([]string{"anything.at_all"}, []string{"*"}))
	// Empty combined set denies.
	assert.False(t, HasAllPermissions([]string{"servers.read"}, nil))
	// No required permissions always passes.
	assert.True(t, HasAllPermissions(nil, nil))
}

func TestUnionPermissions(t *testing.T) {
	assert.Equal(t, []string{"a.read", "b.read", "c.read"},
		UnionPermissions([]string{"a.read", "b.read"}, []string{"b.read", "c.read"}))
	assert.Equal(t, []string{}, UnionPermissions(nil, nil))
}

func TestAPIKeyHashing(t *testing.T) {
	raw, prefix := GenerateAPIKey()
	assert.Len(t, prefix, APIKeyPrefixLen)
	assert.Equal(t, raw[:APIKeyPrefixLen], prefix)
	// Hash is deterministic and does not equal the raw key.
	assert.Equal(t, HashAPIKey(raw), HashAPIKey(raw))
	assert.NotEqual(t, raw, HashAPIKey(raw))
}

func TestStripAPIKeyPrefix(t *testing.T) {
	assert.Equal(t, "abcdef12deadbeef", StripAPIKeyPrefix("aelion_abcdef12deadbeef"))
	assert.Equal(t, "noleading", StripAPIKeyPrefix("noleading"))
	assert.Equal(t, "", StripAPIKeyPrefix("aelion_"))
}

func TestIsLegacyAPIKeyPermissions(t *testing.T) {
	assert.False(t, IsLegacyAPIKeyPermissions(nil))
	assert.False(t, IsLegacyAPIKeyPermissions([]string{}))
	assert.True(t, IsLegacyAPIKeyPermissions([]string{"read", "write"}))
	assert.False(t, IsLegacyAPIKeyPermissions([]string{"servers.read"}))
	assert.False(t, IsLegacyAPIKeyPermissions([]string{"*"}))
	assert.False(t, IsLegacyAPIKeyPermissions([]string{"read", "servers.write"}))
}

func TestHasAllPermissionsEmptyRequired(t *testing.T) {
	assert.True(t, HasAllPermissions([]string{}, []string{"servers.read"}))
	assert.True(t, HasAllPermissions(nil, []string{"servers.read"}))
}
