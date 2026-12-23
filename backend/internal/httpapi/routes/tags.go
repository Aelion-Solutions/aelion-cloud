package routes

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	tagssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/tags"
)

// RegisterTags mounts /api/tags and resource tag assignment routes under
// /api/servers/{id}/tags and /api/groups/{id}/tags (also registered from
// RegisterServers / RegisterGroups for path consistency - see those files).
func (d *Deps) RegisterTags(r chi.Router) {
	if d.Tags == nil {
		return
	}
	svc := d.Tags

	r.Route("/tags", func(r chi.Router) {
		r.With(d.Auth.Authenticate, d.Auth.Authorize("tags.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			rows, err := svc.List(r.Context())
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch tags")
				return
			}
			respond.Success(w, rows)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("tags.create")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Name        string  `json:"name"`
				Color       string  `json:"color"`
				Description *string `json:"description"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			created, svcErr := svc.Create(r.Context(), tagssvc.CreateInput{
				Name: body.Name, Color: body.Color, Description: body.Description,
			})
			if svcErr != nil {
				handleTagsErr(w, svcErr.Code, svcErr.Message)
				return
			}
			respond.Created(w, created)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("tags.read")).Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			tag, svcErr := svc.Get(r.Context(), chi.URLParam(r, "id"))
			if svcErr != nil {
				handleTagsErr(w, svcErr.Code, svcErr.Message)
				return
			}
			respond.Success(w, tag)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("tags.update")).Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Name        *string `json:"name"`
				Color       *string `json:"color"`
				Description *string `json:"description"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			updated, svcErr := svc.Update(r.Context(), chi.URLParam(r, "id"), tagssvc.UpdateInput{
				Name: body.Name, Color: body.Color, Description: body.Description,
			})
			if svcErr != nil {
				handleTagsErr(w, svcErr.Code, svcErr.Message)
				return
			}
			respond.Success(w, updated)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("tags.delete")).Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			if svcErr := svc.Delete(r.Context(), chi.URLParam(r, "id")); svcErr != nil {
				handleTagsErr(w, svcErr.Code, svcErr.Message)
				return
			}
			respond.Success(w, map[string]any{})
		})
	})
}

func handleTagsErr(w http.ResponseWriter, code, message string) {
	switch code {
	case "NOT_FOUND":
		respond.NotFound(w, strings.TrimSuffix(message, " not found"))
	case "CONFLICT":
		respond.Conflict(w, message)
	case "VALIDATION_ERROR":
		respond.Error(w, http.StatusBadRequest, code, message)
	default:
		respond.Error(w, http.StatusInternalServerError, code, message)
	}
}
