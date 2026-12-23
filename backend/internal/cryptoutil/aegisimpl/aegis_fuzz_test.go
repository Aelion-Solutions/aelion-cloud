package aegis

import (
	"bytes"
	"testing"
)

// FuzzSealOpen128L and FuzzSealOpen256 round-trip arbitrary key/nonce/
// plaintext/AAD combinations through the public cipher.AEAD API. They exist
// to catch anything the subtle_helpers.go swap (see NOTICE) could have
// broken - buffer aliasing bugs in particular, since SliceForAppend/
// InexactOverlap are exactly the functions that guard against them - beyond
// what the fixed RFC vectors in aegis_rfc_vectors_test.go exercise.
func FuzzSealOpen128L(f *testing.F) {
	f.Add(make([]byte, KeySize128L), make([]byte, NonceSize128L), []byte("plaintext"), []byte("aad"))
	fuzzSealOpen(f, KeySize128L, NonceSize128L)
}

func FuzzSealOpen256(f *testing.F) {
	f.Add(make([]byte, KeySize256), make([]byte, NonceSize256), []byte("plaintext"), []byte("aad"))
	fuzzSealOpen(f, KeySize256, NonceSize256)
}

func fuzzSealOpen(f *testing.F, keySize, nonceSize int) {
	f.Fuzz(func(t *testing.T, keySeed, nonceSeed, plaintext, aad []byte) {
		key := make([]byte, keySize)
		copy(key, keySeed)
		nonce := make([]byte, nonceSize)
		copy(nonce, nonceSeed)

		aead, err := New(key)
		if err != nil {
			t.Fatal(err)
		}
		sealed := aead.Seal(nil, nonce, plaintext, aad)
		opened, err := aead.Open(nil, nonce, sealed, aad)
		if err != nil {
			t.Fatalf("Open failed on our own Seal output: %v", err)
		}
		if !bytes.Equal(opened, plaintext) {
			t.Fatalf("round trip mismatch: got %x, want %x", opened, plaintext)
		}

		// Tampering the sealed output must never authenticate.
		if len(sealed) > 0 {
			tampered := append([]byte(nil), sealed...)
			tampered[0] ^= 0xFF
			if _, err := aead.Open(nil, nonce, tampered, aad); err == nil {
				t.Fatalf("Open accepted tampered ciphertext")
			}
		}
	})
}
