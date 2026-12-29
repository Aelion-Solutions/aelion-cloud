package panelrelay

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

// sealer encrypts relay messages. Control requests carry secrets and file
// contents and make nodes act, so access to Redis alone must not be enough to
// read or forge them. Panels of other installations on the same Redis are kept
// apart the same way.
type sealer struct {
	aead cipher.AEAD
}

func newSealer(secret string) (*sealer, error) {
	if secret == "" {
		return nil, errors.New("panel relay needs a shared secret")
	}
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, "aelion panel relay v1", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &sealer{aead: aead}, nil
}

// seal binds the message to its channel, so it can't be replayed on another one.
func (s *sealer) seal(channel string, plain []byte) ([]byte, error) {
	if len(plain) > maxMessageBytes {
		return nil, errTooLarge
	}
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(plain)+s.aead.Overhead())
	_, _ = rand.Read(nonce)
	return s.aead.Seal(nonce, nonce, plain, []byte(channel)), nil
}

func (s *sealer) open(channel string, sealed []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("message too short")
	}
	return s.aead.Open(nil, sealed[:n], sealed[n:], []byte(channel))
}
