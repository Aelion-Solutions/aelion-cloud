package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/clienthealth"
)

// RegisterClientHealth mounts /api/client-health.
func (d *Deps) RegisterClientHealth(r chi.Router) {
	if d.ClientHealth == nil {
		return
	}
	log := applog.With("api")
	svc := d.ClientHealth

	r.Route("/client-health", func(r chi.Router) {
		r.Use(d.Auth.Authenticate)

		r.With(d.RateLimit.ClientHealthIngest()).Post("/event", func(w http.ResponseWriter, r *http.Request) {
			var body clienthealth.EventInput
			if !decodeJSON(w, r, &body) {
				return
			}
			p := principal(r)
			meta := clienthealth.MetaFromRequest(r.UserAgent(), p.UserID, r.RemoteAddr)
			if err := svc.RecordEvent(r.Context(), body, meta); err != nil {
				if err.Code == "VALIDATION_ERROR" {
					validationFailed(w, expressFieldErrors(expressField("eventType", body.EventType)))
					return
				}
				respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
				return
			}
			respond.Created(w, nil)
		})

		r.With(d.RateLimit.ClientHealthIngest()).Post("/batch", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Events []clienthealth.EventInput `json:"events"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if len(body.Events) == 0 || len(body.Events) > 50 {
				validationFailed(w)
				return
			}
			p := principal(r)
			meta := clienthealth.MetaFromRequest(r.UserAgent(), p.UserID, r.RemoteAddr)
			for _, ev := range body.Events {
				if err := svc.RecordEvent(r.Context(), ev, meta); err != nil {
					if err.Code == "VALIDATION_ERROR" {
						validationFailed(w, expressFieldErrors(expressField("eventType", ev.EventType)))
						return
					}
					respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
					return
				}
			}
			respond.Created(w, map[string]any{"count": len(body.Events)})
		})

		r.With(d.Auth.Authorize("logs.read")).Get("/stats", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.Stats(r.Context(), r.URL.Query().Get("period"))
			if err != nil {
				log.Error("Client health stats failed", "error", err)
				respond.Error(w, http.StatusInternalServerError, "HEALTH_STATS_ERROR", "Failed to get health stats")
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authorize("settings.update")).Delete("/cleanup", func(w http.ResponseWriter, r *http.Request) {
			n, err := svc.Cleanup(r.Context(), r.URL.Query().Get("olderThan"))
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "CLEANUP_ERROR", "Failed to cleanup events")
				return
			}
			respond.Success(w, map[string]any{"deleted": n})
		})
	})
}
