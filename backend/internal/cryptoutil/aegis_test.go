package cryptoutil

import (
	"crypto/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, KeySize256)
	_, err := rand.Read(key)
	require.NoError(t, err)
	return key
}

func TestSealOpenAEGIS256RoundTrip(t *testing.T) {
	key := testKey(t)
	plaintext := []byte("aelion node private key material")
	aad := []byte("node-context")

	nonce, sealed, err := SealAEGIS256(key, plaintext, aad)
	require.NoError(t, err)
	assert.Len(t, nonce, NonceSize256)
	assert.NotContains(t, string(sealed), string(plaintext))

	opened, err := OpenAEGIS256(key, nonce, sealed, aad)
	require.NoError(t, err)
	assert.Equal(t, plaintext, opened)
}

func TestOpenAEGIS256RejectsWrongAAD(t *testing.T) {
	key := testKey(t)
	nonce, sealed, err := SealAEGIS256(key, []byte("secret"), []byte("ctx-a"))
	require.NoError(t, err)

	_, err = OpenAEGIS256(key, nonce, sealed, []byte("ctx-b"))
	assert.Error(t, err)
}

func TestOpenAEGIS256RejectsTamperedCiphertext(t *testing.T) {
	key := testKey(t)
	nonce, sealed, err := SealAEGIS256(key, []byte("secret"), nil)
	require.NoError(t, err)

	tampered := append([]byte(nil), sealed...)
	tampered[0] ^= 0xFF

	_, err = OpenAEGIS256(key, nonce, tampered, nil)
	assert.Error(t, err)
}

func TestSealAEGIS256RejectsWrongKeySize(t *testing.T) {
	_, _, err := SealAEGIS256(make([]byte, 16), []byte("secret"), nil)
	assert.Error(t, err)
}
