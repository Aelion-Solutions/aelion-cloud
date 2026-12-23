// files.go ports backend/services/servers/routes/console.ts: the
// server file-manager endpoints (list/read/write/mkdir/move/copy/delete via
// daemon control events), upload/download/ZIP, and clear-console-history.
package routes

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	filessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	serverUploadChunkSize = 512 * 1024
	serverDownloadChunk   = 1024 * 1024
	serverMaxUploadBytes  = 512 * 1024 * 1024
)

// rejectUnsafeFilePath ports rejectUnsafePath.
func rejectUnsafeFilePath(w http.ResponseWriter, relativePath string) bool {
	if !serverssvc.IsServerRelativePathSafe(relativePath) {
		respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid or unsafe file path")
		return true
	}
	return false
}

func rejectGroupManagedFiles(w http.ResponseWriter, server db.Server) bool {
	if server.ManagementType == db.ServerManagementTypeGROUP {
		respond.Error(w, http.StatusForbidden, "GROUP_MANAGED_SERVER",
			"File mutations are not available for group-managed servers")
		return true
	}
	return false
}

// rawJSONOr substitutes fallback (e.g. "[]" or "null") for an empty/nil
// daemon payload, mirroring `result.data ?? <fallback>`.
func rawJSONOr(data json.RawMessage, fallback string) json.RawMessage {
	if len(data) == 0 {
		return json.RawMessage(fallback)
	}
	return data
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// decodeMovePaths accepts sourcePath+destPath, sourcePath+targetPath, or from+to.
func decodeMovePaths(w http.ResponseWriter, r *http.Request) (source, dest string, ok bool) {
	var body map[string]any
	if !decodeJSON(w, r, &body) {
		return "", "", false
	}
	source, dest = filessvc.ParseMovePaths(body)
	if source == "" || dest == "" {
		validationFailed(w)
		return "", "", false
	}
	return source, dest, true
}

type fileChunkPayload struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Encoding  string `json:"encoding"`
	Offset    int64  `json:"offset"`
	Length    int64  `json:"length"`
	TotalSize int64  `json:"totalSize"`
	EOF       bool   `json:"eof"`
}

type compressPayload struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
	Filename string `json:"filename"`
}

// RegisterServerFiles mounts /api/servers/{id}/files* and DELETE
// /{id}/console (ports console.ts's router).
func (d *Deps) RegisterServerFiles(r chi.Router) {
	access := d.ServersAccess
	files := d.Files
	if files == nil {
		files = filessvc.NewService(d.Nodes.Manager(), d.q())
	}

	loadServer := func(w http.ResponseWriter, r *http.Request) (db.Server, bool) {
		id := chi.URLParam(r, "id")
		server, err := d.q().GetServerByID(r.Context(), id)
		if err != nil {
			respond.NotFound(w, "Server")
			return db.Server{}, false
		}
		return server, true
	}

	serversAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "servers", resourceID, details)
	}

	nodeUnavailable := func(w http.ResponseWriter) {
		respond.Error(w, http.StatusInternalServerError, "FILE_NODE_UNAVAILABLE", "Node is unavailable for file operations")
	}

	// GET /api/servers/{id}/files
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}
		data, svcErr := files.List(r.Context(), server, r.URL.Query().Get("path"))
		if svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}
		respond.Success(w, rawJSONOr(data, "[]"))
	})

	// GET /api/servers/{id}/files/content
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/files/content", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}
		data, svcErr := files.Read(r.Context(), server, r.URL.Query().Get("path"))
		if svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}
		respond.Success(w, rawJSONOr(data, "null"))
	})

	// PUT /api/servers/{id}/files/content
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Put("/{id}/files/content", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		var body struct {
			Path     string  `json:"path"`
			Content  string  `json:"content"`
			Encoding *string `json:"encoding"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		encoding := "utf-8"
		if body.Encoding != nil && *body.Encoding != "" {
			encoding = *body.Encoding
		}
		if svcErr := files.Write(r.Context(), server, body.Path, body.Content, encoding); svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}

		serversAudit(r, "file.write", server.ID, map[string]any{"serverName": server.Name, "path": body.Path})
		respond.OK(w, "File written successfully")
	})

	// POST /api/servers/{id}/files/directories
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files/directories", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		var body struct {
			Path string `json:"path"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if svcErr := files.Mkdir(r.Context(), server, body.Path); svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}

		serversAudit(r, "file.createDir", server.ID, map[string]any{"serverName": server.Name, "path": body.Path})
		respond.OK(w, "Directory created successfully")
	})

	// POST /api/servers/{id}/files/move
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files/move", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		sourcePath, destPath, ok := decodeMovePaths(w, r)
		if !ok {
			return
		}
		if svcErr := files.Move(r.Context(), server, sourcePath, destPath); svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}

		serversAudit(r, "file.move", server.ID, map[string]any{
			"serverName": server.Name, "sourcePath": sourcePath, "destPath": destPath,
		})
		respond.OK(w, "File moved successfully")
	})

	// POST /api/servers/{id}/files/copy
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files/copy", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		sourcePath, destPath, ok := decodeMovePaths(w, r)
		if !ok {
			return
		}
		if svcErr := files.Copy(r.Context(), server, sourcePath, destPath); svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}

		serversAudit(r, "file.copy", server.ID, map[string]any{
			"serverName": server.Name, "sourcePath": sourcePath, "destPath": destPath,
		})
		respond.OK(w, "File copied successfully")
	})

	// DELETE /api/servers/{id}/files
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Delete("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		if svcErr := files.Delete(r.Context(), server, r.URL.Query().Get("path")); svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}

		serversAudit(r, "file.delete", server.ID, map[string]any{
			"serverName": server.Name, "path": r.URL.Query().Get("path"),
		})
		respond.OK(w, "File deleted successfully")
	})

	// POST /api/servers/{id}/files - multipart upload
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		if rejectGroupManagedFiles(w, server) {
			return
		}
		if err := r.ParseMultipartForm(serverMaxUploadBytes); err != nil {
			respond.Error(w, http.StatusBadRequest, "UPLOAD_ERROR", "Failed to parse upload")
			return
		}
		targetPath := strings.TrimSpace(r.FormValue("targetPath"))
		if targetPath != "" && rejectUnsafeFilePath(w, targetPath) {
			return
		}
		files := r.MultipartForm.File["files"]
		if len(files) == 0 {
			respond.Error(w, http.StatusBadRequest, "UPLOAD_ERROR", "No files provided")
			return
		}
		var relativePaths []string
		if raw := r.FormValue("relativePaths"); raw != "" {
			_ = json.Unmarshal([]byte(raw), &relativePaths)
		}
		uploaded := make([]string, 0, len(files))
		enc := "base64"
		finalTrue := true
		for i, fh := range files {
			rel := fh.Filename
			if i < len(relativePaths) && strings.TrimSpace(relativePaths[i]) != "" {
				rel = relativePaths[i]
			}
			rel = filepath.ToSlash(rel)
			dest := rel
			if targetPath != "" {
				dest = filepath.ToSlash(filepath.Join(targetPath, rel))
			}
			if rejectUnsafeFilePath(w, dest) {
				return
			}
			src, err := fh.Open()
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to read upload")
				return
			}
			var offset int64
			buf := make([]byte, serverUploadChunkSize)
			for {
				n, readErr := src.Read(buf)
				if n > 0 {
					chunk := buf[:n]
					b64 := base64.StdEncoding.EncodeToString(chunk)
					isFinal := readErr == io.EOF
					finalFlag := isFinal
					result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
						controls.WriteFileChunk(&types.WriteFileChunkRequest{
							ServerId: server.ID, Path: dest, Offset: offset, Content: b64,
							Encoding: &enc, Final: &finalFlag,
						}), 2*time.Minute, false)
					if result == nil {
						_ = src.Close()
						nodeUnavailable(w)
						return
					}
					if !result.Success {
						_ = src.Close()
						respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", firstNonEmpty(result.Error, "Failed to upload file"))
						return
					}
					offset += int64(n)
				}
				if readErr == io.EOF {
					if offset == 0 {
						// empty file
						result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
							controls.WriteFileChunk(&types.WriteFileChunkRequest{
								ServerId: server.ID, Path: dest, Offset: 0, Content: "",
								Encoding: &enc, Final: &finalTrue,
							}), 0, false)
						if result == nil || !result.Success {
							_ = src.Close()
							if result == nil {
								nodeUnavailable(w)
							} else {
								respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", firstNonEmpty(result.Error, "Failed to upload file"))
							}
							return
						}
					}
					break
				}
				if readErr != nil {
					_ = src.Close()
					respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to read upload")
					return
				}
			}
			_ = src.Close()
			uploaded = append(uploaded, dest)
		}
		serversAudit(r, "file.upload", server.ID, map[string]any{"serverName": server.Name, "files": uploaded, "targetPath": targetPath})
		respond.Success(w, map[string]any{"uploadedCount": len(uploaded), "uploadedFiles": uploaded})
	})

	// GET /api/servers/{id}/files/download
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/files/download", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}
		relativePath := r.URL.Query().Get("path")
		if relativePath == "" {
			validationFailed(w)
			return
		}
		if rejectUnsafeFilePath(w, relativePath) {
			return
		}
		var offset int64
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(relativePath)+`"`)
		for {
			result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
				controls.ReadFileChunk(&types.ReadFileChunkRequest{
					ServerId: server.ID, Path: relativePath, Offset: offset, Length: serverDownloadChunk,
				}), 2*time.Minute, false)
			if result == nil {
				nodeUnavailable(w)
				return
			}
			if !result.Success {
				respond.Error(w, http.StatusInternalServerError, "FILE_DOWNLOAD_FAILED", firstNonEmpty(result.Error, "Failed to download file"))
				return
			}
			var chunk fileChunkPayload
			if err := json.Unmarshal(result.Data, &chunk); err != nil {
				respond.Error(w, http.StatusInternalServerError, "FILE_DOWNLOAD_FAILED", "Invalid chunk payload")
				return
			}
			if chunk.Content != "" {
				data, err := base64.StdEncoding.DecodeString(chunk.Content)
				if err != nil {
					respond.Error(w, http.StatusInternalServerError, "FILE_DOWNLOAD_FAILED", "Invalid chunk encoding")
					return
				}
				if _, err := w.Write(data); err != nil {
					return
				}
			}
			offset = chunk.Offset + chunk.Length
			if chunk.EOF {
				return
			}
		}
	})

	// POST /api/servers/{id}/files/download-zip
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Post("/{id}/files/download-zip", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}
		var body struct {
			Paths []string `json:"paths"`
		}
		if !decodeJSON(w, r, &body) || len(body.Paths) == 0 {
			validationFailed(w)
			return
		}
		for _, p := range body.Paths {
			if rejectUnsafeFilePath(w, p) {
				return
			}
		}
		result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
			controls.CompressFiles(&types.CompressFilesRequest{ServerId: server.ID, Paths: body.Paths}), 5*time.Minute, false)
		if result == nil {
			nodeUnavailable(w)
			return
		}
		if !result.Success {
			respond.Error(w, http.StatusInternalServerError, "FILE_ZIP_FAILED", firstNonEmpty(result.Error, "Failed to create ZIP"))
			return
		}
		var payload compressPayload
		if err := json.Unmarshal(result.Data, &payload); err != nil {
			respond.Error(w, http.StatusInternalServerError, "FILE_ZIP_FAILED", "Invalid ZIP payload")
			return
		}
		data, err := base64.StdEncoding.DecodeString(payload.Content)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "FILE_ZIP_FAILED", "Invalid ZIP encoding")
			return
		}
		name := payload.Filename
		if name == "" {
			name = "files.zip"
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		_, _ = w.Write(data)
	})

	// POST /api/servers/{id}/files/extract-zip
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files/extract-zip", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		if rejectGroupManagedFiles(w, server) {
			return
		}
		if err := r.ParseMultipartForm(serverMaxUploadBytes); err != nil {
			respond.Error(w, http.StatusBadRequest, "EXTRACT_ERROR", "Failed to parse upload")
			return
		}
		targetPath := strings.TrimSpace(r.FormValue("targetPath"))
		if targetPath != "" && rejectUnsafeFilePath(w, targetPath) {
			return
		}
		file, _, err := r.FormFile("zipFile")
		if err != nil {
			respond.Error(w, http.StatusBadRequest, "EXTRACT_ERROR", "zipFile is required")
			return
		}
		defer func() { _ = file.Close() }()
		data, err := io.ReadAll(io.LimitReader(file, serverMaxUploadBytes))
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "EXTRACT_ERROR", "Failed to read ZIP")
			return
		}
		enc := "base64"
		b64 := base64.StdEncoding.EncodeToString(data)
		clearExisting := r.FormValue("clearExisting") == "true"
		result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
			controls.ExtractZip(&types.ExtractZipRequest{
				ServerId: server.ID, TargetPath: targetPath, Content: &b64, Encoding: &enc, ClearExisting: &clearExisting,
			}), 5*time.Minute, false)
		if result == nil {
			nodeUnavailable(w)
			return
		}
		if !result.Success {
			respond.Error(w, http.StatusInternalServerError, "EXTRACT_ERROR", firstNonEmpty(result.Error, "Failed to extract ZIP"))
			return
		}
		serversAudit(r, "file.extractZip", server.ID, map[string]any{
			"serverName": server.Name, "targetPath": targetPath, "clearExisting": clearExisting,
		})
		respond.OK(w, "ZIP extracted successfully")
	})

	// DELETE /api/servers/{id}/console - clear persisted console history.
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Delete("/{id}/console", func(w http.ResponseWriter, r *http.Request) {
		server, ok := loadServer(w, r)
		if !ok {
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		if err := d.Console.DeleteServerHistory(r.Context(), server.ID); err != nil {
			respond.Error(w, http.StatusInternalServerError, "CONSOLE_CLEAR_ERROR", "Failed to clear console history")
			return
		}

		serversAudit(r, "console.clear", server.ID, map[string]any{"serverName": server.Name})
		respond.OK(w, "Console history cleared")
	})
}
