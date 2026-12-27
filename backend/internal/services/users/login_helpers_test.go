package users

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateInputFieldNames(t *testing.T) {
	active := true
	in := UpdateInput{
		Username:     "alice",
		Email:        "a@example.com",
		Password:     "secret",
		HasFirstName: true,
		HasLastName:  true,
		RoleID:       "role_1",
		Role:         "admin",
		Permissions:  []string{"servers.read"},
		IsActive:     &active,
	}
	assert.Equal(t, []string{
		"username", "email", "password", "firstName", "lastName",
		"roleId", "role", "permissions", "isActive",
	}, in.FieldNames())
	assert.Equal(t, []string{}, UpdateInput{}.FieldNames())
}

func TestGenerateRefreshToken(t *testing.T) {
	a := generateRefreshToken()
	b := generateRefreshToken()
	assert.Len(t, a, 80) // 40 bytes hex-encoded
	assert.Len(t, b, 80)
	assert.NotEqual(t, a, b)
}

func TestVerifyTOTP(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP" // known test secret (base32)
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)
	ok, step := verifyTOTPWithStep(code, secret)
	assert.True(t, ok)
	assert.Positive(t, step)
	ok, _ = verifyTOTPWithStep("000000", secret)
	assert.False(t, ok)
	ok, _ = verifyTOTPWithStep(code, "INVALIDSECRET00")
	assert.False(t, ok)
}

func TestAvatarURL(t *testing.T) {
	assert.Equal(t, "/uploads/avatars/user.png", AvatarURL("user.png"))
}
