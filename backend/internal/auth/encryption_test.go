package auth

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
)

func TestTOTPCipherRoundTrip(t *testing.T) {
	c, err := NewTOTPCipher(config.EnvTest)
	require.NoError(t, err)

	encrypted, err := c.Encrypt("JBSWY3DPEHPK3PXP")
	require.NoError(t, err)
	assert.NotContains(t, encrypted, "JBSWY3DPEHPK3PXP")
	assert.True(t, strings.HasPrefix(encrypted, "v2:aegis256:"), "Encrypt should write the current AEGIS-256 format")

	decrypted, err := c.Decrypt(encrypted)
	require.NoError(t, err)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", decrypted)
}

// TestTOTPCipherDecryptsLegacyFormat locks in backward compatibility: 2FA
// secrets encrypted with the pre-AEGIS AES-256-GCM format (3-part
// ivHex:authTagHex:cipherHex) must keep decrypting after this change, since
// existing users cannot re-encrypt secrets they can't see in plaintext.
func TestTOTPCipherDecryptsLegacyFormat(t *testing.T) {
	c, err := NewTOTPCipher(config.EnvTest)
	require.NoError(t, err)

	aead, err := c.gcm()
	require.NoError(t, err)
	iv := make([]byte, 16)
	_, err = rand.Read(iv)
	require.NoError(t, err)
	sealed := aead.Seal(nil, iv, []byte("JBSWY3DPEHPK3PXP"), nil)
	ct := sealed[:len(sealed)-16]
	tag := sealed[len(sealed)-16:]
	legacy := hex.EncodeToString(iv) + ":" + hex.EncodeToString(tag) + ":" + hex.EncodeToString(ct)

	decrypted, err := c.Decrypt(legacy)
	require.NoError(t, err)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", decrypted)
}

func TestTOTPCipherRejectsTampered(t *testing.T) {
	c, err := NewTOTPCipher(config.EnvTest)
	require.NoError(t, err)

	encrypted, err := c.Encrypt("secret-value")
	require.NoError(t, err)

	_, err = c.Decrypt("not-three-parts")
	assert.Error(t, err)

	// Flip a ciphertext byte; the GCM auth tag must reject it.
	tampered := []byte(encrypted)
	last := len(tampered) - 1
	if tampered[last] == 'a' {
		tampered[last] = 'b'
	} else {
		tampered[last] = 'a'
	}
	_, err = c.Decrypt(string(tampered))
	assert.Error(t, err)
}
