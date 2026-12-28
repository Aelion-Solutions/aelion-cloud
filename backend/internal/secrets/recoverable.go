// recoverable.go ports encryptRecoverableSecret/decryptRecoverableSecret/
// isRecoverableSecretCiphertext from backend/utils/secrets.ts: at-rest
// encryption for recoverable secrets (currently: Aero panel/control tokens)
// using the panel master secret.
//
// Current format (enc:v2:): AEGIS-256, "enc:v2:nonce:sealed" (base64 parts).
// Legacy format (enc:v1:): AES-256-GCM, "enc:v1:iv:authTag:ciphertext"
// (base64 parts, 12-byte GCM nonce) - still decrypted so rows written before
// this change keep working.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"strings"

	"golang.org/x/crypto/pbkdf2"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/cryptoutil"
)

const (
	recoverablePrefixV1 = "enc:v1:"
	recoverablePrefixV2 = "enc:v2:"
)

// EncryptRecoverableSecret encrypts with AEGIS-256 (current format, enc:v2:).
func EncryptRecoverableSecret(plaintext, masterSecret, context string) (string, error) {
	salt := []byte("aelion-secret-" + context)
	key := pbkdf2.Key([]byte(masterSecret), salt, pbkdf2Iterations, keyLength, sha512.New)
	defer clear(key)

	nonce, sealed, err := cryptoutil.SealAEGIS256(key, []byte(plaintext), nil)
	if err != nil {
		return "", err
	}
	return recoverablePrefixV2 +
		base64.StdEncoding.EncodeToString(nonce) + ":" +
		base64.StdEncoding.EncodeToString(sealed), nil
}

// IsRecoverableSecretCiphertext ports isRecoverableSecretCiphertext, now
// recognizing either the current or legacy encrypted-value prefix.
func IsRecoverableSecretCiphertext(value string) bool {
	return strings.HasPrefix(value, recoverablePrefixV2) || strings.HasPrefix(value, recoverablePrefixV1)
}

// DecryptRecoverableSecret ports decryptRecoverableSecret. Plaintext values
// (legacy rows, or when isRecoverableSecretCiphertext is false) are returned
// unchanged.
func DecryptRecoverableSecret(value, masterSecret, context string) (string, error) {
	if !IsRecoverableSecretCiphertext(value) {
		return value, nil
	}

	if strings.HasPrefix(value, recoverablePrefixV2) {
		payload := strings.TrimPrefix(value, recoverablePrefixV2)
		parts := strings.Split(payload, ":")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return "", errors.New("invalid recoverable secret ciphertext")
		}
		nonce, err := base64.StdEncoding.DecodeString(parts[0])
		if err != nil {
			return "", err
		}
		if len(nonce) != cryptoutil.NonceSize256 {
			return "", errors.New("invalid recoverable secret nonce length")
		}
		sealed, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return "", err
		}
		salt := []byte("aelion-secret-" + context)
		key := pbkdf2.Key([]byte(masterSecret), salt, pbkdf2Iterations, keyLength, sha512.New)
		defer clear(key)
		plain, err := cryptoutil.OpenAEGIS256(key, nonce, sealed, nil)
		if err != nil {
			return "", err
		}
		return string(plain), nil
	}

	payload := strings.TrimPrefix(value, recoverablePrefixV1)
	parts := strings.Split(payload, ":")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", errors.New("invalid recoverable secret ciphertext")
	}
	iv, err := base64.StdEncoding.DecodeString(parts[0])
	if err != nil {
		return "", err
	}
	tag, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return "", err
	}

	salt := []byte("aelion-secret-" + context)
	key := pbkdf2.Key([]byte(masterSecret), salt, pbkdf2Iterations, keyLength, sha512.New)
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(iv) != gcm.NonceSize() {
		return "", errors.New("invalid recoverable secret IV length")
	}
	plain, err := gcm.Open(nil, iv, append(data, tag...), nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
