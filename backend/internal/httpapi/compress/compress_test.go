package compress

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAcceptsGzip(t *testing.T) {
	for header, want := range map[string]bool{
		"":                       false,
		"gzip":                   true,
		"br, GZIP;q=0.5":         true,
		"gzip;q=0":               false,
		"gzip; q=0.0, *":         false,
		"*":                      true,
		"*;q=0":                  false,
		"deflate, br":            false,
		"identity;q=1, gzip;q=x": false,
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			r.Header.Set("Accept-Encoding", header)
		}
		if got := AcceptsGzip(r); got != want {
			t.Errorf("%q: got %v, want %v", header, got, want)
		}
	}
}

func serve(t *testing.T, r *http.Request, h http.HandlerFunc) *http.Response {
	t.Helper()
	rec := httptest.NewRecorder()
	JSON(func(r *http.Request) bool { return r.URL.Path == "/secret" })(h).ServeHTTP(rec, r)
	return rec.Result()
}

func gzipRequest(method, path string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	r.Header.Set("Accept-Encoding", "gzip")
	return r
}

func body(contentType, content string, status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		half := len(content) * 3 / 4
		_, _ = io.WriteString(w, content[:half])
		_, _ = io.WriteString(w, content[half:])
	}
}

func TestJSONCompressesLargeAnswers(t *testing.T) {
	content := `{"data":"` + strings.Repeat("server ", 2000) + `"}`
	for range 3 { // the writers are reused
		res := serve(t, gzipRequest(http.MethodGet, "/servers"), body("application/json; charset=utf-8", content, http.StatusAccepted))
		if res.StatusCode != http.StatusAccepted || res.Header.Get("Content-Encoding") != "gzip" || res.Header.Get("Vary") != "Accept-Encoding" {
			t.Fatalf("status %d, headers %v", res.StatusCode, res.Header)
		}
		gz, err := gzip.NewReader(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(gz)
		if err != nil || string(got) != content {
			t.Fatalf("body does not survive the round trip (err %v, %d bytes)", err, len(got))
		}
	}
}

func TestJSONLeavesTheRestAlone(t *testing.T) {
	large := strings.Repeat("x", 4*MinSize)
	plain := httptest.NewRequest(http.MethodGet, "/", nil)
	ranged := gzipRequest(http.MethodGet, "/")
	ranged.Header.Set("Range", "bytes=0-10")
	cases := []struct {
		name    string
		req     *http.Request
		typ     string
		content string
	}{
		{"client without gzip", plain, "application/json", large},
		{"range request", ranged, "application/json", large},
		{"small answer", gzipRequest(http.MethodGet, "/"), "application/json", `{"ok":true}`},
		{"download", gzipRequest(http.MethodGet, "/"), "application/octet-stream", large},
		{"skipped path", gzipRequest(http.MethodGet, "/secret"), "application/json", large},
	}
	for _, tc := range cases {
		res := serve(t, tc.req, body(tc.typ, tc.content, http.StatusOK))
		got, _ := io.ReadAll(res.Body)
		if res.Header.Get("Content-Encoding") != "" || string(got) != tc.content {
			t.Errorf("%s: headers %v, %d bytes", tc.name, res.Header, len(got))
		}
	}
}

func TestJSONKeepsAnswersWithoutBody(t *testing.T) {
	for _, status := range []int{http.StatusNoContent, http.StatusNotModified} {
		res := serve(t, gzipRequest(http.MethodGet, "/"), func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("ETag", `"v1"`)
			w.WriteHeader(status)
		})
		got, _ := io.ReadAll(res.Body)
		if res.StatusCode != status || len(got) != 0 || res.Header.Get("Content-Encoding") != "" || res.Header.Get("ETag") != `"v1"` {
			t.Errorf("status %d, %d bytes, headers %v", res.StatusCode, len(got), res.Header)
		}
	}
}

// A handler that panics after setting a status must leave the answer to the
// recovery middleware further out.
func TestJSONSendsNothingForAPanic(t *testing.T) {
	rec := httptest.NewRecorder()
	func() {
		defer func() {
			_ = recover()
			http.Error(rec, "failed", http.StatusInternalServerError)
		}()
		JSON(nil)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			panic("boom")
		})).ServeHTTP(rec, gzipRequest(http.MethodGet, "/"))
	}()
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestJSONFinishesTheBodyBeforeAPanic(t *testing.T) {
	content := strings.Repeat("x", 4*MinSize)
	rec := httptest.NewRecorder()
	func() {
		defer func() { _ = recover() }()
		JSON(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body("application/json", content, http.StatusOK)(w, r)
			panic("boom")
		})).ServeHTTP(rec, gzipRequest(http.MethodGet, "/"))
	}()
	gz, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(gz); err != nil || string(got) != content {
		t.Fatalf("%d bytes, err %v", len(got), err)
	}
}
