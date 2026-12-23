// Package httpapi builds the panel HTTP server: REST under /api/*,
// panel + daemon Connect-RPC under /rpc, static uploads, and the embedded UI.
package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

// Deps carries everything route modules need. Fields are added per phase.
type Deps struct {
	Config *config.Config

	// Mounts contributed by other packages (panel RPC handler, route modules).
	// Each entry is mounted at its pattern on the root router.
	Mounts map[string]http.Handler

	// APIRoutes registers /api/* subrouters (filled in by route packages).
	APIRoutes []func(r chi.Router)

	// UI serves the embedded dashboard for unmatched non-API paths.
	// Nil when SERVE_UI=false (no embedded dashboard).
	UI http.Handler
}

// NewRouter assembles the chi router with the shared middleware chain.
func NewRouter(d *Deps) http.Handler {
	logger := applog.With("http")
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	if d.Config.Server.TrustProxy {
		//nolint:staticcheck // SA1019: RealIP used only when TrustProxy is enabled; replacing needs a custom trusted-proxy IP middleware
		r.Use(middleware.RealIP)
	}
	r.Use(requestLogger(logger))
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   d.Config.CORS.Origins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-API-Key", "X-CSRF-Token", "X-Request-Id", "Connect-Protocol-Version", "Connect-Timeout-Ms"},
		ExposedHeaders:   []string{"X-Request-Id"},
		AllowCredentials: d.Config.CORS.Credentials,
		MaxAge:           600,
	}))

	for pattern, h := range d.Mounts {
		r.Mount(pattern, h)
	}

	r.Route("/api", func(api chi.Router) {
		api.Use(middleware.Timeout(120 * time.Second))
		for _, register := range d.APIRoutes {
			register(api)
		}
	})

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if d.UI != nil {
			d.UI.ServeHTTP(w, req)
			return
		}
		respond.NotFound(w, "Endpoint")
	})
	return r
}

func requestLogger(logger interface {
	Debug(msg string, args ...any)
}) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			logger.Debug("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}
