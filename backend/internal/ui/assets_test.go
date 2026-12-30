package ui

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func getAsset(h http.Handler, path string, headers map[string]string) *http.Response {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec.Result()
}

func TestHandlerCachingAndCompression(t *testing.T) {
	dir := t.TempDir()
	script := strings.Repeat("console.log('panel');\n", 500)
	page := "<html>" + strings.Repeat("<p>page</p>", 500) + "</html>"
	font := strings.Repeat("font", 1000)
	writeFile(t, filepath.Join(dir, "_next", "static", "chunks", "abc.js"), script)
	writeFile(t, filepath.Join(dir, "_next", "static", "media", "a.woff2"), font)
	writeFile(t, filepath.Join(dir, "index.html"), page)
	h, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	gzipHeader := map[string]string{"Accept-Encoding": "gzip, br"}

	t.Run("hashed files are compressed and kept by the browser", func(t *testing.T) {
		res := getAsset(h, "/_next/static/chunks/abc.js", gzipHeader)
		raw, _ := io.ReadAll(res.Body)
		if got := res.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Fatalf("Cache-Control %q", got)
		}
		if res.Header.Get("Content-Encoding") != "gzip" || res.Header.Get("Vary") != "Accept-Encoding" ||
			res.Header.Get("Content-Length") != strconv.Itoa(len(raw)) || !strings.Contains(res.Header.Get("Content-Type"), "javascript") {
			t.Fatalf("headers %v", res.Header)
		}
		gz, err := gzip.NewReader(strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(gz); err != nil || string(got) != script {
			t.Fatalf("body does not survive the round trip (err %v)", err)
		}
	})

	t.Run("pages are checked on every visit", func(t *testing.T) {
		for name, headers := range map[string]map[string]string{"gzip": gzipHeader, "plain": {}} {
			first := getAsset(h, "/", headers)
			etag := first.Header.Get("ETag")
			if first.Header.Get("Cache-Control") != "no-cache" || etag == "" {
				t.Fatalf("%s: headers %v", name, first.Header)
			}
			if strings.HasSuffix(etag, `-gzip"`) {
				t.Fatalf("%s: reverse proxies strip the suffix of %s", name, etag)
			}
			again := map[string]string{"If-None-Match": etag}
			for k, v := range headers {
				again[k] = v
			}
			res := getAsset(h, "/", again)
			if left, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusNotModified || len(left) != 0 {
				t.Fatalf("%s: status %d, %d bytes", name, res.StatusCode, len(left))
			}
		}
	})

	t.Run("plain clients, ranges and fonts are not compressed", func(t *testing.T) {
		res := getAsset(h, "/", nil)
		if got, _ := io.ReadAll(res.Body); res.Header.Get("Content-Encoding") != "" || string(got) != page {
			t.Fatalf("plain: headers %v", res.Header)
		}
		res = getAsset(h, "/_next/static/chunks/abc.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-6"})
		if got, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusPartialContent || string(got) != "console" {
			t.Fatalf("range: status %d, body %q", res.StatusCode, got)
		}
		res = getAsset(h, "/_next/static/media/a.woff2", gzipHeader)
		if got, _ := io.ReadAll(res.Body); res.Header.Get("Content-Encoding") != "" || string(got) != font {
			t.Fatalf("font: headers %v", res.Header)
		}
	})

	t.Run("a precondition for writes is ignored", func(t *testing.T) {
		res := getAsset(h, "/", map[string]string{"Accept-Encoding": "gzip", "If-Match": `"other"`})
		if got, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK || res.Header.Get("Content-Length") != strconv.Itoa(len(got)) {
			t.Fatalf("status %d, headers %v, %d bytes", res.StatusCode, res.Header, len(got))
		}
	})

	t.Run("a missing file is not cached", func(t *testing.T) {
		res := getAsset(h, "/_next/static/chunks/old.js", gzipHeader)
		if res.StatusCode != http.StatusNotFound || res.Header.Get("Cache-Control") != "" {
			t.Fatalf("status %d, headers %v", res.StatusCode, res.Header)
		}
	})

	t.Run("a changed file is served fresh", func(t *testing.T) {
		old := getAsset(h, "/", nil).Header.Get("ETag")
		changed := strings.Replace(page, "page", "PAGE", 1)
		name := filepath.Join(dir, "index.html")
		writeFile(t, name, changed)
		if err := os.Chtimes(name, time.Now(), time.Now().Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		res := getAsset(h, "/", map[string]string{"If-None-Match": old})
		if got, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK || string(got) != changed {
			t.Fatalf("status %d", res.StatusCode)
		}
	})
}
