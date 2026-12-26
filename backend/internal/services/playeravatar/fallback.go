package playeravatar

import (
	"image"
	"image/color"
)

// IsAlexUUID implements Mojang's official UUID parity XOR rule for default
// player skins: (uuid.hashCode() & 1) != 0 selects the slim Alex model, while
// even parity selects the classic Steve model.
//
// In java.util.UUID:
//
//	long hilo = mostSigBits ^ leastSigBits;
//	int hashCode = ((int)(hilo >> 32)) ^ (int) hilo;
//
// For big-endian 16-byte UUID representation, the least-significant bits of the
// four 32-bit words live in bytes 3, 7, 11, and 15.
func IsAlexUUID(raw [16]byte) bool {
	return ((raw[3] ^ raw[7] ^ raw[11] ^ raw[15]) & 1) != 0
}

// rgb constructs an opaque NRGBA color.
func rgb(r, g, b uint8) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: 255}
}

var (
	steveFace8x8 = buildSteveFace8x8()
	alexFace8x8  = buildAlexFace8x8()
)

// fallbackFace8x8 returns the deterministic embedded 8x8 Steve or Alex face.
// Callers must treat the returned image as read-only.
func fallbackFace8x8(raw [16]byte) *image.NRGBA {
	if IsAlexUUID(raw) {
		return alexFace8x8
	}
	return steveFace8x8
}

// buildSteveFace8x8 constructs the classic 8x8 Minecraft Steve face.
func buildSteveFace8x8() *image.NRGBA {
	h1 := rgb(0x2F, 0x1F, 0x10) // dark hair
	h2 := rgb(0x3B, 0x26, 0x14) // mid hair
	h3 := rgb(0x25, 0x17, 0x0B) // deep hair
	s1 := rgb(0xBC, 0x8F, 0x6E) // base skin
	s2 := rgb(0xC6, 0x97, 0x74) // light skin
	s3 := rgb(0xAE, 0x80, 0x60) // shaded skin
	ew := rgb(0xFF, 0xFF, 0xFF) // eye sclera
	ep := rgb(0x49, 0x3D, 0x8E) // eye iris (indigo)
	ns := rgb(0x96, 0x67, 0x4C) // nose
	bd := rgb(0x46, 0x2C, 0x1A) // beard
	mt := rgb(0x7B, 0x4E, 0x38) // mouth

	grid := [8][8]color.NRGBA{
		{h1, h2, h1, h3, h2, h1, h2, h1},
		{h2, h1, h2, h1, h1, h2, h1, h3},
		{h1, s2, s1, s2, s2, s1, s2, h1},
		{s1, s2, s1, s1, s2, s1, s1, s3},
		{s1, ew, ep, s1, s1, ep, ew, s1},
		{s3, s1, s1, ns, ns, s1, s1, s3},
		{s3, s1, bd, mt, mt, bd, s1, s3},
		{s3, s3, bd, bd, bd, bd, s3, s3},
	}
	return gridToNRGBA(grid)
}

// buildAlexFace8x8 constructs the classic 8x8 Minecraft Alex face.
func buildAlexFace8x8() *image.NRGBA {
	h1 := rgb(0xCF, 0x70, 0x2B) // ginger hair
	h2 := rgb(0xBC, 0x5E, 0x1E) // shaded ginger
	h3 := rgb(0xDF, 0x83, 0x3A) // highlight ginger
	s1 := rgb(0xF3, 0xC6, 0xA2) // fair skin
	s2 := rgb(0xF8, 0xD2, 0xB2) // light skin
	s3 := rgb(0xE4, 0xB3, 0x8D) // shaded skin
	ew := rgb(0xFF, 0xFF, 0xFF) // eye sclera
	ep := rgb(0x4B, 0x7A, 0x31) // emerald iris
	mt := rgb(0xD2, 0x88, 0x73) // mouth

	grid := [8][8]color.NRGBA{
		{h1, h3, h1, h2, h1, h3, h2, h1},
		{h2, h1, h3, h1, h2, h1, h1, h2},
		{h1, h2, s2, s1, s2, s1, h2, h1},
		{h2, s1, s2, s1, s1, s2, s1, h2},
		{s1, ew, ep, s1, s1, ep, ew, s1},
		{s3, s1, s1, s2, s2, s1, s1, s3},
		{s3, s1, s1, mt, mt, s1, s1, s3},
		{s3, s3, s1, s1, s1, s1, s3, s3},
	}
	return gridToNRGBA(grid)
}

func gridToNRGBA(grid [8][8]color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, grid[y][x])
		}
	}
	return img
}
