package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
)

func sftpErrStatus(code string) int {
	switch code {
	case "NOT_FOUND":
		return http.StatusNotFound
	case "GROUP_MANAGED_SERVER":
		return http.StatusForbidden
	case "VALIDATION_ERROR":
		return http.StatusBadRequest
	case "FILE_NODE_UNAVAILABLE":
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// RegisterServerSftp mounts GET /api/servers/{id}/sftp (this user's node login).
func (d *Deps) RegisterServerSftp(r chi.Router) {
	access := d.ServersAccess
	svc := d.SFTP
	if svc == nil {
		return
	}

	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/sftp", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}
		p := principal(r)
		if p == nil {
			respond.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}
		info, svcErr := svc.GetForServer(r.Context(), p.UserID, serverID)
		if svcErr != nil {
			respond.Error(w, sftpErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
			return
		}
		respond.Success(w, info)
	})
}
