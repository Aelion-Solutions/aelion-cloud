package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/ui"
)

func testRouterConfig() *config.Config {
	return &config.Config{
		CORS: config.CORS{Origins: []string{"http://localhost:3000"}},
	}
}

func TestNotFoundJSONWithoutUI(t *testing.T) {
	applog.InitTest()
	r := NewRouter(&Deps{Config: testRouterConfig()})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) {
		t.Fatalf("expected JSON 404, got %q", rec.Body.String())
	}
}

func TestUIServesRoot(t *testing.T) {
	applog.InitTest()
	uiHandler, err := ui.New("")
	if err != nil {
		t.Fatal(err)
	}
	r := NewRouter(&Deps{Config: testRouterConfig(), UI: uiHandler})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestUIDoesNotStealAPI(t *testing.T) {
	applog.InitTest()
	uiHandler, err := ui.New("")
	if err != nil {
		t.Fatal(err)
	}
	r := NewRouter(&Deps{Config: testRouterConfig(), UI: uiHandler})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/missing-endpoint", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"success":false`) {
		t.Fatalf("expected JSON 404, got %q", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Panel UI is not built") {
		t.Fatal("UI HTML stolen /api 404")
	}
}

func TestUIDoesNotStealDisabledMetricsEndpoint(t *testing.T) {
	applog.InitTest()
	uiHandler, err := ui.New("")
	if err != nil {
		t.Fatal(err)
	}
	r := NewRouter(&Deps{Config: testRouterConfig(), UI: uiHandler})
	for _, path := range []string{"/metrics", "/metrics/extra"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `"success":false`) {
			t.Fatalf("%s expected JSON 404, got %q", path, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "Panel UI is not built") {
			t.Fatalf("UI HTML stole %s 404", path)
		}
	}

	// When Prometheus is mounted at /metrics, requests hit the mounted handler.
	rMounted := NewRouter(&Deps{
		Config: testRouterConfig(),
		UI:     uiHandler,
		Mounts: map[string]http.Handler{
			"/metrics": http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("aelion_nodes_connected 2\n"))
			}),
		},
	})
	rec := httptest.NewRecorder()
	rMounted.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "aelion_nodes_connected 2") {
		t.Fatalf("mounted /metrics failed: status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestRouterMountsAPIRoutesTrustProxyCORSAndRecoverer(t *testing.T) {
	applog.InitTest()
	cfg := &config.Config{
		Server: config.Server{TrustProxy: true},
		CORS:   config.CORS{Origins: []string{"http://localhost:3000"}, Credentials: true},
	}

	var capturedRemoteAddr string
	r := NewRouter(&Deps{
		Config: cfg,
		Mounts: map[string]http.Handler{
			"/rpc": http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				capturedRemoteAddr = req.RemoteAddr
				w.WriteHeader(http.StatusAccepted)
			}),
		},
		APIRoutes: []func(r chi.Router){
			func(api chi.Router) {
				api.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte("pong"))
				})
				api.Get("/panic", func(http.ResponseWriter, *http.Request) {
					panic("boom")
				})
			},
		},
	})

	// Mounted handler receives forwarded IP from a loopback reverse proxy when
	// TrustProxy is enabled without explicit TRUSTED_PROXIES.
	req := httptest.NewRequest(http.MethodGet, "/rpc/ping", nil)
	req.RemoteAddr = "127.0.0.1:43210"
	forwarded := strings.Join([]string{"203", "0", "113", "42"}, ".")
	req.Header.Set("X-Forwarded-For", forwarded)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("mount status = %d, want 202", rec.Code)
	}
	if capturedRemoteAddr != forwarded {
		t.Fatalf("RealIP RemoteAddr = %q, want %q", capturedRemoteAddr, forwarded)
	}

	// API subrouter route works and applies CORS headers.
	req = httptest.NewRequest(http.MethodGet, "/api/ping", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "pong" {
		t.Fatalf("ping status=%d body=%q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Fatalf("CORS allow-origin = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("CORS allow-credentials = %q", got)
	}

	// Recoverer catches panics and returns 500 instead of crashing the server.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/panic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want 500", rec.Code)
	}
}
