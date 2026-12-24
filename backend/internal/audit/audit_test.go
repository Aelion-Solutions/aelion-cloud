package audit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
)

func TestLoggerNilQueriesAndHelpers(t *testing.T) {
	applog.InitTest()
	l := New(&store.Store{})
	l.Log(Entry{Action: "test", Resource: "system"})

	var nilLogger *Logger
	nilLogger.Log(Entry{Action: "noop"})

	req := httptest.NewRequest(http.MethodPost, "/api/test", nil)
	req.RemoteAddr = "127.0.0.1:43210"
	l.FromRequest(req, "", "anon", "test", "system", "", nil)
	l.FromRequest(req, "u1", "admin", "test", "system", "r1", map[string]any{"k": "v"})

	if got := ClientIP(req); got != "127.0.0.1" {
		t.Fatalf("ClientIP = %q, want 127.0.0.1", got)
	}
	reqNoPort := httptest.NewRequest(http.MethodGet, "/", nil)
	reqNoPort.RemoteAddr = "127.0.0.1"
	if got := ClientIP(reqNoPort); got != "127.0.0.1" {
		t.Fatalf("ClientIP(no port) = %q", got)
	}
	if nilIfEmpty("") != nil || *nilIfEmpty("x") != "x" {
		t.Fatal("nilIfEmpty mismatch")
	}
}
