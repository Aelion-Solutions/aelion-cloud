package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/pbkdf2"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/cryptoutil"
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

func TestEncryptNodePrivateKeyFormatAndDecryptability(t *testing.T) {
	want := "-----BEGIN PRIVATE KEY-----\nfake\n-----END PRIVATE KEY-----"
	encrypted, err := EncryptNodePrivateKey(want, "master-secret-value", "node-123")
	require.NoError(t, err)
	parts := strings.Split(encrypted, ":")
	require.Len(t, parts, 4)
	assert.Equal(t, "v2", parts[0])
	assert.Equal(t, "aegis256", parts[1])

	nonce, err := base64.StdEncoding.DecodeString(parts[2])
	require.NoError(t, err)
	sealed, err := base64.StdEncoding.DecodeString(parts[3])
	require.NoError(t, err)
	key := pbkdf2.Key([]byte("master-secret-value"), []byte("aelion-node-node-123"), pbkdf2Iterations, keyLength, sha512.New)
	plain, err := cryptoutil.OpenAEGIS256(key, nonce, sealed, nil)
	require.NoError(t, err)
	assert.Equal(t, want, string(plain))
}
