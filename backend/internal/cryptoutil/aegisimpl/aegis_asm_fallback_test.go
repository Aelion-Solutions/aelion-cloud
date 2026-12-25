//go:build (amd64 || arm64) && gc && !purego

package aegis

import (
	"bytes"
	"testing"
)

func TestAsmDispatchGenericFallback(t *testing.T) {
	prev := haveAsm
	haveAsm = false
	t.Cleanup(func() { haveAsm = prev })

	// Exercise aesRound, update128L, update256 fallback paths.
	var out [16]byte
	in := [16]byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f}
	rk := [16]byte{0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x1f}
	want := [16]byte{0x7a, 0x7b, 0x4e, 0x56, 0x38, 0x78, 0x25, 0x46, 0xa8, 0xc0, 0x47, 0x7a, 0x3b, 0x81, 0x3f, 0x43}
	aesRound(&out, &in, &rk)
	if out != want {
		t.Fatalf("aesRound fallback = %x, want %x", out, want)
	}

	var s128 state128L
	var m128 [BlockSize128L]byte
	update128L(&s128, &m128)

	var s256 state256
	var m256 [BlockSize256]byte
	update256(&s256, &m256)

	// Exercise seal128L/open128L and seal256/open256 fallback paths.
	for _, keyLen := range []int{KeySize128L, KeySize256} {
		key := make([]byte, keyLen)
		aead, err := New(key)
		if err != nil {
			t.Fatal(err)
		}
		nonce := make([]byte, aead.NonceSize())
		msg := []byte("fallback dispatch verification payload across multiple blocks 0123456789")
		ad := []byte("associated-data")

		ct := aead.Seal(nil, nonce, msg, ad)
		pt, err := aead.Open(nil, nonce, ct, ad)
		if err != nil || !bytes.Equal(pt, msg) {
			t.Fatalf("keyLen=%d fallback open = (%q, %v)", keyLen, pt, err)
		}
	}
}
