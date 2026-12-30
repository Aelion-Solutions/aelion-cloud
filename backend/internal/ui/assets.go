package ui

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/compress"
)

// hashedAssetPrefix holds the files Next.js names after their content (or the
// build), so a browser never has to ask for them again.
const hashedAssetPrefix = "_next/static/"

// maxCachedAssets bounds the cache for UI_DIR on file systems that find one
// file under several spellings. An export has well under half as many files.
const maxCachedAssets = 8192

// asset holds what is worked out only once per file of the export. The plain
// file is not kept, because the embedded export is in memory already.
type asset struct {
	modTime     time.Time
	size        int64
	etag        string
	contentType string
	gzipped     []byte // nil when gzip does not help
	gzipETag    string
}

// loadAsset returns the prepared file, and prepares it again when a file in
// UI_DIR has changed.
func (h *Handler) loadAsset(name string, stat fs.FileInfo, f io.Reader) (*asset, error) {
	h.assetsMu.Lock()
	cached := h.assets[name]
	h.assetsMu.Unlock()
	if cached != nil && cached.size == stat.Size() && cached.modTime.Equal(stat.ModTime()) {
		return cached, nil
	}

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	a := newAsset(name, data)
	a.size, a.modTime = stat.Size(), stat.ModTime()

	h.assetsMu.Lock()
	defer h.assetsMu.Unlock()
	if h.assets == nil || len(h.assets) >= maxCachedAssets {
		h.assets = make(map[string]*asset)
	}
	h.assets[name] = a
	return a, nil
}

func newAsset(name string, data []byte) *asset {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:16])
	a := &asset{etag: `"` + hash + `"`, contentType: contentTypeOf(name, data)}
	if len(data) < compress.MinSize || !compressible(a.contentType) {
		return a
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(data); err != nil {
		return a
	}
	if err := gz.Close(); err != nil || buf.Len() >= len(data) {
		return a
	}
	a.gzipped = buf.Bytes()
	// Not "-gzip": Caddy and Apache use that suffix themselves and strip it from
	// If-None-Match, so the browser would never get a 304.
	a.gzipETag = `"` + hash + `-gz"`
	return a
}

// contentTypeOf picks the type the way http.ServeContent does, which cannot
// see through a compressed body.
func contentTypeOf(name string, data []byte) string {
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		return t
	}
	return http.DetectContentType(data)
}

func compressible(contentType string) bool {
	t, _, _ := strings.Cut(contentType, ";")
	t = strings.TrimSpace(t)
	if strings.HasPrefix(t, "text/") {
		return true
	}
	switch t {
	case "application/javascript", "application/json", "application/manifest+json",
		"application/wasm", "application/xml", "application/yaml", "image/svg+xml":
		return true
	}
	return false
}
