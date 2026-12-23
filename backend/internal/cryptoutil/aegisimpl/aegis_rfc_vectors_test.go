// Known-answer tests against the official test vectors from
// draft-irtf-cfrg-aegis-aead Appendix A.2 (AEGIS-128L) and A.3 (AEGIS-256).
// Sourced from github.com/ericlagergren/aegis's own aegis_test.go (same
// origin as the rest of this vendored package - see NOTICE), which in
// turn cites those appendix sections directly; cross-checked against
// jedisct1/rust-aegis's independent AEGIS-128L vector. These exist so this
// vendored copy is verified against the RFC itself, not just "it still
// behaves like it did before vendoring."
package aegis

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
)

func unhex(s string) []byte {
	p, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return p
}

func TestRFCVectors128L(t *testing.T) {
	for _, tc := range []struct {
		name           string
		key            []byte
		nonce          []byte
		additionalData []byte
		plaintext      []byte
		ciphertext     []byte // ciphertext || tag
		err            error
	}{
		{
			name:       "A.2.2",
			key:        unhex("00000000000000000000000000000000"),
			nonce:      unhex("00000000000000000000000000000000"),
			plaintext:  unhex("00000000000000000000000000000000"),
			ciphertext: unhex("41de9000a7b5e40e2d68bb64d99ebb19" + "f4d997cc9b94227ada4fe4165422b1c8"),
		},
		{
			name:       "A.2.3",
			key:        unhex("00000000000000000000000000000000"),
			nonce:      unhex("00000000000000000000000000000000"),
			ciphertext: unhex("83cc600dc4e3e7e62d4055826174f149"),
		},
		{
			name:           "A.2.4",
			key:            unhex("10010000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			plaintext:      unhex("000102030405060708090a0b0c0d0e0f" + "101112131415161718191a1b1c1d1e1f"),
			ciphertext:     unhex("79d94593d8c2119d7e8fd9b8fc77845c" + "5c077a05b2528b6ac54b563aed8efe84" + "cc6f3372f6aa1bb82388d695c3962d9a"),
		},
		{
			name:           "A.2.5",
			key:            unhex("10010000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			plaintext:      unhex("000102030405060708090a0b0c0d"),
			ciphertext:     unhex("79d94593d8c2119d7e8fd9b8fc77" + "5c04b3dba849b2701effbe32c7f0fab7"),
		},
		{
			name:           "A.2.6",
			key:            unhex("10010000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000"),
			additionalData: unhex("000102030405060708090a0b0c0d0e0f" + "101112131415161718191a1b1c1d1e1f" + "20212223242526272829"),
			plaintext:      unhex("101112131415161718191a1b1c1d1e1f" + "202122232425262728292a2b2c2d2e2f" + "3031323334353637"),
			ciphertext:     unhex("b31052ad1cca4e291abcf2df3502e6bd" + "b1bfd6db36798be3607b1f94d34478aa" + "7ede7f7a990fec10" + "7542a745733014f9474417b337399507"),
		},
		{
			name:           "A.2.7 tampered nonce/key swap",
			key:            unhex("10000200000000000000000000000000"),
			nonce:          unhex("10010000000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			ciphertext:     unhex("79d94593d8c2119d7e8fd9b8fc77" + "5c04b3dba849b2701effbe32c7f0fab7"),
			err:            errOpen,
		},
		{
			name:           "A.2.8 tampered ciphertext",
			key:            unhex("10010000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			ciphertext:     unhex("79d94593d8c2119d7e8fd9b8fc78" + "5c04b3dba849b2701effbe32c7f0fab7"),
			err:            errOpen,
		},
		{
			name:           "A.2.9 tampered AD",
			key:            unhex("10010000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000"),
			additionalData: unhex("0001020304050608"),
			ciphertext:     unhex("79d94593d8c2119d7e8fd9b8fc77" + "5c04b3dba849b2701effbe32c7f0fab7"),
			err:            errOpen,
		},
		{
			name:           "A.2.10 tampered tag",
			key:            unhex("10010000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			ciphertext:     unhex("79d94593d8c2119d7e8fd9b8fc77" + "6c04b3dba849b2701effbe32c7f0fab8"),
			err:            errOpen,
		},
		{
			// Independent cross-check from jedisct1/rust-aegis (the
			// reference AEGIS implementer), not the RFC appendix itself.
			name:           "jedisct1/rust-aegis",
			key:            []byte("YELLOW SUBMARINE"),
			nonce:          make([]byte, 16),
			additionalData: []byte("Comment numero un"),
			plaintext:      []byte("Ladies and Gentlemen of the class of '99: If I could offer you only one tip for the future, sunscreen would be it."),
			ciphertext: []byte{
				137, 147, 98, 134, 30, 108, 100, 90, 185, 139, 110, 255, 169,
				201, 98, 232, 138, 159, 166, 71, 169, 80, 96, 205, 2, 109, 22,
				101, 71, 138, 231, 79, 130, 148, 159, 175, 131, 148, 166, 200,
				180, 159, 139, 138, 80, 104, 188, 50, 89, 53, 204, 111, 12,
				212, 196, 143, 98, 25, 129, 118, 132, 115, 95, 13, 232, 167,
				13, 59, 19, 143, 58, 59, 42, 206, 238, 139, 2, 251, 194, 222,
				185, 59, 143, 116, 231, 175, 233, 67, 229, 11, 219, 127, 160,
				215, 89, 217, 109, 89, 76, 225, 102, 118, 69, 94, 252, 2, 69,
				205, 251, 65, 159, 177, 3, 101,
				16, 244, 133, 167, 76, 40, 56, 136, 6, 235, 61, 139, 252, 7,
				57, 150,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			aead, err := New(tc.key)
			if err != nil {
				t.Fatal(err)
			}
			if tc.err == nil {
				ciphertext := aead.Seal(nil, tc.nonce, tc.plaintext, tc.additionalData)
				if !bytes.Equal(ciphertext, tc.ciphertext) {
					t.Errorf("Seal: expected %x, got %x", tc.ciphertext, ciphertext)
				}
			}
			plaintext, err := aead.Open(nil, tc.nonce, tc.ciphertext, tc.additionalData)
			if !errors.Is(err, tc.err) {
				t.Fatalf("Open: expected err %v, got %v", tc.err, err)
			}
			if tc.err == nil && !bytes.Equal(plaintext, tc.plaintext) {
				t.Errorf("Open: expected %x, got %x", tc.plaintext, plaintext)
			}
		})
	}
}

func TestRFCVectors256(t *testing.T) {
	for _, tc := range []struct {
		name           string
		key            []byte
		nonce          []byte
		additionalData []byte
		plaintext      []byte
		ciphertext     []byte // ciphertext || tag
		err            error
	}{
		{
			name:       "A.3.2",
			key:        unhex("00000000000000000000000000000000" + "00000000000000000000000000000000"),
			nonce:      unhex("00000000000000000000000000000000" + "00000000000000000000000000000000"),
			plaintext:  unhex("00000000000000000000000000000000"),
			ciphertext: unhex("b98f03a947807713d75a4fff9fc277a6" + "478f3b50dc478ef7d5cf2d0f7cc13180"),
		},
		{
			name:       "A.3.3",
			key:        unhex("00000000000000000000000000000000" + "00000000000000000000000000000000"),
			nonce:      unhex("00000000000000000000000000000000" + "00000000000000000000000000000000"),
			ciphertext: unhex("f7a0878f68bd083e8065354071fc27c3"),
		},
		{
			name:           "A.3.4",
			key:            unhex("10010000000000000000000000000000" + "00000000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000" + "00000000000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			plaintext:      unhex("000102030405060708090a0b0c0d0e0f" + "101112131415161718191a1b1c1d1e1f"),
			ciphertext:     unhex("f373079ed84b2709faee373584585d60" + "accd191db310ef5d8b11833df9dec711" + "8d86f91ee606e9ff26a01b64ccbdd91d"),
		},
		{
			name:           "A.3.5",
			key:            unhex("10010000000000000000000000000000" + "00000000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000" + "00000000000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			plaintext:      unhex("000102030405060708090a0b0c0d"),
			ciphertext:     unhex("f373079ed84b2709faee37358458c60b9c2d33ceb058f96e6dd03c215652"),
		},
		{
			name:           "A.3.6",
			key:            unhex("10010000000000000000000000000000" + "00000000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000" + "00000000000000000000000000000000"),
			additionalData: unhex("000102030405060708090a0b0c0d0e0f" + "101112131415161718191a1b1c1d1e1f" + "20212223242526272829"),
			plaintext:      unhex("101112131415161718191a1b1c1d1e1f" + "202122232425262728292a2b2c2d2e2f" + "3031323334353637"),
			ciphertext:     unhex("57754a7d09963e7c787583a2e7b859bb" + "24fa1e04d49fd550b2511a358e3bca25" + "2a9b1b8b30cc4a67" + "ab8a7d53fd0e98d727accca94925e128"),
		},
		{
			name:           "A.3.7 tampered nonce/key swap",
			key:            unhex("10000200000000000000000000000000" + "00000000000000000000000000000000"),
			nonce:          unhex("10010000000000000000000000000000" + "00000000000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			ciphertext:     unhex("f373079ed84b2709faee37358458" + "c60b9c2d33ceb058f96e6dd03c215652"),
			err:            errOpen,
		},
		{
			name:           "A.3.8 tampered ciphertext",
			key:            unhex("10010000000000000000000000000000" + "00000000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000" + "00000000000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			ciphertext:     unhex("f373079ed84b2709faee37358459" + "c60b9c2d33ceb058f96e6dd03c215652"),
			err:            errOpen,
		},
		{
			name:           "A.3.9 tampered AD",
			key:            unhex("10010000000000000000000000000000" + "00000000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000" + "00000000000000000000000000000000"),
			additionalData: unhex("0001020304050608"),
			ciphertext:     unhex("f373079ed84b2709faee37358458" + "c60b9c2d33ceb058f96e6dd03c215652"),
			err:            errOpen,
		},
		{
			name:           "A.3.10 tampered tag",
			key:            unhex("10010000000000000000000000000000" + "00000000000000000000000000000000"),
			nonce:          unhex("10000200000000000000000000000000" + "00000000000000000000000000000000"),
			additionalData: unhex("0001020304050607"),
			ciphertext:     unhex("f373079ed84b2709faee37358458" + "d60b9c2d33ceb058f96e6dd03c215653"),
			err:            errOpen,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			aead, err := New(tc.key)
			if err != nil {
				t.Fatal(err)
			}
			if tc.err == nil {
				ciphertext := aead.Seal(nil, tc.nonce, tc.plaintext, tc.additionalData)
				if !bytes.Equal(ciphertext, tc.ciphertext) {
					t.Errorf("Seal: expected %x, got %x", tc.ciphertext, ciphertext)
				}
			}
			plaintext, err := aead.Open(nil, tc.nonce, tc.ciphertext, tc.additionalData)
			if !errors.Is(err, tc.err) {
				t.Fatalf("Open: expected err %v, got %v", tc.err, err)
			}
			if tc.err == nil && !bytes.Equal(plaintext, tc.plaintext) {
				t.Errorf("Open: expected %x, got %x", tc.plaintext, plaintext)
			}
		})
	}
}
