// Known-answer tests for the AES round function (RFC Appendix A.1) and the
// AEGIS-128L/256 state Update function (Appendix A.2.1/A.3.1), exercised
// through the update128L/update256/aesRound dispatchers (aegis_asm.go on
// amd64/arm64, aegis_noasm.go elsewhere) rather than the *Generic variants
// aegis_rfc_vectors_test.go exercises indirectly via Seal/Open. That also
// means these run the actual AES-NI/NEON assembly path when available,
// checking it against the RFC - not just the generic fallback. Sourced from
// github.com/ericlagergren/aegis's aes_test.go/aegis_test.go (see NOTICE).
package aegis

import "testing"

func TestRFCAESRound(t *testing.T) {
	for _, tc := range []struct {
		in  [16]byte
		rk  [16]byte
		out [16]byte
	}{
		{
			in: [16]byte{
				0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07,
				0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f,
			},
			rk: [16]byte{
				0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17,
				0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x1f,
			},
			out: [16]byte{
				0x7a, 0x7b, 0x4e, 0x56, 0x38, 0x78, 0x25, 0x46,
				0xa8, 0xc0, 0x47, 0x7a, 0x3b, 0x81, 0x3f, 0x43,
			},
		},
	} {
		var out [16]byte
		aesRound(&out, &tc.in, &tc.rk)
		if out != tc.out {
			t.Fatalf("expected %0.16x, got %0.16x", tc.out, out)
		}
	}
}

func TestRFCUpdate128L(t *testing.T) {
	for _, tc := range []struct {
		before state128L
		m      [32]byte
		after  state128L
	}{
		{
			before: state128L{
				uint128{0x9b7e60b24cc873ea, 0x894ecc07911049a3},
				uint128{0x330be08f35300faa, 0x2ebf9a7b0d274658},
				uint128{0x7bbd5bd2b049f7b9, 0xb515cf26fbe7756c},
				uint128{0xc35a00f55ea86c38, 0x86ec5e928f87db18},
				uint128{0x9ebccafce87cab44, 0x6396c4334592c91f},
				uint128{0x58d83e31f256371e, 0x60fc6bb257114601},
				uint128{0x1639b56ea322c885, 0x68a176585bc915de},
				uint128{0x640818ffb57dc0fb, 0xc2e72ae93457e39a},
			},
			m: [32]byte{
				0x03, 0x3e, 0x69, 0x75, 0xb9, 0x48, 0x16, 0x87, 0x9e, 0x42,
				0x91, 0x76, 0x50, 0x95, 0x5a, 0xa0, 0x03, 0x3e, 0x69, 0x75,
				0xb9, 0x48, 0x16, 0x87, 0x9e, 0x42, 0x91, 0x76, 0x50, 0x95,
				0x5a, 0xa0,
			},
			after: state128L{
				uint128{0x596ab773e4433ca0, 0x127c73f60536769d},
				uint128{0x790394041a3d26ab, 0x697bde865014652d},
				uint128{0x38cf49e4b65248ac, 0xd533041b64dd0611},
				uint128{0x16d8e58748f437bf, 0xff1797f780337cee},
				uint128{0x69761320f7dd738b, 0x281cc9f335ac2f5a},
				uint128{0xa21746bb193a569e, 0x331e1aa985d0d729},
				uint128{0x09d714e6fcf9177a, 0x8ed1cde7e3d259a6},
				uint128{0x61279ba73167f0ab, 0x76f0a11bf203bdff},
			},
		},
	} {
		s := tc.before
		update128L(&s, &tc.m)
		if s != tc.after {
			t.Errorf("expected %#x, got %#x", tc.after, s)
		}
	}
}

func TestRFCUpdate256(t *testing.T) {
	for _, tc := range []struct {
		before state256
		m      [16]byte
		after  state256
	}{
		{
			before: state256{
				uint128{0x1fa1207ed76c86f2, 0xc4bb40e8b395b43e},
				uint128{0xb44c375e6c1e1978, 0xdb64bcd12e9e332f},
				uint128{0x0dab84bfa9f02264, 0x32ff630f233d4e5b},
				uint128{0xd7ef65c9b93e8ee6, 0x0c75161407b066e7},
				uint128{0xa760bb3da073fbd9, 0x2bdc24734b1f56fb},
				uint128{0xa828a18d6a964497, 0xac6e7e53c5f55c73},
			},
			m: [16]byte{0xb1, 0x65, 0x61, 0x7e, 0xd0, 0x4a, 0xb7, 0x38, 0xaf, 0xb2, 0x61, 0x2c, 0x6d, 0x18, 0xa1, 0xec},
			after: state256{
				uint128{0xe6bc643bae82dfa3, 0xd991b1b323839dcd},
				uint128{0x648578232ba0f2f0, 0xa3677f617dc052c3},
				uint128{0xea788e0e572044a4, 0x6059212dd007a789},
				uint128{0x2f1498ae19b80da1, 0x3fba698f088a8590},
				uint128{0xa54c2ee95e8c2a2c, 0x3dae2ec743ae6b86},
				uint128{0xa3240fceb68e32d5, 0xd114df1b5363ab67},
			},
		},
	} {
		s := tc.before
		update256(&s, &tc.m)
		if s != tc.after {
			t.Errorf("expected %#x, got %#x", tc.after, s)
		}
	}
}
