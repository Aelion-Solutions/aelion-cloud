package daemonauth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

func TestMain(m *testing.M) {
	applog.InitTest()
	m.Run()
}

func TestParseChallenge(t *testing.T) {
	entropy := "0123456789abcdef0123456789abcdef"
	ts := time.Now().UnixMilli()

	parsed := ParseChallenge(fmt.Sprintf("node-1:%d:%s", ts, entropy))
	require.NotNil(t, parsed)
	assert.Equal(t, "node-1", parsed.NodeID)
	assert.Equal(t, float64(ts), parsed.Timestamp)

	assert.Nil(t, ParseChallenge("node-1:123"), "missing entropy part")
	assert.Nil(t, ParseChallenge(fmt.Sprintf(":%d:%s", ts, entropy)), "empty node id")
	assert.Nil(t, ParseChallenge(fmt.Sprintf("node-1:%d:tooshort", ts)), "bad entropy")
	assert.Nil(t, ParseChallenge(fmt.Sprintf("node-1:abc:%s", entropy)), "bad timestamp")
	assert.Nil(t, ParseChallenge(fmt.Sprintf("node-1:%d:%s:extra", ts, entropy)), "too many parts")
}

// signChallenge mirrors the daemon's signing (RSA PKCS1v15 over SHA-256,
// base64 signature) from daemon/internal/auth.
func signChallenge(t *testing.T, key *rsa.PrivateKey, challenge string) string {
	t.Helper()
	hash := sha256.Sum256([]byte(challenge))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(sig)
}

func TestVerifySignature(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))

	challenge := "node-1:1700000000000:0123456789abcdef0123456789abcdef"
	signature := signChallenge(t, key, challenge)

	assert.True(t, verifySignature(challenge, signature, pubPEM))
	assert.False(t, verifySignature(challenge+"x", signature, pubPEM), "tampered challenge")
	assert.False(t, verifySignature(challenge, "not-base64!", pubPEM))
	assert.False(t, verifySignature(challenge, signature, "not a pem"))

	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	assert.False(t, verifySignature(challenge, signChallenge(t, otherKey, challenge), pubPEM), "wrong key")
}

func TestChallengeExpiredWindow(t *testing.T) {
	now := time.Now()
	nowMs := float64(now.UnixMilli())

	assert.False(t, challengeExpired(now, nowMs))
	assert.False(t, challengeExpired(now, nowMs-59_000), "just inside the past window")
	assert.False(t, challengeExpired(now, nowMs+59_000), "clock skew inside window")
	assert.True(t, challengeExpired(now, nowMs-61_000), "expired")
	assert.True(t, challengeExpired(now, nowMs+61_000), "too far in the future")
}

func TestVersionGate(t *testing.T) {
	// Defaults: min 0.5.0 / max 0.99.0 / no pin.
	assert.Nil(t, versionGateFailure("0.5.0", "", "", ""))
	assert.Nil(t, versionGateFailure("0.99.0", "", "", ""))
	assert.Nil(t, versionGateFailure("v0.6.1", "", "", ""), "leading v accepted")
	assert.Nil(t, versionGateFailure("0.6.0-beta.1", "", "", ""), "pre-release suffix dropped")

	if f := versionGateFailure("0.4.9", "", "", ""); assert.NotNil(t, f) {
		assert.Equal(t, FailVersionTooOld, f.Code)
	}
	if f := versionGateFailure("1.0.0", "", "", ""); assert.NotNil(t, f) {
		assert.Equal(t, FailVersionTooNew, f.Code)
	}
	if f := versionGateFailure("garbage", "", "", ""); assert.NotNil(t, f) {
		assert.Equal(t, FailVersionInvalid, f.Code)
	}
	if f := versionGateFailure("0.5", "", "", ""); assert.NotNil(t, f) {
		assert.Equal(t, FailVersionInvalid, f.Code, "two components are invalid")
	}

	// Settings overrides.
	if f := versionGateFailure("0.5.0", "", "0.6.0", ""); assert.NotNil(t, f) {
		assert.Equal(t, FailVersionTooOld, f.Code)
	}
	if f := versionGateFailure("0.9.0", "", "", "0.8.0"); assert.NotNil(t, f) {
		assert.Equal(t, FailVersionTooNew, f.Code)
	}

	// Pinned version overrides the range entirely.
	assert.Nil(t, versionGateFailure("1.2.3", "1.2.3", "", ""))
	if f := versionGateFailure("1.2.4", "1.2.3", "", ""); assert.NotNil(t, f) {
		assert.Equal(t, FailVersionPinMismatch, f.Code)
	}
}

func TestCompareSemver(t *testing.T) {
	assert.Equal(t, 0, compareSemver("1.2.3", "v1.2.3"))
	assert.Equal(t, 1, compareSemver("1.2.4", "1.2.3"))
	assert.Equal(t, -1, compareSemver("0.9.0", "0.10.0"))
	assert.Equal(t, 0, compareSemver("1.2.3-rc.1", "1.2.3"), "pre-release dropped like TS")
	assert.Equal(t, -1, compareSemver("bogus", "1.0.0"), "unparsable compares as older")
}

func TestReadHeaders(t *testing.T) {
	full := http.Header{}
	full.Set("x-node-id", "node-1")
	full.Set("x-challenge", "node-1:1:0123456789abcdef0123456789abcdef")
	full.Set("x-signature", "c2ln")
	full.Set("x-timestamp", "1700000000000")
	full.Set("x-daemon-version", "0.6.0")

	h := ReadHeaders(full)
	require.NotNil(t, h)
	assert.Equal(t, "node-1", h.NodeID)
	assert.Equal(t, float64(1700000000000), h.Timestamp)
	assert.Equal(t, "0.6.0", h.DaemonVersion)

	for _, missing := range []string{"x-node-id", "x-challenge", "x-signature", "x-timestamp", "x-daemon-version"} {
		partial := full.Clone()
		partial.Del(missing)
		assert.Nil(t, ReadHeaders(partial), "missing %s", missing)
	}

	badTS := full.Clone()
	badTS.Set("x-timestamp", "not-a-number")
	assert.Nil(t, ReadHeaders(badTS))
}
