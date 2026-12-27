package routes

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/health"
)

// RegisterHealth mounts /api/health (ports routes/health.ts).
func (d *Deps) RegisterHealth(r chi.Router) {
	if d.Health == nil {
		return
	}
	log := applog.With("api")
	checker := d.Health

	r.Route("/health", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
			// Documented respond-helper exception: bare public health summary.
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","timestamp":"` + time.Now().UTC().Format(time.RFC3339Nano) + `"}` + "\n"))
		})

		r.Get("/live", func(w http.ResponseWriter, r *http.Request) {
			respond.Success(w, map[string]any{
				"status": "alive", "timestamp": time.Now().UTC().Format(time.RFC3339Nano),
				"uptimeSeconds": int(time.Since(health.StartTime()).Seconds()),
			})
		})

		r.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
			ok, checks := checker.Ready(r.Context())
			payload := map[string]any{
				"status":    map[bool]string{true: "ready", false: "not_ready"}[ok],
				"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
				"checks":    checks,
			}
			if !ok {
				respond.Error(w, http.StatusServiceUnavailable, "NOT_READY", "Service dependencies unavailable", payload)
				return
			}
			respond.Success(w, payload)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("logs.read")).Get("/nodes", func(w http.ResponseWriter, r *http.Request) {
			data, err := checker.NodeHealth(r.Context())
			if err != nil {
				log.Error("Node health check failed", "error", err)
				fetchError(w, "node health")
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("logs.read")).Get("/system", func(w http.ResponseWriter, r *http.Request) {
			detailed := checker.Detailed(r.Context())
			respond.Success(w, map[string]any{
				"status": detailed.Status, "statusIssues": detailed.StatusIssues,
				"networkInterfaces": detailed.NetworkInterfaces,
				"ha":                d.Leader.Status(),
			})
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("logs.read")).Get("/detailed", func(w http.ResponseWriter, r *http.Request) {
			respond.Success(w, checker.Detailed(r.Context()))
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("logs.read")).Get("/cache", func(w http.ResponseWriter, r *http.Request) {
			respond.Success(w, health.CacheStats())
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Post("/cache/clear", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Cache string `json:"cache"`
			}
			if !decodeOptionalJSONResponse(w, r, &body) {
				return
			}
			health.ClearCache()
			respond.OK(w, "Cache '"+body.Cache+"' cleared successfully")
		})
	})
}
