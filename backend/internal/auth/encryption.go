package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/cryptoutil"
)

// TOTPCipher encrypts/decrypts TOTP secrets. Current format is AEGIS-256:
// "v2:aegis256:nonceHex:sealedHex". It also decrypts the legacy format from
// services/users/auth/encryption.ts, AES-256-GCM as "ivHex:authTagHex:cipherHex"
// (3 parts vs. the new format's 4), so 2FA secrets encrypted before this
// change keep working without forcing every user to re-enroll.
type TOTPCipher struct {
	key []byte
}

// NewTOTPCipher resolves TWO_FACTOR_ENCRYPTION_KEY (hex). Production requires
// it; other environments fall back to an ephemeral random key.
func NewTOTPCipher(env config.Environment) (*TOTPCipher, error) {
	keyHex := os.Getenv("TWO_FACTOR_ENCRYPTION_KEY")
	if keyHex == "" {
		if env == config.EnvProduction {
			return nil, errors.New("TWO_FACTOR_ENCRYPTION_KEY is required in production: " +
				"without it, all existing 2FA secrets become undecryptable on restart")
		}
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		keyHex = hex.EncodeToString(buf)
	}
	key, err := hex.DecodeString(keyHex)
	if err != nil || len(key) < 32 {
		return nil, fmt.Errorf("TWO_FACTOR_ENCRYPTION_KEY must be at least 32 bytes of hex")
	}
	return &TOTPCipher{key: key[:32]}, nil
}

func (c *TOTPCipher) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return nil, err
	}
	// Node uses a 16-byte IV with AES-GCM; Go supports it via NewGCMWithNonceSize.
	return cipher.NewGCMWithNonceSize(block, 16)
}

// Encrypt returns "v2:aegis256:nonceHex:sealedHex".
func (c *TOTPCipher) Encrypt(plaintext string) (string, error) {
	nonce, sealed, err := cryptoutil.SealAEGIS256(c.key, []byte(plaintext), nil)
	if err != nil {
		return "", err
	}
	return "v2:aegis256:" + hex.EncodeToString(nonce) + ":" + hex.EncodeToString(sealed), nil
}

// Decrypt reverses Encrypt, and also accepts the legacy AES-256-GCM format.
func (c *TOTPCipher) Decrypt(encrypted string) (string, error) {
	parts := strings.Split(encrypted, ":")
	switch len(parts) {
	case 4:
		if parts[0] != "v2" || parts[1] != "aegis256" {
			return "", errors.New("malformed encrypted TOTP secret")
		}
		nonce, err := hex.DecodeString(parts[2])
		if err != nil {
			return "", err
		}
		if len(nonce) != cryptoutil.NonceSize256 {
			return "", errors.New("invalid TOTP nonce length")
		}
		sealed, err := hex.DecodeString(parts[3])
		if err != nil {
			return "", err
		}
		plain, err := cryptoutil.OpenAEGIS256(c.key, nonce, sealed, nil)
		if err != nil {
			return "", err
		}
		return string(plain), nil
	case 3:
		iv, err := hex.DecodeString(parts[0])
		if err != nil {
			return "", err
		}
		tag, err := hex.DecodeString(parts[1])
		if err != nil {
			return "", err
		}
		ct, err := hex.DecodeString(parts[2])
		if err != nil {
			return "", err
		}
		aead, err := c.gcm()
		if err != nil {
			return "", err
		}
		if len(iv) != aead.NonceSize() {
			return "", errors.New("invalid TOTP IV length")
		}
		plain, err := aead.Open(nil, iv, append(ct, tag...), nil)
		if err != nil {
			return "", err
		}
		return string(plain), nil
	default:
		return "", errors.New("malformed encrypted TOTP secret")
	}
}
