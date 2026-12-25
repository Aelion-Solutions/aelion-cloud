package users

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateAndStoreAvatarAcceptsPNG(t *testing.T) {
	dir := t.TempDir()
	prev, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })

	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00}
	name, err := ValidateAndStoreAvatar("image/png", "avatar.png", png)
	if err != nil {
		t.Fatalf("unexpected error: %+v", err)
	}
	if name == "" || filepath.Ext(name) != ".png" {
		t.Fatalf("bad filename %q", name)
	}
	if _, statErr := os.Stat(filepath.Join(AvatarsDir(), name)); statErr != nil {
		t.Fatalf("file not written: %v", statErr)
	}
}

func TestValidateAndStoreAvatarRejectsBadMIME(t *testing.T) {
	t.Parallel()
	_, err := ValidateAndStoreAvatar("application/pdf", "x.pdf", []byte("%PDF"))
	if err == nil || err.Code != "INVALID_FILE" {
		t.Fatalf("expected INVALID_FILE, got %+v", err)
	}
}

func TestValidateAndStoreAvatarRejectsTraversalName(t *testing.T) {
	t.Parallel()
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	_, err := ValidateAndStoreAvatar("image/png", "evil.php.png", png)
	if err == nil || err.Code != "INVALID_FILE" {
		t.Fatalf("expected INVALID_FILE for suspicious name, got %+v", err)
	}
}

func TestValidateAndStoreAvatarRejectsOversize(t *testing.T) {
	t.Parallel()
	buf := make([]byte, AvatarMaxBytes+1)
	copy(buf, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})
	_, err := ValidateAndStoreAvatar("image/png", "big.png", buf)
	if err == nil || err.Code != "FILE_TOO_LARGE" {
		t.Fatalf("expected FILE_TOO_LARGE, got %+v", err)
	}
}

func TestValidateAndStoreAvatarWebP12ByteHeader(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

	validWebP := []byte("RIFF\x10\x00\x00\x00WEBPVP8 \x00\x00")
	name, err := ValidateAndStoreAvatar("image/webp", "avatar.webp", validWebP)
	if err != nil {
		t.Fatalf("expected valid WebP accepted, got %+v", err)
	}
	if filepath.Ext(name) != ".webp" {
		t.Fatalf("expected .webp extension, got %q", name)
	}

	// Non-WebP RIFF containers (WAV, AVI) and truncated RIFF headers must be rejected.
	for label, payload := range map[string][]byte{
		"wav":       []byte("RIFF\x24\x00\x00\x00WAVEfmt "),
		"avi":       []byte("RIFF\x24\x00\x00\x00AVI LIST"),
		"truncated": []byte("RIFF\x00\x00\x00\x00WEB"),
	} {
		if _, err := ValidateAndStoreAvatar("image/webp", label+".webp", payload); err == nil || err.Code != "INVALID_FILE" {
			t.Fatalf("case %s: expected INVALID_FILE, got %+v", label, err)
		}
	}
}
