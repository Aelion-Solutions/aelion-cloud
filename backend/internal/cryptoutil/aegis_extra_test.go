package cryptoutil

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenAEGIS256RejectsWrongKeySize(t *testing.T) {
	t.Parallel()

	for _, keyLen := range []int{0, 16, 31, 33, 64} {
		_, err := OpenAEGIS256(make([]byte, keyLen), make([]byte, NonceSize256), make([]byte, 32), nil)
		assert.Error(t, err, "expected error for key len %d", keyLen)
	}
}

func TestSealOpenAEGIS256EdgeCases(t *testing.T) {
	t.Parallel()

	key := testKey(t)
	otherKey := testKey(t)

	for _, tc := range []struct {
		name      string
		plaintext []byte
		aad       []byte
	}{
		{name: "empty plaintext and nil AAD", plaintext: []byte{}, aad: nil},
		{name: "empty plaintext with AAD", plaintext: []byte{}, aad: []byte("header-only")},
		{name: "multi-block payload", plaintext: bytes.Repeat([]byte("aegis-block-"), 30), aad: bytes.Repeat([]byte("ad"), 25)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			nonce, sealed, err := SealAEGIS256(key, tc.plaintext, tc.aad)
			require.NoError(t, err)
			require.Len(t, nonce, NonceSize256)

			opened, err := OpenAEGIS256(key, nonce, sealed, tc.aad)
			require.NoError(t, err)
			assert.True(t, bytes.Equal(tc.plaintext, opened), "expected %x, got %x", tc.plaintext, opened)

			_, err = OpenAEGIS256(otherKey, nonce, sealed, tc.aad)
			assert.Error(t, err)
		})
	}
}
