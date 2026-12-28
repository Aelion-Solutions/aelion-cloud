package routes

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

// RegisterMetrics registers GET /api/metrics/fleet, GET /api/servers/{id}/metrics,
// and GET /api/nodes/{id}/metrics.
func (d *Deps) RegisterMetrics(r chi.Router) {
	if d.Metrics == nil {
		return
	}
	metricsMux := chi.NewRouter()
	metricsMux.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		respond.Error(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed")
	})

	fleetHandler := func(w http.ResponseWriter, r *http.Request) {
		data, svcErr := d.Metrics.GetFleetMetrics(r.Context(), r.URL.Query().Get("range"))
		if svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}
		respond.Success(w, data)
	}

	metricsMux.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/servers/{id}/metrics", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, d.ServersAccess, serverID, serverssvc.AccessViewer) {
			return
		}
		data, svcErr := d.Metrics.GetServerMetrics(r.Context(), serverID, r.URL.Query().Get("range"))
		if svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}
		respond.Success(w, data)
	})

	metricsMux.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/nodes/{id}/metrics", func(w http.ResponseWriter, r *http.Request) {
		nodeID := chi.URLParam(r, "id")
		data, svcErr := d.Metrics.GetNodeMetrics(r.Context(), nodeID, r.URL.Query().Get("range"))
		if svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}
		respond.Success(w, data)
	})

	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			relPath := strings.TrimPrefix(req.URL.Path, "/api")
			if isMetricsResourcePath(relPath) && strings.Trim(relPath, "/") != "metrics/fleet" {
				cloned := req.Clone(req.Context())
				u := *req.URL
				u.Path = relPath
				cloned.URL = &u
				metricsMux.ServeHTTP(w, cloned)
				return
			}
			next.ServeHTTP(w, req)
		})
	})

	// Register /metrics/fleet directly on r (after r.Use) so chi matches the route
	// inside api.Group(...) instead of skipping group middlewares with 404.
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/metrics/fleet", fleetHandler)
}

func isMetricsResourcePath(relPath string) bool {
	trimmed := strings.Trim(relPath, "/")
	if trimmed == "metrics/fleet" {
		return true
	}
	if !strings.HasSuffix(relPath, "/metrics") {
		return false
	}
	parts := strings.Split(trimmed, "/")
	if len(parts) != 3 || parts[2] != "metrics" || parts[1] == "" {
		return false
	}
	return parts[0] == "servers" || parts[0] == "nodes"
}

// PrometheusHandler returns the HTTP handler mounted at /metrics when
// METRICS_PROMETHEUS_ENABLED=true. It requires either:
//  1. Constant-time Bearer match against METRICS_TOKEN (when configured), OR
//  2. Valid API key / auth principal possessing `system.metrics.read` permission.
func (d *Deps) PrometheusHandler() http.Handler {
	render := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			respond.Error(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed")
			return
		}
		if d.Metrics == nil {
			respond.Error(w, http.StatusServiceUnavailable, "METRICS_UNAVAILABLE", "Metrics service unavailable")
			return
		}
		body, err := d.Metrics.RenderPrometheus(r.Context())
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "METRICS_ERROR", "Failed to collect Prometheus metrics")
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(body))
		}
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d.Cfg != nil && d.Cfg.Metrics.Token != "" {
			if bearer := extractBearerToken(r.Header.Get("Authorization")); bearer != "" {
				if constantTimeEqual(bearer, d.Cfg.Metrics.Token) {
					render.ServeHTTP(w, r)
					return
				}
			}
		}

		if d.Auth == nil {
			respond.Unauthorized(w, "Metrics authentication required")
			return
		}

		// Allow API keys presented as `Authorization: Bearer aelion_...` (or legacy
		// `ael_...`) in addition to `X-API-Key` for Prometheus scrape configs that
		// only support bearer_token.
		req := r
		if r.Header.Get("X-API-Key") == "" {
			if bearer := extractBearerToken(r.Header.Get("Authorization")); strings.HasPrefix(bearer, "aelion_") || strings.HasPrefix(bearer, "ael_") {
				cloned := r.Clone(r.Context())
				cloned.Header = r.Header.Clone()
				cloned.Header.Set("X-API-Key", bearer)
				req = cloned
			}
		}

		protected := d.Auth.Authenticate(d.Auth.Authorize("system.metrics.read")(render))
		protected.ServeHTTP(w, req)
	})
}

func extractBearerToken(authHeader string) string {
	const prefix = "Bearer "
	if len(authHeader) <= len(prefix) || !strings.EqualFold(authHeader[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(authHeader[len(prefix):])
}

func constantTimeEqual(a, b string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	if len(a) != len(b) {
		// Compare against b anyway to avoid leaking timing differences.
		_ = subtle.ConstantTimeCompare([]byte(b), []byte(b))
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
