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

func testEncryptionKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, keyLength)
	_, err := rand.Read(key)
	require.NoError(t, err)
	return key
}

func TestEncryptDecryptSecretRoundTrip(t *testing.T) {
	key := testEncryptionKey(t)

	encrypted, iv, authTag, err := encryptSecret("super-secret-value", key)
	require.NoError(t, err)
	assert.Empty(t, authTag, "current format embeds the tag in the sealed blob")

	plain, err := decryptSecret(encrypted, iv, authTag, key)
	require.NoError(t, err)
	assert.Equal(t, "super-secret-value", plain)
}

// TestDecryptSecretLegacyFormat locks in backward compatibility: secrets.enc
// files written before the AEGIS-256 migration used AES-256-GCM with a
// 16-byte IV and a separately stored auth tag. They must keep decrypting so
// existing installs don't get locked out of their master secret on upgrade.
func TestDecryptSecretLegacyFormat(t *testing.T) {
	key := testEncryptionKey(t)

	iv := make([]byte, 16)
	_, err := rand.Read(iv)
	require.NoError(t, err)
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	gcm, err := cipher.NewGCMWithNonceSize(block, 16)
	require.NoError(t, err)
	sealed := gcm.Seal(nil, iv, []byte("legacy-master-secret"), nil)
	ciphertext := sealed[:len(sealed)-16]
	tag := sealed[len(sealed)-16:]

	plain, err := decryptSecret(
		base64.StdEncoding.EncodeToString(ciphertext),
		base64.StdEncoding.EncodeToString(iv),
		base64.StdEncoding.EncodeToString(tag),
		key,
	)
	require.NoError(t, err)
	assert.Equal(t, "legacy-master-secret", plain)
}

func TestEncryptNodePrivateKeyRoundTrip(t *testing.T) {
	encrypted, err := EncryptNodePrivateKey("-----BEGIN PRIVATE KEY-----\nfake\n-----END PRIVATE KEY-----", "master-secret-value", "node-123")
	require.NoError(t, err)
	assert.Contains(t, encrypted, "v2:aegis256:")

	plain, err := DecryptNodePrivateKey(encrypted, "master-secret-value", "node-123")
	require.NoError(t, err)
	assert.Equal(t, "-----BEGIN PRIVATE KEY-----\nfake\n-----END PRIVATE KEY-----", plain)
}

func TestDecryptNodePrivateKeyLegacyFormat(t *testing.T) {
	masterSecret := "master-secret-value"
	nodeID := "node-123"
	salt := []byte("aelion-node-" + nodeID)

	// Mirrors the pre-AEGIS EncryptNodePrivateKey: AES-256-GCM, 16-byte IV,
	// bare "iv:authTag:ciphertext" (3 parts, no version prefix).
	key := pbkdf2.Key([]byte(masterSecret), salt, pbkdf2Iterations, keyLength, sha512.New)
	iv := make([]byte, 16)
	_, err := rand.Read(iv)
	require.NoError(t, err)
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	gcm, err := cipher.NewGCMWithNonceSize(block, 16)
	require.NoError(t, err)
	sealed := gcm.Seal(nil, iv, []byte("legacy-private-key"), nil)
	ciphertext := sealed[:len(sealed)-16]
	tag := sealed[len(sealed)-16:]
	legacy := base64.StdEncoding.EncodeToString(iv) + ":" +
		base64.StdEncoding.EncodeToString(tag) + ":" +
		base64.StdEncoding.EncodeToString(ciphertext)

	plain, err := DecryptNodePrivateKey(legacy, masterSecret, nodeID)
	require.NoError(t, err)
	assert.Equal(t, "legacy-private-key", plain)
}

func TestDecryptNodePrivateKeyRejectsMalformed(t *testing.T) {
	_, err := DecryptNodePrivateKey("not-a-valid-format", "master-secret", "node-123")
	assert.Error(t, err)
}
