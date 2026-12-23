package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/pbkdf2"
)

func TestEncryptDecryptRecoverableSecretRoundTrip(t *testing.T) {
	encrypted, err := EncryptRecoverableSecret("aero-panel-token-raw", "master-secret-value", "aero-panel-server-1")
	require.NoError(t, err)
	assert.True(t, IsRecoverableSecretCiphertext(encrypted))
	assert.Regexp(t, "^enc:v2:", encrypted)

	plain, err := DecryptRecoverableSecret(encrypted, "master-secret-value", "aero-panel-server-1")
	require.NoError(t, err)
	assert.Equal(t, "aero-panel-token-raw", plain)
}

func TestDecryptRecoverableSecretPlaintextPassthrough(t *testing.T) {
	assert.False(t, IsRecoverableSecretCiphertext("plain-unencrypted-token"))

	plain, err := DecryptRecoverableSecret("plain-unencrypted-token", "master-secret-value", "aero-panel-server-1")
	require.NoError(t, err)
	assert.Equal(t, "plain-unencrypted-token", plain)
}

// TestDecryptRecoverableSecretLegacyFormat locks in backward compatibility:
// Aero tokens encrypted before the AEGIS-256 migration used the enc:v1:
// AES-256-GCM format (12-byte nonce, tag stored apart). They must keep
// decrypting so existing rows aren't invalidated by this change.
func TestDecryptRecoverableSecretLegacyFormat(t *testing.T) {
	masterSecret := "master-secret-value"
	context := "aero-panel-server-1"
	salt := []byte("aelion-secret-" + context)
	key := pbkdf2.Key([]byte(masterSecret), salt, pbkdf2Iterations, keyLength, sha512.New)

	iv := make([]byte, 12)
	_, err := rand.Read(iv)
	require.NoError(t, err)
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	gcm, err := cipher.NewGCM(block)
	require.NoError(t, err)
	sealed := gcm.Seal(nil, iv, []byte("legacy-aero-token"), nil)
	ciphertext := sealed[:len(sealed)-gcm.Overhead()]
	tag := sealed[len(sealed)-gcm.Overhead():]
	legacy := "enc:v1:" +
		base64.StdEncoding.EncodeToString(iv) + ":" +
		base64.StdEncoding.EncodeToString(tag) + ":" +
		base64.StdEncoding.EncodeToString(ciphertext)

	assert.True(t, IsRecoverableSecretCiphertext(legacy))
	plain, err := DecryptRecoverableSecret(legacy, masterSecret, context)
	require.NoError(t, err)
	assert.Equal(t, "legacy-aero-token", plain)
}

func TestDecryptRecoverableSecretRejectsMalformed(t *testing.T) {
	_, err := DecryptRecoverableSecret("enc:v2:not-enough-parts", "master-secret-value", "ctx")
	assert.Error(t, err)

	_, err = DecryptRecoverableSecret("enc:v1:not-enough-parts", "master-secret-value", "ctx")
	assert.Error(t, err)
}
