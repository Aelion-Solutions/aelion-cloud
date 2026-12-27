package secrets

import (
	"encoding/base64"
	"testing"
)

func TestDecryptRejectsInvalidNonceAndIVLengthsWithoutPanicking(t *testing.T) {
	shortB64 := base64.StdEncoding.EncodeToString([]byte{1, 2, 3})
	dataB64 := base64.StdEncoding.EncodeToString([]byte("ciphertext"))
	tagB64 := base64.StdEncoding.EncodeToString(make([]byte, 16))

	if _, err := DecryptRecoverableSecret("enc:v2:"+shortB64+":"+dataB64, "master-secret", "ctx"); err == nil {
		t.Fatal("expected error for truncated enc:v2 nonce")
	}
	if _, err := DecryptRecoverableSecret("enc:v1:"+shortB64+":"+tagB64+":"+dataB64, "master-secret", "ctx"); err == nil {
		t.Fatal("expected error for truncated enc:v1 IV")
	}
	key := make([]byte, 32)
	if _, err := decryptSecret(dataB64, shortB64, "", key); err == nil {
		t.Fatal("expected error for truncated AEGIS-256 nonce in decryptSecret")
	}
	if _, err := decryptSecret(dataB64, "", tagB64, key); err == nil {
		t.Fatal("expected error for empty AES-GCM IV in decryptSecret")
	}
}
