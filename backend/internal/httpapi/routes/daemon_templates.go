// daemon_templates.go ports backend/routes/daemon-templates.ts.
package routes

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonauth"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
)

func authorizeDaemonTemplate(w http.ResponseWriter, r *http.Request, svc *templatessvc.Service) (string, bool) {
	dc := daemonauth.HTTPFromContext(r.Context())
	if dc == nil {
		respond.Error(w, http.StatusUnauthorized, "MISSING_HEADERS", "Missing daemon authentication metadata")
		return "", false
	}
	templateID := chi.URLParam(r, "id")
	if templateID == "" || strings.Contains(templateID, "..") || strings.ContainsAny(templateID, `/\`+"\x00") || filepath.Base(templateID) != templateID {
		respond.Error(w, http.StatusBadRequest, "INVALID_PATH", "Invalid template ID")
		return "", false
	}
	if err := svc.AssertTemplateAccessibleOnNode(r.Context(), templateID, dc.NodeID); err != nil {
		if err.Code == "NOT_FOUND" {
			respond.NotFound(w, "Template")
			return "", false
		}
		respond.Forbidden(w, err.Message)
		return "", false
	}
	return templateID, true
}

// RegisterDaemonTemplates mounts /api/daemon/templates (daemon HTTP auth).
func (d *Deps) RegisterDaemonTemplates(r chi.Router, auth *daemonauth.Authenticator) {
	svc := d.Templates
	if svc == nil || auth == nil {
		return
	}
	r.Route("/daemon/templates", func(r chi.Router) {
		if d.RateLimit != nil {
			r.Use(d.RateLimit.Daemon())
		}
		r.Use(auth.HTTPMiddleware)

		r.Get("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
			templateID, ok := authorizeDaemonTemplate(w, r, svc)
			if !ok {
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
			rootAbs, err := filepath.Abs(templatessvc.StorageDir)
			cleanFull, absErr := filepath.Abs(full)
			if err != nil || absErr != nil || !strings.HasPrefix(cleanFull, rootAbs+string(filepath.Separator)) {
				respond.Error(w, http.StatusBadRequest, "INVALID_PATH", "Invalid file path")
				return
			}
			http.ServeFile(w, r, cleanFull)
		})

		r.Get("/{id}/archive", func(w http.ResponseWriter, r *http.Request) {
			templateID, ok := authorizeDaemonTemplate(w, r, svc)
			if !ok {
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
			safeID := filepath.Base(row.ID)
			archivePath, err := templatessvc.BuildTemplateArchive(safeID, *row.Checksum)
			if err != nil || archivePath == "" {
				respond.Error(w, http.StatusBadRequest, "ARCHIVE_ERROR", "Template archive could not be built")
				return
			}
			rootAbs, err := filepath.Abs(templatessvc.StorageDir)
			cleanArchive, absErr := filepath.Abs(archivePath)
			if err != nil || absErr != nil || !strings.HasPrefix(cleanArchive, rootAbs+string(filepath.Separator)) {
				respond.Error(w, http.StatusBadRequest, "ARCHIVE_ERROR", "Template archive could not be built")
				return
			}
			info, err := os.Stat(cleanArchive)
			if err != nil {
				respond.Error(w, http.StatusBadRequest, "ARCHIVE_ERROR", "Template archive could not be built")
				return
			}
			w.Header().Set("Content-Type", "application/gzip")
			w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
			w.Header().Set("Content-Disposition", `attachment; filename="`+safeID+`.tar.gz"`)
			http.ServeFile(w, r, cleanArchive)
		})
	})
}
