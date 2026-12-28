// security.go ports backend/services/templates/security.ts: filename
// sanitization, path safety, extension allow-lists and manifest checksum.
package templates

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	templateLocksMu sync.Mutex
	templateLocks   = map[string]*sync.RWMutex{}
)

func lockTemplate(templateID string) *sync.RWMutex {
	templateLocksMu.Lock()
	defer templateLocksMu.Unlock()
	mu, ok := templateLocks[templateID]
	if !ok {
		mu = &sync.RWMutex{}
		templateLocks[templateID] = mu
	}
	return mu
}

// StorageDir is resolved at service construction (data/templates under cwd).
var StorageDir string

// HiddenTemplateEntries are excluded from scans and listings.
var HiddenTemplateEntries = map[string]struct{}{
	".manifest.json": {},
	".upload-tmp":    {},
	".archives":      {},
}

// AllowedExtensions mirrors ALLOWED_EXTENSIONS from security.ts.
var AllowedExtensions = map[string]struct{}{
	".jar": {}, ".yml": {}, ".yaml": {}, ".json": {}, ".properties": {}, ".txt": {},
	".sh": {}, ".bat": {}, ".conf": {}, ".cfg": {}, ".toml": {}, ".xml": {},
	".png": {}, ".jpg": {}, ".jpeg": {}, ".gif": {}, ".ico": {}, ".zip": {},
	".mca": {}, ".mcr": {}, ".dat": {}, ".dat_old": {}, ".nbt": {}, ".lock": {},
	".mcmeta": {}, ".mcfunction": {},
}

// EditableExtensions mirrors EDITABLE_EXTENSIONS from security.ts.
var EditableExtensions = map[string]struct{}{
	".yml": {}, ".yaml": {}, ".json": {}, ".properties": {}, ".xml": {}, ".toml": {},
	".ini": {}, ".conf": {}, ".cfg": {}, ".sh": {}, ".bat": {}, ".cmd": {}, ".txt": {}, ".md": {},
}

const (
	MaxFileSize         = 500 * 1024 * 1024
	MaxFilesPerUpload   = 500
	MaxTemplateSize     = 5 * 1024 * 1024 * 1024
	MaxEditableFileSize = 1024 * 1024
	maxFilenameLength   = 255
	maxPathDepth        = 10
)

var dangerousFilenamePatterns = []*regexp.Regexp{
	regexp.MustCompile(`\.\.`),
	regexp.MustCompile(`^\.+$`),
	regexp.MustCompile(`[\x00-\x1f]`),
	regexp.MustCompile(`[<>:"|?*]`),
	regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`),
}

// FileMeta is a single template file entry stored in templates.files JSONB.
type FileMeta struct {
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	Checksum    string `json:"checksum"`
	UploadedAt  string `json:"uploadedAt"`
	IsDirectory bool   `json:"isDirectory"`
}

// ComputeManifestChecksum computes a deterministic, path-aware SHA-256 digest
// over template files and directories so renames and folder creation invalidate
// cached archives and trigger daemon resyncs.
func ComputeManifestChecksum(files []FileMeta) string {
	entries := make([]string, 0, len(files))
	for _, f := range files {
		normPath := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(f.Path)), "./")
		if f.IsDirectory {
			if normPath != "" {
				entries = append(entries, "d:"+normPath)
			}
			continue
		}
		entries = append(entries, "f:"+normPath+":"+f.Checksum)
	}
	sort.Strings(entries)
	sum := sha256.Sum256([]byte(strings.Join(entries, "\n")))
	return hex.EncodeToString(sum[:])
}

// SanitizeFilename ports sanitizeFilename.
func SanitizeFilename(filename string) string {
	sanitized := strings.ReplaceAll(filename, "\x00", "")
	sanitized = strings.TrimSpace(sanitized)
	sanitized = strings.ReplaceAll(sanitized, "\\", "/")
	sanitized = strings.Trim(sanitized, "/.")
	for strings.Contains(sanitized, "//") {
		sanitized = strings.ReplaceAll(sanitized, "//", "/")
	}
	for strings.Contains(sanitized, "..") && sanitized != ".." {
		sanitized = strings.ReplaceAll(sanitized, "..", ".")
	}
	if len(sanitized) > maxFilenameLength {
		ext := filepath.Ext(sanitized)
		maxBase := maxFilenameLength - len(ext)
		if maxBase < 0 {
			return sanitized[:maxFilenameLength]
		}
		base := strings.TrimSuffix(filepath.Base(sanitized), ext)
		if len(base) > maxBase {
			base = base[:maxBase]
		}
		sanitized = base + ext
	}
	return sanitized
}

// IsFilenameValid ports isFilenameValid.
func IsFilenameValid(filename string) bool {
	for _, p := range dangerousFilenamePatterns {
		if p.MatchString(filename) {
			return false
		}
	}
	segments := strings.Split(filename, "/")
	if len(segments) > maxPathDepth {
		return false
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext != "" {
		if _, ok := AllowedExtensions[ext]; !ok {
			return false
		}
	}
	return true
}

// IsHiddenTemplatePath reports whether any path segment targets internal
// template storage metadata (.manifest.json, .archives, .upload-tmp, or
// .extract-staging-*).
func IsHiddenTemplatePath(relativePath string) bool {
	trimmed := strings.TrimSpace(relativePath)
	if trimmed == "" {
		return false
	}
	norm := filepath.ToSlash(filepath.Clean(strings.ReplaceAll(trimmed, "\\", "/")))
	for _, seg := range strings.Split(norm, "/") {
		if seg == "" || seg == "." {
			continue
		}
		if _, hidden := HiddenTemplateEntries[seg]; hidden {
			return true
		}
		if strings.HasPrefix(seg, ".extract-staging-") {
			return true
		}
	}
	return false
}

// IsPathSafe ports isPathSafe.
func IsPathSafe(templateID, relativePath string) bool {
	if templateID == "" || strings.Contains(templateID, "..") || strings.ContainsAny(templateID, `/\`+"\x00") || filepath.Base(templateID) != templateID {
		return false
	}
	storageRoot := filepath.Clean(StorageDir)
	templateDir := filepath.Clean(filepath.Join(storageRoot, filepath.Base(templateID)))
	if !strings.HasPrefix(templateDir, storageRoot+string(filepath.Separator)) {
		return false
	}
	fullPath := filepath.Clean(filepath.Join(templateDir, relativePath))
	return strings.HasPrefix(fullPath, templateDir+string(filepath.Separator)) || fullPath == templateDir
}

// IsPathSafeDescendant verifies that relativePath resolves strictly inside
// templateID's directory (never the template root "." itself) and does not
// target hidden internal storage entries (.manifest.json, .archives, .upload-tmp).
func IsPathSafeDescendant(templateID, relativePath string) bool {
	if !IsPathSafe(templateID, relativePath) || IsHiddenTemplatePath(relativePath) {
		return false
	}
	storageRoot := filepath.Clean(StorageDir)
	templateDir := filepath.Clean(filepath.Join(storageRoot, filepath.Base(templateID)))
	fullPath := filepath.Clean(filepath.Join(templateDir, relativePath))
	return fullPath != templateDir && strings.HasPrefix(fullPath, templateDir+string(filepath.Separator))
}

// IsRelativeUploadPathValid validates each segment of an upload path.
func IsRelativeUploadPathValid(relativePath string) bool {
	if relativePath == "" {
		return false
	}
	segments := strings.Split(relativePath, "/")
	filtered := make([]string, 0, len(segments))
	for _, s := range segments {
		if s != "" {
			filtered = append(filtered, s)
		}
	}
	if len(filtered) == 0 || len(filtered) > maxPathDepth {
		return false
	}
	for _, segment := range filtered {
		if !IsFilenameValid(segment) {
			return false
		}
	}
	return true
}
