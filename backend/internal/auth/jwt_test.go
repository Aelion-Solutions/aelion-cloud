package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

func TestMain(m *testing.M) {
	applog.InitTest()
	m.Run()
}

func TestJWTRoundTrip(t *testing.T) {
	claims := Claims{
		UserID:      "user_1",
		Username:    "alice",
		Role:        "admin",
		RoleID:      "role_1",
		Permissions: []string{"*"},
		SessionID:   "session_1",
	}

	token, err := SignAccessToken("secret", claims, 15*time.Minute)
	require.NoError(t, err)

	parsed, err := VerifyAccessToken("secret", token)
	require.NoError(t, err)
	assert.Equal(t, "user_1", parsed.UserID)
	assert.Equal(t, "alice", parsed.Username)
	assert.Equal(t, "admin", parsed.Role)
	assert.Equal(t, "role_1", parsed.RoleID)
	assert.Equal(t, []string{"*"}, parsed.Permissions)
	assert.Equal(t, "session_1", parsed.SessionID)
}

func TestJWTWrongSecret(t *testing.T) {
	token, err := SignAccessToken("secret", Claims{UserID: "u"}, time.Minute)
	require.NoError(t, err)

	_, err = VerifyAccessToken("other-secret", token)
	assert.Error(t, err)
}

func TestJWTExpired(t *testing.T) {
	token, err := SignAccessToken("secret", Claims{UserID: "u"}, -time.Minute)
	require.NoError(t, err)

	_, err = VerifyAccessToken("secret", token)
	assert.ErrorIs(t, err, ErrTokenExpired)
}

func TestJWTRejectsNonHMACAlgorithm(t *testing.T) {
	tok := jwt.NewWithClaims(jwt.SigningMethodNone, Claims{UserID: "u"})
	signed, err := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	_, err = VerifyAccessToken("secret", signed)
	assert.Error(t, err)
}

func TestParseLifetime(t *testing.T) {
	assert.Equal(t, 15*time.Minute, ParseLifetime("15m", time.Hour))
	assert.Equal(t, 12*time.Hour, ParseLifetime("12h", time.Hour))
	assert.Equal(t, 7*24*time.Hour, ParseLifetime("7d", time.Hour))
	assert.Equal(t, 30*time.Second, ParseLifetime("30", time.Hour))
	assert.Equal(t, time.Hour, ParseLifetime("", time.Hour))
	assert.Equal(t, time.Hour, ParseLifetime("bogus", time.Hour))
	assert.Equal(t, time.Hour, ParseLifetime("xd", time.Hour))
}
