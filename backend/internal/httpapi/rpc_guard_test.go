package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRPCGuardMiddlewareLimitsAndBidiExemption(t *testing.T) {
	t.Run("rejects oversized unary RPC body pre-auth without invoking handler", func(t *testing.T) {
		called := false
		guard := newRPCGuardMiddleware(1024, 100, time.Minute)
		h := guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/rpc/aelion.cloud.v2.PanelService/SendConsoleCommand", bytes.NewReader(make([]byte, 2048)))
		req.RemoteAddr = "198.51.100.10:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("expected 413, got %d (%s)", rec.Code, rec.Body.String())
		}
		if called {
			t.Fatal("downstream RPC handler must not be called for oversized unary body")
		}
	})

	t.Run("allows bidirectional DaemonService Session stream without unary body cap", func(t *testing.T) {
		called := false
		guard := newRPCGuardMiddleware(1024, 100, time.Minute)
		h := guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/rpc/aelion.cloud.v2.DaemonService/Session", bytes.NewReader(make([]byte, 2048)))
		req.RemoteAddr = "198.51.100.11:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !called {
			t.Fatalf("expected bidi Session to pass guard, got status=%d called=%v", rec.Code, called)
		}
	})

	t.Run("enforces per-IP RPC rate limit", func(t *testing.T) {
		guard := newRPCGuardMiddleware(4096, 2, time.Minute)
		h := guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodPost, "/rpc/aelion.cloud.v2.PanelService/SendConsoleCommand", bytes.NewReader([]byte(`{}`)))
			req.RemoteAddr = "203.0.113.50:5000"
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("request %d: expected 200, got %d", i, rec.Code)
			}
		}

		req := httptest.NewRequest(http.MethodPost, "/rpc/aelion.cloud.v2.PanelService/SendConsoleCommand", bytes.NewReader([]byte(`{}`)))
		req.RemoteAddr = "203.0.113.50:5001"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("3rd request: expected 429, got %d", rec.Code)
		}
	})
}
