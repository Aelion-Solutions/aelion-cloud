package nodes

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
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

func TestRegistrationTokenDomainSeparatedFromAccessTokens(t *testing.T) {
	s := newTokenService("shared-secret-32-chars-minimum-len")

	token, err := s.signRegistrationToken("node-1", "alpha", time.Hour)
	require.NoError(t, err)

	// Registration JWT must not verify as a user access JWT.
	_, err = auth.VerifyAccessToken("shared-secret-32-chars-minimum-len", token)
	assert.Error(t, err)

	// Token with wrong type signed with the registration signing key must still be rejected by Register.
	wrongTypeTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, registrationClaims{
		Type:   "other",
		NodeID: "node-1",
	}).SignedString(registrationSigningKey(s.cfg.JWT.Secret))
	require.NoError(t, err)

	svc := NewService(&store.Store{Queries: db.New(fakeDB{})}, nil, nil, nil, s.cfg, nil, nil)
	_, svcErr := svc.Register(context.Background(), wrongTypeTok, "irrelevant")
	require.NotNil(t, svcErr)
	assert.Equal(t, "INVALID_TOKEN", svcErr.Code)
}

func TestValidatePublicKey(t *testing.T) {
	validPub, _, err := secrets.GenerateNodeKeyPair()
	require.NoError(t, err)
	assert.Nil(t, validatePublicKey(validPub))

	// Fake PEM header with invalid DER must be rejected.
	svcErr := validatePublicKey("-----BEGIN PUBLIC KEY-----\nabc\n-----END PUBLIC KEY-----")
	require.NotNil(t, svcErr)
	assert.Equal(t, "INVALID_KEY", svcErr.Code)

	svcErr = validatePublicKey("not a key")
	require.NotNil(t, svcErr)
	assert.Equal(t, "INVALID_KEY", svcErr.Code)

	// Non-RSA (ECDSA) key must be rejected.
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	ecDER, err := x509.MarshalPKIXPublicKey(&ecKey.PublicKey)
	require.NoError(t, err)
	ecPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: ecDER}))
	svcErr = validatePublicKey(ecPEM)
	require.NotNil(t, svcErr)
	assert.Equal(t, "INVALID_KEY", svcErr.Code)

	// Weak 1024-bit RSA key must be rejected.
	weakRSA, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	weakDER, err := x509.MarshalPKIXPublicKey(&weakRSA.PublicKey)
	require.NoError(t, err)
	weakPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: weakDER}))
	svcErr = validatePublicKey(weakPEM)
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
