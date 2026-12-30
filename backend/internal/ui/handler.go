// Package ui serves the embedded (or on-disk) Next.js static export.
package ui

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/compress"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
)

const dummyID = "__dynamic__"

// ContentSecurityPolicy is the embedded Next.js dashboard CSP. It allows
// Next.js static-export inline hydration scripts/styles, Shiki WebAssembly,
// Monaco editor assets/workers, Connect-RPC/WebSocket connections, data-URI
// 2FA QR codes, and HTTPS branding assets while blocking framing, object
// plugins, and base-URI/form-action hijacking. It intentionally omits
// upgrade-insecure-requests so plain-HTTP LAN/staging deployments keep working.
const ContentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' blob:; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https:; " +
	"font-src 'self' data:; " +
	"connect-src 'self' ws: wss:; " +
	"worker-src 'self' blob:; " +
	"frame-ancestors 'none'; " +
	"base-uri 'self'; " +
	"form-action 'self'; " +
	"object-src 'none'"

// StrictTransportSecurityValue is emitted only when requests arrive over HTTPS.
const StrictTransportSecurityValue = "max-age=31536000; includeSubDomains"

// Handler serves the panel dashboard after /api, /rpc, and /uploads.
type Handler struct {
	root       fs.FS
	trustProxy bool

	assetsMu sync.Mutex
	assets   map[string]*asset
}

// SetTrustProxy configures whether X-Forwarded-Proto is trusted for HSTS.
func (h *Handler) SetTrustProxy(enabled bool) {
	if h != nil {
		h.trustProxy = enabled
	}
}

// New returns a UI handler. When dir is non-empty, files are served from that
// directory instead of the embedded export.
func New(dir string) (*Handler, error) {
	var root fs.FS
	if strings.TrimSpace(dir) != "" {
		root = os.DirFS(dir)
	} else {
		sub, err := fs.Sub(Dist, "dist")
		if err != nil {
			return nil, err
		}
		root = sub
	}
	return &Handler{
		root: root,
	}, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w, r, h.trustProxy)

	p := path.Clean("/" + r.URL.Path)
	if p != "/" && strings.HasSuffix(r.URL.Path, "/") && !strings.HasSuffix(p, "/") {
		p += "/"
	}

	if isReservedAPIPath(p) {
		respond.NotFound(w, "Endpoint")
		return
	}

	if loc := nodeAliasRedirect(p); loc != "" {
		http.Redirect(w, r, loc, http.StatusFound)
		return
	}

	if h.serveExisting(w, r, p) {
		return
	}

	if rewritten := nextExportRSCName(strings.TrimPrefix(p, "/")); rewritten != "" && h.serveNamed(w, r, rewritten) {
		return
	}

	if h.serveDynamicRSC(w, r, p) {
		return
	}

	if shell := dynamicShell(p); shell != "" && h.serveNamed(w, r, shell) {
		return
	}

	if isHTMLNavigation(r, p) && h.serveNamed(w, r, "index.html") {
		return
	}

	http.NotFound(w, r)
}

func isReservedAPIPath(p string) bool {
	return p == "/api" || strings.HasPrefix(p, "/api/") ||
		p == "/rpc" || strings.HasPrefix(p, "/rpc/")
}

func nodeAliasRedirect(p string) string {
	trimmed := strings.TrimSuffix(p, "/")
	rest, ok := strings.CutPrefix(trimmed, "/node/")
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return ""
	}
	return "/nodes/" + rest
}

func dynamicShell(p string) string {
	trimmed := strings.TrimSuffix(p, "/")
	for _, prefix := range []string{"/servers/", "/nodes/"} {
		rest, ok := strings.CutPrefix(trimmed, prefix)
		if !ok || rest == "" || strings.Contains(rest, "/") || rest == dummyID {
			continue
		}
		return strings.TrimPrefix(prefix, "/") + dummyID + "/index.html"
	}
	return ""
}

// dynamicRSCPath maps Next.js 16 static-export RSC prefetch & tab-switch URLs
// under dynamic routes (/servers/<id>/__next.*.txt, /servers/<id>/index.txt,
// /nodes/<id>/__next.*.txt, /nodes/<id>/index.txt) onto the __dynamic__ shell.
func dynamicRSCPath(p string) string {
	trimmed := strings.TrimSuffix(p, "/")
	for _, prefix := range []string{"/servers/", "/nodes/"} {
		rest, ok := strings.CutPrefix(trimmed, prefix)
		if !ok || rest == "" {
			continue
		}
		id, sub, hasSlash := strings.Cut(rest, "/")
		if !hasSlash || id == "" || id == dummyID || sub == "" || strings.Contains(sub, "/") {
			continue
		}
		if sub != "index.txt" && (!strings.HasPrefix(sub, "__next.") || !strings.HasSuffix(sub, ".txt")) {
			continue
		}
		return strings.TrimPrefix(prefix, "/") + dummyID + "/" + sub
	}
	return ""
}

func (h *Handler) serveDynamicRSC(w http.ResponseWriter, r *http.Request, p string) bool {
	candidate := dynamicRSCPath(p)
	if candidate == "" {
		return false
	}
	if h.serveNamed(w, r, candidate) {
		return true
	}
	if rewritten := nextExportRSCName(candidate); rewritten != "" {
		return h.serveNamed(w, r, rewritten)
	}
	return false
}

// nextExportRSCName maps Next.js 16 static-export prefetch URLs onto the nested
// files the exporter actually writes (vercel/next.js#85374).
//
//	users/__next.!KGRhc2hib2FyZCk.users.__PAGE__.txt
//	→ users/__next.!KGRhc2hib2FyZCk/users/__PAGE__.txt
func nextExportRSCName(name string) string {
	base := path.Base(name)
	if !strings.HasPrefix(base, "__next.") || !strings.HasSuffix(base, ".txt") {
		return ""
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(base, "__next."), ".txt")
	if !strings.Contains(inner, ".") {
		return ""
	}
	return path.Join(path.Dir(name), "__next."+strings.ReplaceAll(inner, ".", "/")+".txt")
}

func isHTMLNavigation(r *http.Request, p string) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	ext := path.Ext(strings.TrimSuffix(p, "/"))
	return ext == "" || ext == ".html"
}

func (h *Handler) serveExisting(w http.ResponseWriter, r *http.Request, p string) bool {
	name := strings.TrimPrefix(p, "/")
	if name == "" || strings.HasSuffix(p, "/") {
		if h.serveNamed(w, r, path.Join(name, "index.html")) {
			return true
		}
	}
	if name != "" && h.serveNamed(w, r, name) {
		return true
	}
	if name != "" && !strings.HasSuffix(name, ".html") {
		return h.serveNamed(w, r, name+"/index.html")
	}
	return false
}

func (h *Handler) serveNamed(w http.ResponseWriter, r *http.Request, name string) bool {
	name = path.Clean(strings.TrimPrefix(name, "/"))
	if name == "." || name == ".." || strings.HasPrefix(name, "../") {
		return false
	}
	f, err := h.root.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		return false
	}

	reader, ok := f.(io.ReadSeeker)
	if !ok {
		data, err := io.ReadAll(f)
		if err != nil {
			return false
		}
		reader = bytes.NewReader(data)
	}
	a, err := h.loadAsset(name, stat, reader)
	if err != nil {
		return false
	}
	header := w.Header()
	if strings.HasPrefix(name, hashedAssetPrefix) {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		header.Set("Cache-Control", "no-cache")
	}
	etag := a.etag
	if a.gzipped != nil {
		header.Add("Vary", "Accept-Encoding")
		if r.Header.Get("Range") == "" && compress.AcceptsGzip(r) {
			reader, etag = bytes.NewReader(a.gzipped), a.gzipETag
			header.Set("Content-Type", a.contentType)
			header.Set("Content-Encoding", "gzip")
			header.Set("Content-Length", strconv.Itoa(len(a.gzipped)))
		}
	}
	header.Set("ETag", etag)
	// Only meant for writes; a 412 would announce a length without a body.
	r.Header.Del("If-Match")
	r.Header.Del("If-Unmodified-Since")
	http.ServeContent(w, r, path.Base(name), stat.ModTime(), reader)
	return true
}

func isHTTPSRequest(r *http.Request, trustProxy bool) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if !trustProxy {
		return false
	}
	proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])
	return strings.EqualFold(proto, "https")
}

func setSecurityHeaders(w http.ResponseWriter, r *http.Request, trustProxy bool) {
	header := w.Header()
	header.Set("Content-Security-Policy", ContentSecurityPolicy)
	header.Set("X-Frame-Options", "DENY")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-XSS-Protection", "1; mode=block")
	header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
	header.Set("X-Robots-Tag", "noindex, nofollow, noarchive, nosnippet")
	if isHTTPSRequest(r, trustProxy) {
		header.Set("Strict-Transport-Security", StrictTransportSecurityValue)
	}
}
