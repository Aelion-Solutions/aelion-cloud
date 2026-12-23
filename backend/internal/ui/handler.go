// Package ui serves the embedded (or on-disk) Next.js static export.
package ui

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
)

const dummyID = "__dynamic__"

// Handler serves the panel dashboard after /api, /rpc, and /uploads.
type Handler struct {
	root fs.FS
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
	setSecurityHeaders(w)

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

	var reader io.ReadSeeker
	if rs, ok := f.(io.ReadSeeker); ok {
		reader = rs
	} else {
		data, err := io.ReadAll(f)
		if err != nil {
			return false
		}
		reader = bytes.NewReader(data)
	}
	http.ServeContent(w, r, path.Base(name), stat.ModTime(), reader)
	return true
}

func setSecurityHeaders(w http.ResponseWriter) {
	header := w.Header()
	header.Set("X-Frame-Options", "DENY")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-XSS-Protection", "1; mode=block")
	header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
	header.Set("X-Robots-Tag", "noindex, nofollow, noarchive, nosnippet")
}
