package common

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateUsername(t *testing.T) {
	assert.True(t, ValidateUsername("alice_01").Valid)
	assert.False(t, ValidateUsername("").Valid)
	assert.False(t, ValidateUsername("has space").Valid)
	assert.False(t, ValidateUsername("bad-dash").Valid)
	assert.False(t, ValidateUsername(strings.Repeat("a", MaxUsernameLength+1)).Valid)
	assert.True(t, ValidateUsername(strings.Repeat("a", MaxUsernameLength)).Valid)
}

func TestValidateEmail(t *testing.T) {
	assert.True(t, ValidateEmail("user@example.com").Valid)
	assert.True(t, ValidateEmail("first.last+tag@sub.example.org").Valid)
	assert.False(t, ValidateEmail("").Valid)
	assert.False(t, ValidateEmail("not-an-email").Valid)
	assert.False(t, ValidateEmail("user@nodot").Valid)
	assert.False(t, ValidateEmail(".leading@example.com").Valid)
}

func TestValidatePassword(t *testing.T) {
	assert.True(t, ValidatePassword("longenough").Valid)
	assert.True(t, ValidatePassword("12345678").Valid)

	short := ValidatePassword("short")
	assert.False(t, short.Valid)
	assert.Contains(t, short.Error, "at least 8 characters")

	assert.False(t, ValidatePassword("").Valid)
}

func TestValidateName(t *testing.T) {
	assert.True(t, ValidateName("Alice", "First name").Valid)

	empty := ValidateName("", "First name")
	assert.False(t, empty.Valid)
	assert.Equal(t, "First name is required", empty.Error)

	long := ValidateName(strings.Repeat("a", MaxNameLength+1), "First name")
	assert.False(t, long.Valid)

	// Control characters (notably NUL, which Postgres text columns reject with
	// a raw driver error) must be refused up front, not at the database.
	nul := ValidateName("bad\x00name", "Name")
	assert.False(t, nul.Valid)
	assert.True(t, HasControlChars("x\ty"))
	assert.False(t, HasControlChars("normal name 1"))
}
