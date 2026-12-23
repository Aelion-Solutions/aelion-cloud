package nodes

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
)

func newTokenService(secret string) *Service {
	cfg := &config.Config{}
	cfg.JWT.Secret = secret
	return &Service{cfg: cfg, log: applog.With("nodes")}
}

func TestRegistrationTokenRoundTrip(t *testing.T) {
	s := newTokenService("test-secret")

	token, err := s.signRegistrationToken("node-1", "alpha", time.Hour)
	require.NoError(t, err)

	claims, err := s.verifyRegistrationToken(token)
	require.NoError(t, err)
	assert.Equal(t, "node_registration", claims.Type)
	assert.Equal(t, "node-1", claims.NodeID)
	assert.Equal(t, "alpha", claims.NodeName)
}

func TestRegistrationTokenExpired(t *testing.T) {
	s := newTokenService("test-secret")

	token, err := s.signRegistrationToken("node-1", "alpha", -time.Minute)
	require.NoError(t, err)

	_, err = s.verifyRegistrationToken(token)
	assert.Error(t, err)
}

func TestRegistrationTokenWrongSecret(t *testing.T) {
	token, err := newTokenService("secret-a").signRegistrationToken("node-1", "alpha", time.Hour)
	require.NoError(t, err)

	_, err = newTokenService("secret-b").verifyRegistrationToken(token)
	assert.Error(t, err)
}

func TestHashTokenDeterministic(t *testing.T) {
	a := hashToken("token-value")
	assert.Equal(t, a, hashToken("token-value"))
	assert.NotEqual(t, a, hashToken("other"))
	assert.Len(t, a, 64, "sha256 hex")
}

func TestValidatePublicKey(t *testing.T) {
	assert.Nil(t, validatePublicKey("-----BEGIN PUBLIC KEY-----\nabc\n-----END PUBLIC KEY-----"))
	svcErr := validatePublicKey("not a key")
	require.NotNil(t, svcErr)
	assert.Equal(t, "INVALID_KEY", svcErr.Code)
}

func TestNodeKeyEncryptionRoundTrip(t *testing.T) {
	publicKey, privateKey, err := secrets.GenerateNodeKeyPair()
	require.NoError(t, err)
	assert.Contains(t, publicKey, "-----BEGIN PUBLIC KEY-----")
	assert.Contains(t, privateKey, "-----BEGIN PRIVATE KEY-----")

	encrypted, err := secrets.EncryptNodePrivateKey(privateKey, "master-secret", "node-1")
	require.NoError(t, err)
	assert.NotContains(t, encrypted, privateKey)

	decrypted, err := secrets.DecryptNodePrivateKey(encrypted, "master-secret", "node-1")
	require.NoError(t, err)
	assert.Equal(t, privateKey, decrypted)

	// Wrong node id derives a different key.
	_, err = secrets.DecryptNodePrivateKey(encrypted, "master-secret", "node-2")
	assert.Error(t, err)
}
