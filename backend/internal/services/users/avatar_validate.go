package users

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

const AvatarMaxBytes = 2 * 1024 * 1024 // 2MB

var avatarMimeToExt = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

var avatarSignatures = map[string][][]byte{
	"image/jpeg": {{0xFF, 0xD8, 0xFF}},
	"image/png":  {{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}},
	"image/gif":  {{0x47, 0x49, 0x46, 0x38, 0x37, 0x61}, {0x47, 0x49, 0x46, 0x38, 0x39, 0x61}},
}

var suspiciousUploadName = regexp.MustCompile(`(?i)\.(php|js|html|htm|asp|aspx|jsp|cgi|exe|sh|bat|cmd|ps1)$`)

var suspiciousContent = []*regexp.Regexp{
	regexp.MustCompile(`(?i)<script`),
	regexp.MustCompile(`(?i)javascript:`),
	regexp.MustCompile(`(?i)<\?php`),
	regexp.MustCompile(`<%`),
	regexp.MustCompile(`(?i)eval\(`),
	regexp.MustCompile(`(?i)exec\(`),
	regexp.MustCompile(`(?i)system\(`),
}

var webpMagicRIFF = []byte("RIFF")
var webpMagicWEBP = []byte("WEBP")

func verifyAvatarSignature(buf []byte, mimeType string) bool {
	if mimeType == "image/webp" {
		return len(buf) >= 12 && bytes.Equal(buf[0:4], webpMagicRIFF) && bytes.Equal(buf[8:12], webpMagicWEBP)
	}
	for _, sig := range avatarSignatures[mimeType] {
		if len(buf) >= len(sig) && bytes.Equal(buf[:len(sig)], sig) {
			return true
		}
	}
	return false
}

// ValidateAndStoreAvatar validates upload bytes and writes a random-named file
// under AvatarsDir. Returns the stored filename (not URL).
func ValidateAndStoreAvatar(mimeType, originalName string, buf []byte) (filename string, svcErr *common.ServiceError) {
	if len(buf) == 0 {
		return "", common.Err("No image file provided", "NO_FILE")
	}
	if len(buf) > AvatarMaxBytes {
		return "", common.Err("Image must be smaller than 2MB", "FILE_TOO_LARGE")
	}

	ext, allowed := avatarMimeToExt[mimeType]
	if !allowed {
		return "", common.Err("Invalid file type. Only JPEG, PNG, GIF, and WebP images are allowed.", "INVALID_FILE")
	}

	nameExt := strings.ToLower(filepath.Ext(originalName))
	baseName := strings.TrimSuffix(filepath.Base(originalName), nameExt)
	if strings.Contains(baseName, ".") || suspiciousUploadName.MatchString(originalName) {
		return "", common.Err("Invalid filename. Please rename your file and try again.", "INVALID_FILE")
	}

	if !verifyAvatarSignature(buf, mimeType) {
		return "", common.Err("File content does not match file type. Upload rejected.", "INVALID_FILE")
	}
	head := buf
	if len(head) > 1024 {
		head = head[:1024]
	}
	for _, pattern := range suspiciousContent {
		if pattern.Match(head) {
			return "", common.Err("File contains suspicious content. Upload rejected.", "INVALID_FILE")
		}
	}

	nameBuf := make([]byte, 32)
	_, _ = rand.Read(nameBuf)
	filename = hex.EncodeToString(nameBuf) + ext

	dir := AvatarsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", common.Err("Failed to upload avatar", "UPLOAD_ERROR")
	}
	if err := os.WriteFile(filepath.Join(dir, filename), buf, 0o644); err != nil {
		return "", common.Err("Failed to upload avatar", "UPLOAD_ERROR")
	}
	return filename, nil
}
