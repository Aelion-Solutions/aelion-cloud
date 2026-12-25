package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestW3AdminClientEdgeAndErrorBranches(t *testing.T) {
	var nilCtx context.Context
	bg := context.Background()

	// Invalid bind errors on GetStatus, GetHealth, CheckHealth, RequestShutdown (exercising nil-ctx fallback).
	t.Setenv("AELION_ADMIN_BIND", "bad-bind")
	if _, err := GetStatus(nilCtx); err == nil {
		t.Fatal("expected GetStatus bind error")
	}
	if _, _, err := GetHealth(nilCtx); err == nil {
		t.Fatal("expected GetHealth bind error")
	}
	if err := CheckHealth(nilCtx); err == nil {
		t.Fatal("expected CheckHealth bind error")
	}
	if err := RequestShutdown(nilCtx); err == nil {
		t.Fatal("expected RequestShutdown bind error")
	}

	// Non-OK status / bad JSON responses from mock HTTP server.
	mode := "500"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch mode {
		case "500":
			http.Error(w, "boom", http.StatusInternalServerError)
		case "badjson":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{invalid"))
		}
	}))
	defer ts.Close()
	addr := strings.TrimPrefix(ts.URL, "http://")
	t.Setenv("AELION_ADMIN_BIND", "tcp:"+addr)

	if _, err := GetStatus(bg); err == nil {
		t.Fatal("expected GetStatus HTTP 500 error")
	}
	if err := RequestShutdown(bg); err == nil {
		t.Fatal("expected RequestShutdown HTTP 500 error")
	}
	if _, _, err := GetHealth(bg); err == nil {
		t.Fatal("expected GetHealth decode error on non-JSON 500")
	}

	mode = "badjson"
	if _, err := GetStatus(bg); err == nil {
		t.Fatal("expected GetStatus JSON decode error")
	}
	if _, _, err := GetHealth(bg); err == nil {
		t.Fatal("expected GetHealth JSON decode error")
	}

	// Dial error on closed port.
	ts.Close()
	if _, err := GetStatus(bg); err == nil {
		t.Fatal("expected GetStatus dial error")
	}
	if _, _, err := GetHealth(bg); err == nil {
		t.Fatal("expected GetHealth dial error")
	}
	if err := RequestShutdown(bg); err == nil {
		t.Fatal("expected RequestShutdown dial error")
	}
}
