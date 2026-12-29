// files.go ports backend/services/servers/routes/console.ts: the
// server file-manager endpoints (list/read/write/mkdir/move/copy/delete via
// daemon control events), upload/download/ZIP, and clear-console-history.
package routes

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	filessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	serverUploadChunkSize      = 512 * 1024
	serverDownloadChunk        = 1024 * 1024
	serverMaxUploadBytes       = 512 * 1024 * 1024
	serverMaxUploadFiles       = 200
	serverMultipartMemoryLimit = 32 << 20
	serverMultipartFrameBuffer = 16 << 20
	serverInlineZipThreshold   = 16 << 20
	maxInspectPropertiesBytes  = 1 << 20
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

func (d *Deps) loadAuthorizedServer(w http.ResponseWriter, r *http.Request, level types.ServerAccessLevel) (db.Server, bool) {
	id := chi.URLParam(r, "id")
	server, err := d.q().GetServerByID(r.Context(), id)
	if err != nil {
		respond.NotFound(w, "Server")
		return db.Server{}, false
	}
	if !ensureServerAccess(w, r, d.ServersAccess, server.ID, level) {
		return db.Server{}, false
	}
	return server, true
}

func (d *Deps) auditServer(r *http.Request, action, resourceID string, details map[string]any) {
	p := principal(r)
	if p == nil {
		return
	}
	d.Audit.FromRequest(r, p.UserID, p.Username, action, "servers", resourceID, details)
}

func respondFileNodeUnavailable(w http.ResponseWriter) {
	respond.Error(w, http.StatusInternalServerError, "FILE_NODE_UNAVAILABLE", "Node is unavailable for file operations")
}

func (d *Deps) handleFileMoveOrCopy(
	w http.ResponseWriter, r *http.Request,
	op func(server db.Server, source, dest string) *common.ServiceError,
	auditAction, okMessage string,
) {
	server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
	if !ok {
		return
	}
	sourcePath, destPath, ok := decodeMovePaths(w, r)
	if !ok {
		return
	}
	if svcErr := op(server, sourcePath, destPath); svcErr != nil {
		handleServiceErr(w, svcErr)
		return
	}
	d.auditServer(r, auditAction, server.ID, map[string]any{
		"serverName": server.Name, "sourcePath": sourcePath, "destPath": destPath,
	})
	respond.OK(w, okMessage)
}

func (d *Deps) sendUploadChunk(w http.ResponseWriter, r *http.Request, server db.Server, dest string, offset int64, content string, final bool, timeout time.Duration) bool {
	enc := "base64"
	result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
		controls.WriteFileChunk(&types.WriteFileChunkRequest{
			ServerId: server.ID, Path: dest, Offset: offset, Content: content,
			Encoding: &enc, Final: &final,
		}), timeout, false)
	if result == nil {
		respondFileNodeUnavailable(w)
		return false
	}
	if !result.Success {
		respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", firstNonEmpty(result.Error, "Failed to upload file"))
		return false
	}
	return true
}

func (d *Deps) uploadReaderChunks(w http.ResponseWriter, r *http.Request, server db.Server, src io.Reader, dest string, maxBytes int64) bool {
	var offset int64
	buf := make([]byte, serverUploadChunkSize)
	for {
		n, readErr := src.Read(buf)
		if n > 0 {
			if maxBytes > 0 && offset+int64(n) > maxBytes {
				respond.Error(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Upload exceeds maximum allowed size")
				return false
			}
			b64 := base64.StdEncoding.EncodeToString(buf[:n])
			if !d.sendUploadChunk(w, r, server, dest, offset, b64, readErr == io.EOF, 2*time.Minute) {
				return false
			}
			offset += int64(n)
		}
		if readErr == io.EOF {
			if offset == 0 && !d.sendUploadChunk(w, r, server, dest, 0, "", true, 0) {
				return false
			}
			return true
		}
		if readErr != nil {
			respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to read upload")
			return false
		}
	}
}

func (d *Deps) uploadMultipartFile(w http.ResponseWriter, r *http.Request, server db.Server, fh *multipart.FileHeader, dest string) bool {
	src, err := fh.Open()
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to read upload")
		return false
	}
	defer func() { _ = src.Close() }()
	return d.uploadReaderChunks(w, r, server, src, dest, serverMaxUploadBytes)
}

func (d *Deps) parseFileUploadForm(w http.ResponseWriter, r *http.Request, errCode string) (db.Server, string, bool) {
	server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
	if !ok {
		return db.Server{}, "", false
	}
	if rejectGroupManagedFiles(w, server) {
		return db.Server{}, "", false
	}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, serverMaxUploadBytes+serverMultipartFrameBuffer)
	}
	if err := r.ParseMultipartForm(serverMultipartMemoryLimit); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respond.Error(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Upload exceeds maximum allowed size")
			return db.Server{}, "", false
		}
		respond.Error(w, http.StatusBadRequest, errCode, "Failed to parse upload")
		return db.Server{}, "", false
	}
	targetPath := strings.TrimSpace(r.FormValue("targetPath"))
	if targetPath != "" && rejectUnsafeFilePath(w, targetPath) {
		return db.Server{}, "", false
	}
	return server, targetPath, true
}

func cleanupMultipartForm(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}

func (d *Deps) handleServerFileUpload(w http.ResponseWriter, r *http.Request) {
	defer cleanupMultipartForm(r)
	server, targetPath, ok := d.parseFileUploadForm(w, r, "UPLOAD_ERROR")
	if !ok {
		return
	}
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		respond.Error(w, http.StatusBadRequest, "UPLOAD_ERROR", "No files provided")
		return
	}
	if len(files) > serverMaxUploadFiles {
		respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Too many files in a single upload (maximum 200)")
		return
	}
	var relativePaths []string
	if raw := r.FormValue("relativePaths"); raw != "" {
		_ = json.Unmarshal([]byte(raw), &relativePaths)
	}
	dests := make([]string, len(files))
	hasServerProperties := false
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
		if filessvc.IsProtectedInternalPath(dest) {
			respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Access denied: protected internal file")
			return
		}
		if filessvc.IsServerPropertiesPath(dest) {
			hasServerProperties = true
		}
		dests[i] = dest
	}
	if hasServerProperties {
		behindProxy, err := serverssvc.ServerHasProxyInFront(r.Context(), d.q(), server.ID, server.ProxyMode)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to verify proxy mode")
			return
		}
		if behindProxy {
			for i, fh := range files {
				if !filessvc.IsServerPropertiesPath(dests[i]) {
					continue
				}
				src, openErr := fh.Open()
				if openErr != nil {
					respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to read upload")
					return
				}
				rawProps, readErr := io.ReadAll(io.LimitReader(src, maxInspectPropertiesBytes))
				_ = src.Close()
				if readErr != nil {
					respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to read upload")
					return
				}
				if serverssvc.PropertiesRequestsOnlineModeTrue(string(rawProps)) {
					respond.Error(w, http.StatusForbidden, "ONLINE_MODE_BLOCKED",
						"Cannot set online-mode=true while this server is behind a proxy. Detach it from the proxy first (or disable proxy mode).")
					return
				}
			}
		}
	}
	uploaded := make([]string, 0, len(files))
	for i, fh := range files {
		dest := dests[i]
		if !d.uploadMultipartFile(w, r, server, fh, dest) {
			return
		}
		uploaded = append(uploaded, dest)
	}
	d.auditServer(r, "file.upload", server.ID, map[string]any{"serverName": server.Name, "files": uploaded, "targetPath": targetPath})
	respond.Success(w, map[string]any{"uploadedCount": len(uploaded), "uploadedFiles": uploaded})
}

func (d *Deps) handleServerFileDownload(w http.ResponseWriter, r *http.Request) {
	// Downloading returns file contents, so require operator (see files/content).
	server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
	if !ok {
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
	log := applog.With("api")
	var offset int64
	headersSent := false
	startBinaryResponse := func(totalSize int64) {
		if headersSent {
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", contentDispositionAttachment(filepath.Base(relativePath)))
		if totalSize > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(totalSize, 10))
		}
		w.WriteHeader(http.StatusOK)
		headersSent = true
	}
	for {
		result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
			controls.ReadFileChunk(&types.ReadFileChunkRequest{
				ServerId: server.ID, Path: relativePath, Offset: offset, Length: serverDownloadChunk,
			}), 2*time.Minute, false)
		if result == nil {
			if !headersSent {
				respondFileNodeUnavailable(w)
			} else {
				log.Error("Server file download aborted: node became unavailable mid-stream", "serverId", server.ID, "offset", offset)
			}
			return
		}
		if !result.Success {
			if !headersSent {
				respond.Error(w, http.StatusInternalServerError, "FILE_DOWNLOAD_FAILED", firstNonEmpty(result.Error, "Failed to download file"))
			} else {
				log.Error("Server file download aborted mid-stream", "serverId", server.ID, "offset", offset, "error", result.Error)
			}
			return
		}
		var chunk fileChunkPayload
		if err := json.Unmarshal(result.Data, &chunk); err != nil {
			if !headersSent {
				respond.Error(w, http.StatusInternalServerError, "FILE_DOWNLOAD_FAILED", "Invalid chunk payload")
			} else {
				log.Error("Server file download aborted: invalid chunk payload mid-stream", "serverId", server.ID, "offset", offset, "error", err)
			}
			return
		}
		var data []byte
		if chunk.Content != "" {
			var err error
			data, err = base64.StdEncoding.DecodeString(chunk.Content)
			if err != nil {
				if !headersSent {
					respond.Error(w, http.StatusInternalServerError, "FILE_DOWNLOAD_FAILED", "Invalid chunk encoding")
				} else {
					log.Error("Server file download aborted: invalid chunk encoding mid-stream", "serverId", server.ID, "offset", offset, "error", err)
				}
				return
			}
		}
		startBinaryResponse(chunk.TotalSize)
		if len(data) > 0 {
			if _, err := w.Write(data); err != nil {
				return
			}
		}
		nextOffset := chunk.Offset + chunk.Length
		if chunk.EOF {
			return
		}
		if chunk.Length <= 0 || nextOffset <= offset {
			log.Error("Server file download aborted: daemon made no progress", "serverId", server.ID, "offset", offset, "chunkOffset", chunk.Offset, "chunkLength", chunk.Length)
			if !headersSent {
				respond.Error(w, http.StatusInternalServerError, "FILE_DOWNLOAD_FAILED", "Invalid download stream progress")
			}
			return
		}
		offset = nextOffset
	}
}

func (d *Deps) handleServerFileDownloadZip(w http.ResponseWriter, r *http.Request) {
	// A ZIP download returns file contents, so require operator (see files/content).
	server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
	if !ok {
		return
	}
	var body struct {
		Paths []string `json:"paths"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if len(body.Paths) == 0 {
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
		respondFileNodeUnavailable(w)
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
	name := firstNonEmpty(payload.Filename, "files.zip")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDispositionAttachment(name))
	_, _ = w.Write(data)
}

func randomTempZipName() string {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	return ".tmp-extract-" + hex.EncodeToString(raw[:]) + ".zip"
}

func inspectZipForProxyOnlineMode(ra io.ReaderAt, size int64, targetPath string) (blocked bool, err error) {
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return false, nil // let daemon report invalid zip format normally
	}
	for _, entry := range zr.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		joined := filepath.ToSlash(entry.Name)
		if targetPath != "" {
			joined = filepath.ToSlash(filepath.Join(targetPath, joined))
		}
		if !filessvc.IsServerPropertiesPath(joined) {
			continue
		}
		rc, openErr := entry.Open()
		if openErr != nil {
			return true, nil
		}
		raw, readErr := io.ReadAll(io.LimitReader(rc, maxInspectPropertiesBytes))
		_ = rc.Close()
		if readErr != nil {
			return true, nil
		}
		if serverssvc.PropertiesRequestsOnlineModeTrue(string(raw)) {
			return true, nil
		}
	}
	return false, nil
}

func (d *Deps) handleServerFileExtractZip(w http.ResponseWriter, r *http.Request) {
	defer cleanupMultipartForm(r)
	server, targetPath, ok := d.parseFileUploadForm(w, r, "EXTRACT_ERROR")
	if !ok {
		return
	}
	file, fh, err := r.FormFile("zipFile")
	if err != nil {
		respond.Error(w, http.StatusBadRequest, "EXTRACT_ERROR", "zipFile is required")
		return
	}
	defer func() { _ = file.Close() }()

	if fh != nil && fh.Size > 0 {
		behindProxy, pErr := serverssvc.ServerHasProxyInFront(r.Context(), d.q(), server.ID, server.ProxyMode)
		if pErr != nil {
			respond.Error(w, http.StatusInternalServerError, "EXTRACT_ERROR", "Failed to verify proxy mode")
			return
		}
		if behindProxy {
			blocked, _ := inspectZipForProxyOnlineMode(file, fh.Size, targetPath)
			_, _ = file.Seek(0, io.SeekStart)
			if blocked {
				respond.Error(w, http.StatusForbidden, "ONLINE_MODE_BLOCKED",
					"Cannot extract server.properties with online-mode=true while this server is behind a proxy. Detach it from the proxy first (or disable proxy mode).")
				return
			}
		}
	}

	clearExisting := r.FormValue("clearExisting") == "true"

	// Read up to inline threshold + 1 byte so small ZIPs stay single-RPC while
	// large archives stream in 512 KiB chunks instead of buffering 512 MiB in RAM.
	prefix, err := io.ReadAll(io.LimitReader(file, serverInlineZipThreshold+1))
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "EXTRACT_ERROR", "Failed to read ZIP")
		return
	}

	var extractReq *types.ExtractZipRequest
	if len(prefix) <= serverInlineZipThreshold {
		enc := "base64"
		b64 := base64.StdEncoding.EncodeToString(prefix)
		extractReq = &types.ExtractZipRequest{
			ServerId: server.ID, TargetPath: targetPath, Content: &b64, Encoding: &enc, ClearExisting: &clearExisting,
		}
	} else {
		tempZipPath := randomTempZipName()
		combined := io.MultiReader(bytes.NewReader(prefix), file)
		defer func() {
			cleanCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			_ = d.Nodes.Manager().RequestNodeControl(cleanCtx, server.NodeID,
				controls.DeleteFile(&types.DeleteFileRequest{ServerId: server.ID, Path: tempZipPath}), 30*time.Second, false)
		}()
		if !d.uploadReaderChunks(w, r, server, combined, tempZipPath, serverMaxUploadBytes) {
			return
		}
		extractReq = &types.ExtractZipRequest{
			ServerId: server.ID, TargetPath: targetPath, SourcePath: &tempZipPath, ClearExisting: &clearExisting,
		}
	}

	result := d.Nodes.Manager().RequestNodeControl(r.Context(), server.NodeID,
		controls.ExtractZip(extractReq), 5*time.Minute, false)
	if result == nil {
		respondFileNodeUnavailable(w)
		return
	}
	if !result.Success {
		respond.Error(w, http.StatusInternalServerError, "EXTRACT_ERROR", firstNonEmpty(result.Error, "Failed to extract ZIP"))
		return
	}
	d.auditServer(r, "file.extractZip", server.ID, map[string]any{
		"serverName": server.Name, "targetPath": targetPath, "clearExisting": clearExisting,
	})
	respond.OK(w, "ZIP extracted successfully")
}

// RegisterServerFiles mounts /api/servers/{id}/files* and DELETE
// /{id}/console (ports console.ts's router).
func (d *Deps) RegisterServerFiles(r chi.Router) {
	files := d.Files
	if files == nil {
		files = filessvc.NewService(d.Nodes.Manager(), d.q())
	}

	// GET /api/servers/{id}/files
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER)
		if !ok {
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
	// Reading file contents needs operator access: server files (configs,
	// plugin data) can hold secrets such as RCON or database credentials.
	// Listing the file tree stays at viewer level.
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/files/content", func(w http.ResponseWriter, r *http.Request) {
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
		if !ok {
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
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
		if !ok {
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
		d.auditServer(r, "file.write", server.ID, map[string]any{"serverName": server.Name, "path": body.Path})
		respond.OK(w, "File written successfully")
	})

	// POST /api/servers/{id}/files/directories
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files/directories", func(w http.ResponseWriter, r *http.Request) {
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
		if !ok {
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
		d.auditServer(r, "file.createDir", server.ID, map[string]any{"serverName": server.Name, "path": body.Path})
		respond.OK(w, "Directory created successfully")
	})

	// POST /api/servers/{id}/files/move
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files/move", func(w http.ResponseWriter, r *http.Request) {
		d.handleFileMoveOrCopy(w, r, func(server db.Server, src, dst string) *common.ServiceError {
			return files.Move(r.Context(), server, src, dst)
		}, "file.move", "File moved successfully")
	})

	// POST /api/servers/{id}/files/copy
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files/copy", func(w http.ResponseWriter, r *http.Request) {
		d.handleFileMoveOrCopy(w, r, func(server db.Server, src, dst string) *common.ServiceError {
			return files.Copy(r.Context(), server, src, dst)
		}, "file.copy", "File copied successfully")
	})

	// DELETE /api/servers/{id}/files
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Delete("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
		if !ok {
			return
		}
		filePath := r.URL.Query().Get("path")
		if svcErr := files.Delete(r.Context(), server, filePath); svcErr != nil {
			handleServiceErr(w, svcErr)
			return
		}
		d.auditServer(r, "file.delete", server.ID, map[string]any{"serverName": server.Name, "path": filePath})
		respond.OK(w, "File deleted successfully")
	})

	// POST /api/servers/{id}/files - multipart upload
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files", d.handleServerFileUpload)

	// GET /api/servers/{id}/files/download
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/files/download", d.handleServerFileDownload)

	// POST /api/servers/{id}/files/download-zip
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Post("/{id}/files/download-zip", d.handleServerFileDownloadZip)

	// POST /api/servers/{id}/files/extract-zip
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/files/extract-zip", d.handleServerFileExtractZip)

	// DELETE /api/servers/{id}/console - clear persisted console history.
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Delete("/{id}/console", func(w http.ResponseWriter, r *http.Request) {
		server, ok := d.loadAuthorizedServer(w, r, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR)
		if !ok {
			return
		}
		if err := d.Console.DeleteServerHistory(r.Context(), server.ID); err != nil {
			respond.Error(w, http.StatusInternalServerError, "CONSOLE_CLEAR_ERROR", "Failed to clear console history")
			return
		}
		d.auditServer(r, "console.clear", server.ID, map[string]any{"serverName": server.Name})
		respond.OK(w, "Console history cleared")
	})
}
