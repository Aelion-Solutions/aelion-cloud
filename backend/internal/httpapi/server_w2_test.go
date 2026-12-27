package httpapi

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/ui"
)

func TestRouterSecurityHeadersRequestIDAndErrorEnvelope(t *testing.T) {
	applog.InitTest()
	uiHandler, err := ui.New("")
	if err != nil {
		t.Fatal(err)
	}
	r := NewRouter(&Deps{
		Config: &config.Config{
			Server: config.Server{TrustProxy: false},
			CORS:   config.CORS{Origins: []string{"http://localhost:3000"}, Credentials: true},
		},
		UI: uiHandler,
		APIRoutes: []func(r chi.Router){
			func(api chi.Router) {
				api.Get("/ok", func(w http.ResponseWriter, _ *http.Request) {
					respond.Success(w, map[string]any{"ok": true})
				})
				api.Get("/bad", func(w http.ResponseWriter, _ *http.Request) {
					respond.BadRequest(w, "invalid input")
				})
				api.Get("/panic", func(http.ResponseWriter, *http.Request) {
					panic("unexpected crash")
				})
				api.Get("/abort", func(http.ResponseWriter, *http.Request) {
					panic(http.ErrAbortHandler)
				})
				api.Post("/echo", func(w http.ResponseWriter, req *http.Request) {
					_, readErr := io.ReadAll(req.Body)
					if readErr != nil {
						respond.Error(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "too large")
						return
					}
					respond.OK(w, "ok")
				})
			},
		},
	})

	t.Run("sets X-Request-Id header and injects requestId into JSON error envelopes", func(t *testing.T) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/bad", nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
		reqID := rec.Header().Get("X-Request-Id")
		if reqID == "" {
			t.Fatal("missing X-Request-Id response header")
		}
		var env struct {
			Success bool `json:"success"`
			Error   struct {
				Code      string `json:"code"`
				RequestID string `json:"requestId"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal error envelope: %v", err)
		}
		if env.Success || env.Error.Code != "BAD_REQUEST" || env.Error.RequestID != reqID {
			t.Fatalf("unexpected envelope: %+v want requestId=%q", env, reqID)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Frame-Options") != "DENY" {
			t.Fatalf("missing baseline security headers on /api response: %+v", rec.Header())
		}
		if rec.Header().Get("Strict-Transport-Security") != "" {
			t.Fatal("HSTS must not be set on plain HTTP")
		}
	})

	t.Run("API 404, 405, and panic return JSON error envelopes with requestId", func(t *testing.T) {
		rec404 := httptest.NewRecorder()
		r.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/api/does-not-exist", nil))
		if rec404.Code != http.StatusNotFound || !strings.Contains(rec404.Body.String(), `"NOT_FOUND"`) || !strings.Contains(rec404.Body.String(), `"requestId"`) {
			t.Fatalf("unexpected /api 404: code=%d body=%s", rec404.Code, rec404.Body.String())
		}

		rec405 := httptest.NewRecorder()
		r.ServeHTTP(rec405, httptest.NewRequest(http.MethodDelete, "/api/ok", nil))
		if rec405.Code != http.StatusMethodNotAllowed || !strings.Contains(rec405.Body.String(), `"METHOD_NOT_ALLOWED"`) {
			t.Fatalf("unexpected /api 405: code=%d body=%s", rec405.Code, rec405.Body.String())
		}

		recPanic := httptest.NewRecorder()
		r.ServeHTTP(recPanic, httptest.NewRequest(http.MethodGet, "/api/panic", nil))
		if recPanic.Code != http.StatusInternalServerError || !strings.Contains(recPanic.Body.String(), `"INTERNAL_ERROR"`) || !strings.Contains(recPanic.Body.String(), `"requestId"`) {
			t.Fatalf("unexpected /api panic: code=%d body=%s", recPanic.Code, recPanic.Body.String())
		}

		// http.ErrAbortHandler must be re-panicked per net/http contract.
		defer func() {
			if rvr := recover(); rvr != http.ErrAbortHandler {
				t.Fatalf("expected ErrAbortHandler re-panic, got %v", rvr)
			}
		}()
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/abort", nil))
	})

	t.Run("CORS preflight allows Idempotency-Key and X-Setup-Token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/api/ok", nil)
		req.Header.Set("Origin", "http://localhost:3000")
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		req.Header.Set("Access-Control-Request-Headers", "Idempotency-Key, X-Setup-Token")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		allowed := strings.ToLower(rec.Header().Get("Access-Control-Allow-Headers"))
		if !strings.Contains(allowed, "idempotency-key") || !strings.Contains(allowed, "x-setup-token") {
			t.Fatalf("missing required CORS AllowedHeaders: %q", allowed)
		}
	})

	t.Run("default API body cap rejects payloads larger than 4 MiB", func(t *testing.T) {
		oversized := bytes.Repeat([]byte("a"), int(defaultAPIBodyLimit)+1024)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/echo", bytes.NewReader(oversized)))
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("oversized JSON body status = %d, want 413", rec.Code)
		}
	})

	t.Run("HSTS emitted only on direct TLS when TrustProxy is false", func(t *testing.T) {
		spoofReq := httptest.NewRequest(http.MethodGet, "/api/ok", nil)
		spoofReq.Header.Set("X-Forwarded-Proto", "https")
		spoofRec := httptest.NewRecorder()
		r.ServeHTTP(spoofRec, spoofReq)
		if spoofRec.Header().Get("Strict-Transport-Security") != "" {
			t.Fatal("spoofed X-Forwarded-Proto must be stripped when TrustProxy=false")
		}

		tlsReq := httptest.NewRequest(http.MethodGet, "/api/ok", nil)
		tlsReq.TLS = &tls.ConnectionState{}
		tlsRec := httptest.NewRecorder()
		r.ServeHTTP(tlsRec, tlsReq)
		if tlsRec.Header().Get("Strict-Transport-Security") != ui.StrictTransportSecurityValue {
			t.Fatalf("direct TLS HSTS = %q", tlsRec.Header().Get("Strict-Transport-Security"))
		}
	})
}

func TestRouterTrustedProxySpoofPreventionAndLimits(t *testing.T) {
	applog.InitTest()
	cfg := &config.Config{
		Server: config.Server{
			TrustProxy:     true,
			TrustedProxies: []string{"127.0.0.1/32", "10.0.0.0/8"},
		},
		CORS: config.CORS{Origins: []string{"http://localhost:3000"}},
	}

	var gotAddr, gotProto string
	r := NewRouter(&Deps{
		Config: cfg,
		APIRoutes: []func(r chi.Router){
			func(api chi.Router) {
				api.Get("/whoami", func(w http.ResponseWriter, req *http.Request) {
					gotAddr = req.RemoteAddr
					gotProto = req.Header.Get("X-Forwarded-Proto")
					respond.OK(w, "ok")
				})
			},
		},
	})

	// Untrusted peer cannot spoof X-Forwarded-For or X-Forwarded-Proto.
	untrusted := httptest.NewRequest(http.MethodGet, "/api/whoami", nil)
	untrusted.RemoteAddr = "198.51.100.77:5555"
	untrusted.Header.Set("X-Forwarded-For", "203.0.113.1")
	untrusted.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, untrusted)
	if gotAddr != "198.51.100.77:5555" || gotProto != "" || rec.Header().Get("Strict-Transport-Security") != "" {
		t.Fatalf("untrusted peer bypassed proxy guard: addr=%q proto=%q hsts=%q", gotAddr, gotProto, rec.Header().Get("Strict-Transport-Security"))
	}

	// Trusted proxy peer extracts rightmost untrusted IP and allows HTTPS HSTS.
	trusted := httptest.NewRequest(http.MethodGet, "/api/whoami", nil)
	trusted.RemoteAddr = "10.0.0.5:44321"
	trusted.Header.Set("X-Forwarded-For", "198.51.100.9, 203.0.113.22, 10.0.0.2")
	trusted.Header.Set("X-Forwarded-Proto", "HTTPS, http")
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, trusted)
	if gotAddr != "203.0.113.22" || gotProto != "https" || rec2.Header().Get("Strict-Transport-Security") != ui.StrictTransportSecurityValue {
		t.Fatalf("trusted proxy resolution failed: addr=%q proto=%q hsts=%q", gotAddr, gotProto, rec2.Header().Get("Strict-Transport-Security"))
	}

	// Invalid X-Forwarded-Proto from trusted proxy is stripped cleanly; X-Real-IP fallback works.
	realIPReq := httptest.NewRequest(http.MethodGet, "/api/whoami", nil)
	realIPReq.RemoteAddr = "127.0.0.1:44321"
	realIPReq.Header.Set("X-Real-IP", "203.0.113.99")
	realIPReq.Header.Set("X-Forwarded-Proto", "javascript")
	rec3 := httptest.NewRecorder()
	r.ServeHTTP(rec3, realIPReq)
	if gotAddr != "203.0.113.99" || gotProto != "" {
		t.Fatalf("X-Real-IP / invalid proto handling failed: addr=%q proto=%q", gotAddr, gotProto)
	}
}

func TestBodyLimitAndLongTransferPathMatchers(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   int64
	}{
		{http.MethodPost, "/api/servers/s1/files", serverUploadBodyLimit},
		{http.MethodPost, "/api/servers/s1/files/extract-zip", serverUploadBodyLimit},
		{http.MethodPost, "/api/templates/t1/files", templateUploadBodyLimit},
		{http.MethodPost, "/api/templates/t1/files/extract-zip", templateUploadBodyLimit},
		{http.MethodPost, "/api/backup/restore", backupRestoreBodyLimit},
		{http.MethodPost, "/api/users/me/avatar", contentEditBodyLimit},
		{http.MethodPut, "/api/servers/s1/files/content", contentEditBodyLimit},
		{http.MethodPost, "/api/servers", defaultAPIBodyLimit},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if got := bodyLimitForAPIRequest(req); got != tc.want {
			t.Errorf("bodyLimitForAPIRequest(%s %s) = %d, want %d", tc.method, tc.path, got, tc.want)
		}
	}

	longPaths := []string{
		"/api/daemon/templates/t1/archive",
		"/api/backup/full",
		"/api/servers/s1/files/download",
		"/api/servers/s1/backups/snap1/restore",
		"/api/servers/s1/change-version",
		"/api/templates/t1/files/extract-zip",
	}
	for _, p := range longPaths {
		if !isLongTransferPath(p) {
			t.Errorf("expected %q to be treated as long transfer path", p)
		}
	}
	if isLongTransferPath("/api/servers") || isLongTransferPath("/api/health") {
		t.Error("standard API endpoints must retain 120s timeout")
	}

	// Non-JSON or success responses pass through enrichErrorEnvelopeWithRequestID unchanged.
	if got := string(enrichErrorEnvelopeWithRequestID([]byte(`{"success":true}`), "req-1")); got != `{"success":true}` {
		t.Fatalf("success payload was mutated: %q", got)
	}
	if got := string(enrichErrorEnvelopeWithRequestID([]byte(`not-json`), "req-1")); got != `not-json` {
		t.Fatalf("non-JSON payload was mutated: %q", got)
	}
	if got := string(enrichErrorEnvelopeWithRequestID([]byte(`{"success":false,"error":"plain"}`), "req-1")); got != `{"success":false,"error":"plain"}` {
		t.Fatalf("non-object error payload was mutated: %q", got)
	}
}

func TestRouterEdgeCasesFlushOversizedAndNonAPIPanic(t *testing.T) {
	applog.InitTest()
	r := NewRouter(&Deps{
		Config: &config.Config{
			Server: config.Server{
				TrustProxy:     true,
				TrustedProxies: []string{"not-a-valid-cidr"},
			},
			CORS: config.CORS{Origins: []string{"http://localhost:3000"}},
		},
		Mounts: map[string]http.Handler{
			"/boom": http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				panic("non-api crash")
			}),
			"/partial": http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
				panic("after-header crash")
			}),
		},
		APIRoutes: []func(r chi.Router){
			func(api chi.Router) {
				api.Get("/flush-err", func(w http.ResponseWriter, _ *http.Request) {
					respond.BadRequest(w, "flushed")
					if f, ok := w.(http.Flusher); ok {
						f.Flush()
					}
					if uw, ok := w.(interface{ Unwrap() http.ResponseWriter }); ok && uw.Unwrap() == nil {
						t.Error("Unwrap returned nil")
					}
				})
				api.Get("/huge-err", func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write(bytes.Repeat([]byte("x"), maxErrorEnvelopeWrapBytes+100))
				})
				api.Get("/servers/s1/files/download", func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/octet-stream")
					_, _ = w.Write([]byte("raw"))
				})
			},
		},
	})

	// Non-API panic returns plain 500.
	recNonAPI := httptest.NewRecorder()
	r.ServeHTTP(recNonAPI, httptest.NewRequest(http.MethodGet, "/boom", nil))
	if recNonAPI.Code != http.StatusInternalServerError {
		t.Fatalf("non-api panic code = %d, want 500", recNonAPI.Code)
	}

	// Panic after header already sent preserves original status.
	recPartial := httptest.NewRecorder()
	r.ServeHTTP(recPartial, httptest.NewRequest(http.MethodGet, "/partial", nil))
	if recPartial.Code != http.StatusAccepted {
		t.Fatalf("partial panic code = %d, want 202", recPartial.Code)
	}

	// Flushing an error envelope still injects requestId cleanly.
	recFlush := httptest.NewRecorder()
	r.ServeHTTP(recFlush, httptest.NewRequest(http.MethodGet, "/api/flush-err", nil))
	if recFlush.Code != http.StatusBadRequest || !strings.Contains(recFlush.Body.String(), `"requestId"`) {
		t.Fatalf("flushed error mismatch: code=%d body=%s", recFlush.Code, recFlush.Body.String())
	}

	// Oversized JSON error bypasses capture buffer cleanly without truncating.
	recHuge := httptest.NewRecorder()
	r.ServeHTTP(recHuge, httptest.NewRequest(http.MethodGet, "/api/huge-err", nil))
	if recHuge.Code != http.StatusBadRequest || recHuge.Body.Len() != maxErrorEnvelopeWrapBytes+100 {
		t.Fatalf("oversized error mismatch: code=%d len=%d", recHuge.Code, recHuge.Body.Len())
	}

	// Long-transfer route bypasses 120s timeout wrapper cleanly.
	recLong := httptest.NewRecorder()
	r.ServeHTTP(recLong, httptest.NewRequest(http.MethodGet, "/api/servers/s1/files/download", nil))
	if recLong.Code != http.StatusOK || recLong.Body.String() != "raw" {
		t.Fatalf("long transfer mismatch: code=%d body=%q", recLong.Code, recLong.Body.String())
	}
}

func TestRouterCORSHardeningAndDefaultLoopbackTrustProxy(t *testing.T) {
	applog.InitTest()

	t.Run("empty CORS origins with Credentials=true never emits wildcard or credentials for arbitrary/null origins", func(t *testing.T) {
		r := NewRouter(&Deps{
			Config: &config.Config{
				CORS: config.CORS{Origins: nil, Credentials: true},
			},
			APIRoutes: []func(r chi.Router){
				func(api chi.Router) {
					api.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
						respond.OK(w, "ok")
					})
				},
			},
		})
		for _, origin := range []string{"https://evil.example", "null"} {
			for _, method := range []string{http.MethodGet, http.MethodOptions} {
				req := httptest.NewRequest(method, "/api/health", nil)
				req.Header.Set("Origin", origin)
				if method == http.MethodOptions {
					req.Header.Set("Access-Control-Request-Method", http.MethodGet)
				}
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
					t.Fatalf("%s Origin=%q unexpectedly emitted ACAO=%q", method, origin, got)
				}
				if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
					t.Fatalf("%s Origin=%q unexpectedly emitted ACAC=%q", method, origin, got)
				}
			}
		}
	})

	t.Run("wildcard CORS origin stripped when Credentials=true; explicit origin reflected only when matched", func(t *testing.T) {
		r := NewRouter(&Deps{
			Config: &config.Config{
				CORS: config.CORS{Origins: []string{"*", "https://panel.example.com"}, Credentials: true},
			},
			APIRoutes: []func(r chi.Router){
				func(api chi.Router) {
					api.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
						respond.OK(w, "ok")
					})
				},
			},
		})

		reqAllowed := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		reqAllowed.Header.Set("Origin", "https://panel.example.com")
		recAllowed := httptest.NewRecorder()
		r.ServeHTTP(recAllowed, reqAllowed)
		if got := recAllowed.Header().Get("Access-Control-Allow-Origin"); got != "https://panel.example.com" {
			t.Fatalf("allowed origin ACAO = %q, want https://panel.example.com", got)
		}
		if got := recAllowed.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
			t.Fatalf("allowed origin ACAC = %q, want true", got)
		}

		reqEvil := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		reqEvil.Header.Set("Origin", "https://evil.example")
		recEvil := httptest.NewRecorder()
		r.ServeHTTP(recEvil, reqEvil)
		if got := recEvil.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("unlisted origin ACAO = %q, want empty", got)
		}
	})

	t.Run("TRUST_PROXY=true with empty TRUSTED_PROXIES rejects non-loopback spoofed headers and trusts loopback", func(t *testing.T) {
		var gotAddr, gotProto string
		r := NewRouter(&Deps{
			Config: &config.Config{
				Server: config.Server{TrustProxy: true, TrustedProxies: nil},
				CORS:   config.CORS{Origins: []string{"https://panel.example.com"}, Credentials: true},
			},
			APIRoutes: []func(r chi.Router){
				func(api chi.Router) {
					api.Get("/whoami", func(w http.ResponseWriter, req *http.Request) {
						gotAddr = req.RemoteAddr
						gotProto = req.Header.Get("X-Forwarded-Proto")
						respond.OK(w, "ok")
					})
				},
			},
		})

		// Non-loopback peer cannot spoof forwarding headers.
		spoof := httptest.NewRequest(http.MethodGet, "/api/whoami", nil)
		spoof.RemoteAddr = "198.51.100.77:5555"
		spoof.Header.Set("X-Forwarded-For", "203.0.113.5")
		spoof.Header.Set("X-Forwarded-Proto", "https")
		recSpoof := httptest.NewRecorder()
		r.ServeHTTP(recSpoof, spoof)
		if gotAddr != "198.51.100.77:5555" || gotProto != "" || recSpoof.Header().Get("Strict-Transport-Security") != "" {
			t.Fatalf("non-loopback peer bypassed default loopback proxy guard: addr=%q proto=%q hsts=%q",
				gotAddr, gotProto, recSpoof.Header().Get("Strict-Transport-Security"))
		}

		// Loopback IPv4 & IPv6 peers are trusted by default.
		for _, peer := range []string{"127.0.0.1:44321", "[::1]:44321"} {
			okReq := httptest.NewRequest(http.MethodGet, "/api/whoami", nil)
			okReq.RemoteAddr = peer
			okReq.Header.Set("X-Forwarded-For", "203.0.113.88")
			okReq.Header.Set("X-Forwarded-Proto", "https")
			recOK := httptest.NewRecorder()
			r.ServeHTTP(recOK, okReq)
			if gotAddr != "203.0.113.88" || gotProto != "https" || recOK.Header().Get("Strict-Transport-Security") != ui.StrictTransportSecurityValue {
				t.Fatalf("loopback peer %s failed default trust: addr=%q proto=%q hsts=%q",
					peer, gotAddr, gotProto, recOK.Header().Get("Strict-Transport-Security"))
			}
		}
	})
}
