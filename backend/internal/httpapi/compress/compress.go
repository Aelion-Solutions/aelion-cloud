// Package compress gzips panel responses for clients that accept it.
package compress

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// MinSize is the smallest body worth compressing; below it gzip saves nothing.
const MinSize = 1024

var writers = sync.Pool{New: func() any {
	gz, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed)
	return gz
}}

// AcceptsGzip reports whether the Accept-Encoding header of r allows gzip.
func AcceptsGzip(r *http.Request) bool {
	wildcard := false
	for _, part := range strings.Split(strings.Join(r.Header.Values("Accept-Encoding"), ","), ",") {
		coding, params, _ := strings.Cut(part, ";")
		allowed := true
		if key, value, ok := strings.Cut(params, "="); ok && strings.EqualFold(strings.TrimSpace(key), "q") {
			q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			allowed = err == nil && q > 0
		}
		switch strings.ToLower(strings.TrimSpace(coding)) {
		case "gzip":
			return allowed
		case "*":
			wildcard = allowed
		}
	}
	return wildcard
}

// JSON gzips JSON responses of at least MinSize bytes. The first write decides,
// so everything else (downloads, small answers, errors) passes through as is.
// skip opts out single requests.
func JSON(skip func(*http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead || (skip != nil && skip(r)) {
				next.ServeHTTP(w, r)
				return
			}
			jw := &jsonWriter{ResponseWriter: w, accepts: AcceptsGzip(r) && r.Header.Get("Range") == ""}
			defer jw.closeGzip() // also after a panic, so that what was written stays readable
			next.ServeHTTP(jw, r)
			jw.sendStatus()
		})
	}
}

type jsonWriter struct {
	http.ResponseWriter
	accepts bool
	status  int
	started bool
	gz      *gzip.Writer
}

// WriteHeader holds the status back until the first write shows whether the
// body is compressed, because the headers depend on it.
func (w *jsonWriter) WriteHeader(code int) {
	if w.started || w.status != 0 {
		return
	}
	if code >= 100 && code < 200 {
		w.ResponseWriter.WriteHeader(code)
		return
	}
	w.status = code
}

func (w *jsonWriter) Write(p []byte) (int, error) {
	if !w.started {
		w.start(p)
	}
	if w.gz != nil {
		return w.gz.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *jsonWriter) start(first []byte) {
	w.started = true
	if w.status == 0 {
		w.status = http.StatusOK
	}
	h := w.Header()
	contentType, _, _ := strings.Cut(h.Get("Content-Type"), ";")
	if strings.EqualFold(strings.TrimSpace(contentType), "application/json") && h.Get("Content-Encoding") == "" {
		h.Add("Vary", "Accept-Encoding")
		if w.accepts && len(first) >= MinSize {
			h.Set("Content-Encoding", "gzip")
			h.Del("Content-Length")
			w.gz = writers.Get().(*gzip.Writer)
			w.gz.Reset(w.ResponseWriter)
		}
	}
	w.ResponseWriter.WriteHeader(w.status)
}

func (w *jsonWriter) Flush() {
	if !w.started {
		w.start(nil)
	}
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *jsonWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// sendStatus sends the status of an answer without a body.
func (w *jsonWriter) sendStatus() {
	if !w.started && w.status != 0 {
		w.started = true
		w.ResponseWriter.WriteHeader(w.status)
	}
}

func (w *jsonWriter) closeGzip() {
	if w.gz != nil {
		_ = w.gz.Close()
		w.gz.Reset(nil)
		writers.Put(w.gz)
		w.gz = nil
	}
}
