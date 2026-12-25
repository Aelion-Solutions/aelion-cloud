package aegis

import (
	"bytes"
	"errors"
	"testing"
)

func TestNewInvalidKeyLengthsAndMetadata(t *testing.T) {
	t.Parallel()

	for _, n := range []int{0, 1, 15, 17, 24, 31, 33, 64} {
		if _, err := New(make([]byte, n)); err == nil {
			t.Fatalf("New(len=%d): expected error", n)
		}
	}

	a128, err := New(make([]byte, KeySize128L))
	if err != nil {
		t.Fatalf("New(128L): %v", err)
	}
	if a128.NonceSize() != NonceSize128L || a128.Overhead() != TagSize128L {
		t.Fatalf("128L metadata = (%d, %d)", a128.NonceSize(), a128.Overhead())
	}

	a256, err := New(make([]byte, KeySize256))
	if err != nil {
		t.Fatalf("New(256): %v", err)
	}
	if a256.NonceSize() != NonceSize256 || a256.Overhead() != TagSize256 {
		t.Fatalf("256 metadata = (%d, %d)", a256.NonceSize(), a256.Overhead())
	}
}

func assertPanics(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("%s: expected panic", name)
		}
	}()
	fn()
}

func TestAEADPanicsAndErrors(t *testing.T) {
	t.Parallel()

	for _, keySize := range []int{KeySize128L, KeySize256} {
		aead, err := New(make([]byte, keySize))
		if err != nil {
			t.Fatal(err)
		}
		validNonce := make([]byte, aead.NonceSize())
		badNonce := make([]byte, aead.NonceSize()-1)

		assertPanics(t, "Seal bad nonce", func() {
			aead.Seal(nil, badNonce, []byte("msg"), nil)
		})
		assertPanics(t, "Open bad nonce", func() {
			_, _ = aead.Open(nil, badNonce, make([]byte, aead.Overhead()), nil)
		})

		// Inexact overlap in Seal: out starts 1 byte after plaintext inside same backing array.
		buf := make([]byte, 64)
		assertPanics(t, "Seal inexact overlap", func() {
			aead.Seal(buf[1:1], validNonce, buf[:20], nil)
		})

		// Inexact overlap in Open.
		ct := aead.Seal(nil, validNonce, []byte("hello world overlap test"), nil)
		obuf := make([]byte, len(ct)+4)
		copy(obuf, ct)
		assertPanics(t, "Open inexact overlap", func() {
			_, _ = aead.Open(obuf[1:1], validNonce, obuf[:len(ct)], nil)
		})

		// Short ciphertext (< TagSize) returns errOpen.
		if _, err := aead.Open(nil, validNonce, make([]byte, aead.Overhead()-1), nil); !errors.Is(err, errOpen) {
			t.Fatalf("short ciphertext: got %v, want %v", err, errOpen)
		}

		// Failed Open clears destination buffer via memclr.
		badCT := append([]byte(nil), ct...)
		badCT[len(badCT)-1] ^= 0x01
		dst := make([]byte, 4, 4+len(badCT))
		copy(dst, []byte("PRE:"))
		fullCap := dst[:cap(dst)]
		for i := 4; i < len(fullCap); i++ {
			fullCap[i] = 0xAA
		}
		if _, err := aead.Open(dst, validNonce, badCT, nil); !errors.Is(err, errOpen) {
			t.Fatalf("tampered ciphertext: got %v, want %v", err, errOpen)
		}
		plainLen := len(badCT) - aead.Overhead()
		for i := 4; i < 4+plainLen; i++ {
			if fullCap[i] != 0 {
				t.Fatalf("expected memclr to zero output byte %d, got %x", i, fullCap[i])
			}
		}

		// Seal and Open with non-empty dst prefix (both sufficient capacity and realloc paths).
		prefix := []byte("hdr:")
		prealloc := make([]byte, len(prefix), len(prefix)+128)
		copy(prealloc, prefix)
		sealedWithCap := aead.Seal(prealloc, validNonce, []byte("payload"), []byte("ad"))
		if !bytes.HasPrefix(sealedWithCap, prefix) {
			t.Fatal("missing prefix on preallocated Seal")
		}
		openedWithCap, err := aead.Open(prealloc[:len(prefix)], validNonce, sealedWithCap[len(prefix):], []byte("ad"))
		if err != nil || string(openedWithCap) != "hdr:payload" {
			t.Fatalf("Open with prefix = (%q, %v)", openedWithCap, err)
		}

		// Exact-overlap (in-place) Seal and Open must succeed.
		inPlace := make([]byte, 0, len(ct)+16)
		inPlace = append(inPlace, []byte("in-place-data")...)
		sealedInPlace := aead.Seal(inPlace[:0], validNonce, inPlace, []byte("ad"))
		openedInPlace, err := aead.Open(sealedInPlace[:0], validNonce, sealedInPlace, []byte("ad"))
		if err != nil || string(openedInPlace) != "in-place-data" {
			t.Fatalf("in-place round trip = (%q, %v)", openedInPlace, err)
		}
	}
}

func TestSubtleHelpers(t *testing.T) {
	t.Parallel()

	buf := make([]byte, 32)
	if InexactOverlap(nil, buf) || InexactOverlap(buf, nil) {
		t.Fatal("empty slices must not have inexact overlap")
	}
	if InexactOverlap(buf[:16], buf[:8]) {
		t.Fatal("same start address is exact overlap, not inexact")
	}
	if InexactOverlap(buf[:8], buf[8:16]) {
		t.Fatal("disjoint sub-slices must not overlap")
	}
	if !InexactOverlap(buf[:10], buf[2:12]) {
		t.Fatal("offset slices should report inexact overlap")
	}
	if !InexactOverlap(buf[2:12], buf[:10]) {
		t.Fatal("reversed offset slices should report inexact overlap")
	}

	small := []byte("ab")
	head, tail := SliceForAppend(small, 10)
	if len(head) != 12 || len(tail) != 10 || string(head[:2]) != "ab" {
		t.Fatalf("SliceForAppend realloc: head=%d tail=%d", len(head), len(tail))
	}
	backed := make([]byte, 2, 16)
	copy(backed, "cd")
	head2, tail2 := SliceForAppend(backed, 5)
	if len(head2) != 7 || len(tail2) != 5 || &head2[0] != &backed[0] {
		t.Fatal("SliceForAppend should reuse capacity without allocating")
	}
}

func TestGenericPrimitivesMatchRFCVectors(t *testing.T) {
	t.Parallel()

	// RFC Appendix A.1 AES round vector.
	in := readUint128([]byte{
		0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07,
		0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f,
	})
	rk := readUint128([]byte{
		0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17,
		0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x1f,
	})
	wantRound := readUint128([]byte{
		0x7a, 0x7b, 0x4e, 0x56, 0x38, 0x78, 0x25, 0x46,
		0xa8, 0xc0, 0x47, 0x7a, 0x3b, 0x81, 0x3f, 0x43,
	})
	if got := aesRoundGeneric(in, rk); got != wantRound {
		t.Fatalf("aesRoundGeneric = %+x, want %+x", got, wantRound)
	}

	// Cross-check generic seal/open against New().Seal/Open across empty, partial,
	// exact-block, and multi-block lengths for both AEGIS-128L and AEGIS-256.
	lengths := []int{0, 1, 15, 16, 17, 31, 32, 33, 48, 64, 97}
	pattern := func(n int, seed byte) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(i*13 + int(seed))
		}
		return b
	}

	t.Run("AEGIS-128L generic matches AEAD", func(t *testing.T) {
		t.Parallel()
		var key [KeySize128L]byte
		var nonce [NonceSize128L]byte
		copy(key[:], pattern(KeySize128L, 1))
		copy(nonce[:], pattern(NonceSize128L, 2))
		aead, err := New(key[:])
		if err != nil {
			t.Fatal(err)
		}

		for _, msgLen := range lengths {
			for _, adLen := range []int{0, 7, 16, 32, 45} {
				msg := pattern(msgLen, 3)
				ad := pattern(adLen, 4)

				wantCT := aead.Seal(nil, nonce[:], msg, ad)
				gotCT := make([]byte, msgLen+TagSize128L)
				seal128LGeneric(&key, &nonce, gotCT, msg, ad)
				if !bytes.Equal(gotCT, wantCT) {
					t.Fatalf("128L generic seal mismatch msg=%d ad=%d", msgLen, adLen)
				}

				gotPT := make([]byte, msgLen)
				tag := gotCT[msgLen:]
				if !open128LGeneric(&key, &nonce, gotPT, gotCT[:msgLen], tag, ad) {
					t.Fatalf("128L generic open failed msg=%d ad=%d", msgLen, adLen)
				}
				if !bytes.Equal(gotPT, msg) {
					t.Fatalf("128L generic plaintext mismatch msg=%d ad=%d", msgLen, adLen)
				}

				badTag := append([]byte(nil), tag...)
				badTag[0] ^= 0x80
				if open128LGeneric(&key, &nonce, make([]byte, msgLen), gotCT[:msgLen], badTag, ad) {
					t.Fatalf("128L generic open accepted tampered tag msg=%d ad=%d", msgLen, adLen)
				}
			}
		}
	})

	t.Run("AEGIS-256 generic matches AEAD", func(t *testing.T) {
		t.Parallel()
		var key [KeySize256]byte
		var nonce [NonceSize256]byte
		copy(key[:], pattern(KeySize256, 5))
		copy(nonce[:], pattern(NonceSize256, 6))
		aead, err := New(key[:])
		if err != nil {
			t.Fatal(err)
		}

		for _, msgLen := range lengths {
			for _, adLen := range []int{0, 7, 16, 32, 45} {
				msg := pattern(msgLen, 7)
				ad := pattern(adLen, 8)

				wantCT := aead.Seal(nil, nonce[:], msg, ad)
				gotCT := make([]byte, msgLen+TagSize256)
				seal256Generic(&key, &nonce, gotCT, msg, ad)
				if !bytes.Equal(gotCT, wantCT) {
					t.Fatalf("256 generic seal mismatch msg=%d ad=%d", msgLen, adLen)
				}

				gotPT := make([]byte, msgLen)
				tag := gotCT[msgLen:]
				if !open256Generic(&key, &nonce, gotPT, gotCT[:msgLen], tag, ad) {
					t.Fatalf("256 generic open failed msg=%d ad=%d", msgLen, adLen)
				}
				if !bytes.Equal(gotPT, msg) {
					t.Fatalf("256 generic plaintext mismatch msg=%d ad=%d", msgLen, adLen)
				}

				badTag := append([]byte(nil), tag...)
				badTag[0] ^= 0x80
				if open256Generic(&key, &nonce, make([]byte, msgLen), gotCT[:msgLen], badTag, ad) {
					t.Fatalf("256 generic open accepted tampered tag msg=%d ad=%d", msgLen, adLen)
				}
			}
		}
	})
}
