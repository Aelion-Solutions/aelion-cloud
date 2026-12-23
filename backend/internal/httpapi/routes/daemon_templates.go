// daemon_templates.go ports backend/routes/daemon-templates.ts.
package routes

import (
	"net/http"
	"os"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonauth"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
)

// RegisterDaemonTemplates mounts /api/daemon/templates (daemon HTTP auth).
func (d *Deps) RegisterDaemonTemplates(r chi.Router, auth *daemonauth.Authenticator) {
	svc := d.Templates
	if svc == nil || auth == nil {
		return
	}
	r.Route("/daemon/templates", func(r chi.Router) {
		r.Use(auth.HTTPMiddleware)

		r.Get("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
			dc := daemonauth.HTTPFromContext(r.Context())
			if dc == nil {
				respond.Error(w, http.StatusUnauthorized, "MISSING_HEADERS", "Missing daemon authentication metadata")
				return
			}
			templateID := chi.URLParam(r, "id")
			if err := svc.AssertTemplateAccessibleOnNode(r.Context(), templateID, dc.NodeID); err != nil {
				if err.Code == "NOT_FOUND" {
					respond.NotFound(w, "Template")
					return
				}
				respond.Forbidden(w, err.Message)
				return
			}
			filePath := r.URL.Query().Get("path")
			if filePath == "" {
				respond.Error(w, http.StatusBadRequest, "INVALID_PATH", "File path required")
				return
			}
			full, svcErr := svc.GetDownloadPath(r.Context(), templateID, filePath)
			if svcErr != nil {
				if svcErr.Code == "NOT_FOUND" {
					respond.NotFound(w, "Template file")
					return
				}
				handleTemplateServiceErr(w, svcErr)
				return
			}
			http.ServeFile(w, r, full)
		})

		r.Get("/{id}/archive", func(w http.ResponseWriter, r *http.Request) {
			dc := daemonauth.HTTPFromContext(r.Context())
			if dc == nil {
				respond.Error(w, http.StatusUnauthorized, "MISSING_HEADERS", "Missing daemon authentication metadata")
				return
			}
			templateID := chi.URLParam(r, "id")
			if err := svc.AssertTemplateAccessibleOnNode(r.Context(), templateID, dc.NodeID); err != nil {
				if err.Code == "NOT_FOUND" {
					respond.NotFound(w, "Template")
					return
				}
				respond.Forbidden(w, err.Message)
				return
			}
			row, svcErr := svc.FindByID(r.Context(), templateID)
			if svcErr != nil {
				if svcErr.Code == "NOT_FOUND" {
					respond.NotFound(w, "Template")
					return
				}
				handleTemplateServiceErr(w, svcErr)
				return
			}
			if row.Checksum == nil || *row.Checksum == "" {
				respond.Error(w, http.StatusBadRequest, "NO_CHECKSUM", "Template has no checksum")
				return
			}
			archivePath, err := templatessvc.BuildTemplateArchive(templateID, *row.Checksum)
			if err != nil || archivePath == "" {
				respond.Error(w, http.StatusBadRequest, "ARCHIVE_ERROR", "Template archive could not be built")
				return
			}
			info, err := os.Stat(archivePath)
			if err != nil {
				respond.Error(w, http.StatusBadRequest, "ARCHIVE_ERROR", "Template archive could not be built")
				return
			}
			w.Header().Set("Content-Type", "application/gzip")
			w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
			w.Header().Set("Content-Disposition", `attachment; filename="`+templateID+`.tar.gz"`)
			http.ServeFile(w, r, archivePath)
		})
	})
}
