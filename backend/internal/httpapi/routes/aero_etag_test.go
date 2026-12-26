package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAeroETagAndIfNoneMatch304(t *testing.T) {
	payload := []map[string]any{
		{"id": "srv-1", "name": "lobby-1", "joinable": true, "draining": false},
	}

	// First request returns 200 OK with ETag + Cache-Control headers and JSON body.
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, "/api/aero/v1/servers", nil)
	aeroJSONWithETag(rec1, req1, payload)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first status = %d, want 200", rec1.Code)
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected non-empty ETag header")
	}
	if rec1.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", rec1.Header().Get("Cache-Control"))
	}
	if rec1.Body.Len() == 0 {
		t.Fatal("expected JSON body on 200")
	}

	// Matching If-None-Match returns 304 Not Modified with empty body.
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/aero/v1/servers", nil)
	req2.Header.Set("If-None-Match", etag)
	aeroJSONWithETag(rec2, req2, payload)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("second status = %d, want 304", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Fatalf("expected empty body on 304, got %q", rec2.Body.String())
	}

	// Weak ETag and comma-separated list also match per RFC 9110.
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/api/aero/v1/servers", nil)
	req3.Header.Set("If-None-Match", `"other", W/`+etag)
	aeroJSONWithETag(rec3, req3, payload)
	if rec3.Code != http.StatusNotModified {
		t.Fatalf("weak list status = %d, want 304", rec3.Code)
	}

	// Wildcard * matches.
	if !ifNoneMatchMatches("*", etag) {
		t.Fatal("expected wildcard * to match")
	}
	if ifNoneMatchMatches(`"different"`, etag) {
		t.Fatal("expected mismatched ETag to return false")
	}

	// Mutated payload produces a different ETag and returns 200 OK.
	payload[0]["draining"] = true
	payload[0]["joinable"] = false
	rec4 := httptest.NewRecorder()
	req4 := httptest.NewRequest(http.MethodGet, "/api/aero/v1/servers", nil)
	req4.Header.Set("If-None-Match", etag)
	aeroJSONWithETag(rec4, req4, payload)
	if rec4.Code != http.StatusOK {
		t.Fatalf("mutated status = %d, want 200", rec4.Code)
	}
	if rec4.Header().Get("ETag") == etag {
		t.Fatal("expected ETag to change when payload changes")
	}
}
