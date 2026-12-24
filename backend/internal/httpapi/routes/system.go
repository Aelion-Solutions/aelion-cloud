package routes

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
)

// RegisterSystem mounts read-only /api/system/* endpoints.
func (d *Deps) RegisterSystem(r chi.Router) {
	checker := d.UpdateChecker
	if checker == nil {
		checker = updater.NewStatusChecker(updater.StatusCheckerConfig{
			CurrentVersion: project.Version,
		})
	}

	r.Route("/system", func(r chi.Router) {
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/update-status", func(w http.ResponseWriter, req *http.Request) {
			ch := checker.DefaultChannel()
			if raw := strings.TrimSpace(req.URL.Query().Get("channel")); raw != "" {
				parsed, err := updater.ParseChannel(raw)
				if err != nil {
					respond.ValidationError(w, "Invalid channel: must be stable, rc, or nightly")
					return
				}
				ch = parsed
			}

			status := checker.Check(req.Context(), ch)
			respond.Success(w, status)
		})
	})
}
