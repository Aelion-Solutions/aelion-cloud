// Package cryptoutil owns the AEGIS-256 AEAD implementation (RFC
// draft-irtf-cfrg-aegis-aead) as the panel's default at-rest cipher, so it's
// used and tested in exactly one place. Callers that need to keep
// decrypting older AES-256-GCM ciphertext do so with their own local
// fallback code; this package only ever writes/reads the new format.
//
// The AEGIS implementation itself lives in ./aegisimpl, vendored from
// github.com/ericlagergren/aegis rather than pulled in as a live dependency
// - see aegisimpl/NOTICE for why and what (if anything) was changed.
package cryptoutil

import (
	"crypto/rand"
	"errors"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/cryptoutil/aegisimpl"
)

// KeySize256 is the AEGIS-256 key size in bytes (matches the 32-byte keys
// already derived throughout backend/internal/secrets and backend/internal/auth).
const KeySize256 = aegis.KeySize256

// NonceSize256 is the AEGIS-256 nonce size in bytes.
const NonceSize256 = aegis.NonceSize256

// SealAEGIS256 encrypts plaintext with AEGIS-256 under key, authenticating
// aad. It generates a fresh random nonce and returns it alongside the sealed
// output (ciphertext with the tag appended, per cipher.AEAD.Seal).
func SealAEGIS256(key, plaintext, aad []byte) (nonce, sealed []byte, err error) {
	if len(key) != KeySize256 {
		return nil, nil, errors.New("cryptoutil: AEGIS-256 key must be 32 bytes")
	}
	aead, err := aegis.New(key)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, NonceSize256)
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	sealed = aead.Seal(nil, nonce, plaintext, aad)
	return nonce, sealed, nil
}

// OpenAEGIS256 decrypts a value produced by SealAEGIS256.
func OpenAEGIS256(key, nonce, sealed, aad []byte) ([]byte, error) {
	if len(key) != KeySize256 {
		return nil, errors.New("cryptoutil: AEGIS-256 key must be 32 bytes")
	}
	aead, err := aegis.New(key)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, nonce, sealed, aad)
}
