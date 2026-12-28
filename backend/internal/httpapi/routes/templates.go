// templates.go ports backend/routes/templates.ts (panel REST).
package routes

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	templateMultipartMemoryLimit = 32 << 20
	templateMultipartFrameBuffer = 32 << 20
)

func handleTemplateServiceErr(w http.ResponseWriter, err *common.ServiceError) {
	switch err.Code {
	case "NOT_FOUND":
		respond.NotFound(w, strings.Replace(err.Message, " not found", "", 1))
	case "CONFLICT", "TEMPLATE_IN_USE":
		respond.Conflict(w, err.Message)
	case "NO_UPDATES", "NO_FILES", "INVALID_PATH", "INVALID_FILE", "FILE_NOT_FOUND",
		"INVALID_NAME", "INVALID_SOFTWARE", "INVALID_CATEGORY", "INVALID_VERSION",
		"INVALID_COMPATIBILITY", "INVALID_DEFAULT_CONFIG",
		"NOT_EDITABLE", "FILE_TOO_LARGE", "CONTENT_TOO_LARGE", "SIZE_LIMIT",
		"FILE_COUNT_LIMIT", "ZIP_BOMB_DETECTED", "EXTRACTION_TIMEOUT":
		respond.Error(w, http.StatusBadRequest, err.Code, err.Message)
	default:
		respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
	}
}

// RegisterTemplates mounts /api/templates.
func (d *Deps) RegisterTemplates(r chi.Router) {
	svc := d.Templates
	if svc == nil {
		return
	}

	templateAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "templates", resourceID, details)
	}

	r.Route("/templates", func(r chi.Router) {
		d.registerTemplateModules(r)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			pq, ok := parseOptionalPagination(r.URL.Query())
			if !ok {
				respondInvalidPagination(w)
				return
			}
			data, err := svc.FindAll(r.Context())
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			page, meta := paginateSlice(data, pq)
			respond.SuccessPaginated(w, page, meta)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.read")).Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.FindByID(r.Context(), chi.URLParam(r, "id"))
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.create")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if !decodeJSON(w, r, &body) {
				return
			}
			input, valid := restCreateTemplateInput(body)
			if !valid {
				validationFailed(w)
				return
			}
			data, err := svc.Create(r.Context(), input)
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			templateAudit(r, "create", data.ID, map[string]any{"templateName": input.Name})
			respond.Created(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if !decodeJSON(w, r, &body) {
				return
			}
			input, valid := restUpdateTemplateInput(body)
			if !valid && len(body) == 0 {
				validationFailed(w)
				return
			}
			data, err := svc.Update(r.Context(), chi.URLParam(r, "id"), input)
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			templateAudit(r, "update", chi.URLParam(r, "id"), map[string]any{"updates": mapKeys(body)})
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Put("/{id}/entrypoint", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				EntryPointJar *string `json:"entryPointJar"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			data, err := svc.SetEntryPoint(r.Context(), chi.URLParam(r, "id"), body.EntryPointJar)
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			templateAudit(r, "update", chi.URLParam(r, "id"), map[string]any{"field": "entryPointJar", "value": body.EntryPointJar})
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.delete")).Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			name, _ := d.q().GetTemplateNameByID(r.Context(), id)
			if err := svc.Delete(r.Context(), id); err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			templateAudit(r, "delete", id, map[string]any{"templateName": name})
			respond.Success(w, nil)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Post("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
			handleTemplateUploadFiles(w, r, svc, templateAudit)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Post("/{id}/files/extract-zip", func(w http.ResponseWriter, r *http.Request) {
			handleTemplateExtractZip(w, r, svc, templateAudit)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.read")).Get("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.GetFiles(r.Context(), chi.URLParam(r, "id"))
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.read")).Get("/{id}/files/*", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			filePath := strings.TrimPrefix(chi.URLParam(r, "*"), "/")
			if strings.HasSuffix(filePath, "/content") {
				filePath = strings.TrimSuffix(filePath, "/content")
				data, err := svc.ReadFileContent(r.Context(), id, filePath)
				if err != nil {
					handleTemplateServiceErr(w, err)
					return
				}
				respond.Success(w, data)
				return
			}
			if filePath == "" {
				respond.Error(w, http.StatusBadRequest, "INVALID_PATH", "File path required")
				return
			}
			full, err := svc.GetDownloadPath(r.Context(), id, filePath)
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", contentDispositionAttachment(filepath.Base(full)))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
			http.ServeFile(w, r, full)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Put("/{id}/files/*", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			filePath := strings.TrimPrefix(chi.URLParam(r, "*"), "/")
			if !strings.HasSuffix(filePath, "/content") {
				respond.Error(w, http.StatusBadRequest, "INVALID_PATH", "File path required")
				return
			}
			filePath = strings.TrimSuffix(filePath, "/content")
			var body struct {
				Content string `json:"content"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			data, err := svc.WriteFileContent(r.Context(), id, filePath, body.Content)
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			templateAudit(r, "update", id, map[string]any{"editedFile": data["path"], "contentSize": data["size"]})
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Delete("/{id}/files/*", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			filePath := strings.TrimPrefix(chi.URLParam(r, "*"), "/")
			if filePath == "" {
				respond.Error(w, http.StatusBadRequest, "INVALID_PATH", "File path required")
				return
			}
			if err := svc.DeleteFile(r.Context(), id, filePath); err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			templateAudit(r, "delete_file", id, map[string]any{"deletedPath": filePath})
			respond.Success(w, nil)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Post("/{id}/files/move", func(w http.ResponseWriter, r *http.Request) {
			sourcePath, destPath, ok := decodeMovePaths(w, r)
			if !ok {
				return
			}
			id := chi.URLParam(r, "id")
			if err := svc.MoveFile(r.Context(), id, sourcePath, destPath); err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			templateAudit(r, "move_file", id, map[string]any{"sourcePath": sourcePath, "destPath": destPath})
			respond.Success(w, nil)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Post("/{id}/files/copy", func(w http.ResponseWriter, r *http.Request) {
			sourcePath, destPath, ok := decodeMovePaths(w, r)
			if !ok {
				return
			}
			id := chi.URLParam(r, "id")
			if err := svc.CopyFile(r.Context(), id, sourcePath, destPath); err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			templateAudit(r, "copy_file", id, map[string]any{"sourcePath": sourcePath, "destPath": destPath})
			respond.Success(w, nil)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.read")).Post("/{id}/files/download-zip", func(w http.ResponseWriter, r *http.Request) {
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
			id := chi.URLParam(r, "id")
			name, rc, size, err := svc.CompressPathsStream(r.Context(), id, body.Paths)
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			defer func() { _ = rc.Close() }()
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Disposition", contentDispositionAttachment(name))
			if size >= 0 {
				w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
			}
			_, _ = io.Copy(w, rc)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Post("/{id}/files/folder", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Path string `json:"path"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if strings.TrimSpace(body.Path) == "" {
				validationFailed(w)
				return
			}
			if err := svc.CreateFolder(r.Context(), chi.URLParam(r, "id"), body.Path); err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			respond.Success(w, nil)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.read")).Get("/{id}/manifest", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.GetManifest(r.Context(), chi.URLParam(r, "id"))
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.read")).Get("/{id}/sync-status", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.GetSyncStatus(r.Context(), chi.URLParam(r, "id"))
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.read")).Get("/{id}/drift", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.GetDrift(r.Context(), chi.URLParam(r, "id"))
			if err != nil {
				handleTemplateServiceErr(w, err)
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Post("/{id}/rollout-stale", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var body struct {
				Mode string `json:"mode"`
			}
			if r.Body != nil {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
					validationFailed(w)
					return
				}
			}
			mode := strings.ToLower(strings.TrimSpace(body.Mode))
			if mode == "" {
				mode = "gradual"
			}
			if mode != "gradual" && mode != "full" {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "mode must be gradual or full")
				return
			}
			if d.Groups == nil {
				respond.Error(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Groups service unavailable")
				return
			}
			drift, svcErr := svc.GetDrift(r.Context(), id)
			if svcErr != nil {
				handleTemplateServiceErr(w, svcErr)
				return
			}

			p := principal(r)
			userID := ""
			if p != nil {
				userID = p.UserID
			}

			result := templatessvc.RolloutStaleResult{
				TriggeredGroups: make([]templatessvc.RolloutStaleGroupResult, 0),
				SkippedGroups:   make([]templatessvc.RolloutStaleGroupResult, 0),
			}
			for _, g := range drift.Groups {
				if !g.IsStale {
					continue
				}
				if g.RolloutActive {
					result.SkippedGroups = append(result.SkippedGroups, templatessvc.RolloutStaleGroupResult{
						GroupID:   g.GroupID,
						GroupName: g.GroupName,
						Reason:    "rollout_active",
					})
					continue
				}
				if d.ServersAccess != nil && userID != "" {
					allowed, accessErr := d.ServersAccess.CanAccessGroup(r.Context(), userID, g.GroupID, serverssvc.AccessOperator)
					if accessErr != nil || !allowed {
						result.SkippedGroups = append(result.SkippedGroups, templatessvc.RolloutStaleGroupResult{
							GroupID:   g.GroupID,
							GroupName: g.GroupName,
							Reason:    "permission_denied",
						})
						continue
					}
				}
				var (
					startResMode = mode
					rErr         *common.ServiceError
					needsSync    bool
					syncJobID    string
					jobID        string
				)
				if mode == "full" {
					res, err := d.Groups.StartFullRollout(r.Context(), g.GroupID, userID)
					rErr = err
					needsSync = res.NeedsSync
					syncJobID = res.SyncJobID
					jobID = res.JobID
				} else {
					res, err := d.Groups.StartGradualRollout(r.Context(), g.GroupID)
					rErr = err
					needsSync = res.NeedsSync
					syncJobID = res.SyncJobID
					jobID = res.JobID
				}
				if rErr != nil {
					result.SkippedGroups = append(result.SkippedGroups, templatessvc.RolloutStaleGroupResult{
						GroupID:   g.GroupID,
						GroupName: g.GroupName,
						Reason:    rErr.Message,
					})
					continue
				}
				result.TriggeredGroups = append(result.TriggeredGroups, templatessvc.RolloutStaleGroupResult{
					GroupID:   g.GroupID,
					GroupName: g.GroupName,
					Mode:      startResMode,
					NeedsSync: needsSync,
					SyncJobID: syncJobID,
					JobID:     jobID,
				})
			}

			templateAudit(r, "rollout_stale", id, map[string]any{
				"mode":           mode,
				"triggeredCount": len(result.TriggeredGroups),
				"skippedCount":   len(result.SkippedGroups),
			})
			respond.Success(w, result)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Post("/{id}/sync", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				SyncAll bool     `json:"syncAll"`
				NodeIDs []string `json:"nodeIds"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			id := chi.URLParam(r, "id")
			if !body.SyncAll && len(body.NodeIDs) == 0 {
				respond.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "Either syncAll or nodeIds must be provided")
				return
			}
			if d.Jobs == nil {
				respond.Error(w, http.StatusInternalServerError, "JOB_CREATE_FAILED", "Failed to queue template sync job")
				return
			}
			payload := jobs.TemplateSyncArgs{TemplateID: id, NodeIDs: body.NodeIDs}
			resourceType := "template"
			job, err := jobs.Enqueue(r.Context(), d.Jobs, db.JobTypeTEMPLATESYNC, payload, jobs.DispatchOptions{
				ResourceType: &resourceType,
				ResourceID:   &id,
				CreatedBy:    createdBy(r),
			})
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "JOB_CREATE_FAILED", "Failed to queue template sync job")
				return
			}
			nodeIDs := any(body.NodeIDs)
			if body.SyncAll {
				nodeIDs = "all"
			}
			templateAudit(r, "sync", id, map[string]any{"syncAll": body.SyncAll, "nodeIds": nodeIDs, "jobId": job.ID})
			respond.Success(w, map[string]any{"jobId": job.ID})
		})
	})
}

func createdBy(r *http.Request) *string {
	if p := principal(r); p != nil {
		return &p.UserID
	}
	return nil
}

func parseTemplateMultipartForm(w http.ResponseWriter, r *http.Request, errCode string) bool {
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, templatessvc.MaxTemplateSize+templateMultipartFrameBuffer)
	}
	if err := r.ParseMultipartForm(templateMultipartMemoryLimit); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respond.Error(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Upload exceeds maximum allowed size")
			return false
		}
		respond.Error(w, http.StatusBadRequest, errCode, "Failed to parse upload")
		return false
	}
	return true
}

func handleTemplateUploadFiles(w http.ResponseWriter, r *http.Request, svc *templatessvc.Service, auditFn func(*http.Request, string, string, map[string]any)) {
	defer cleanupMultipartForm(r)
	id := chi.URLParam(r, "id")
	if !parseTemplateMultipartForm(w, r, "UPLOAD_ERROR") {
		return
	}
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		respond.Error(w, http.StatusBadRequest, "NO_FILES", "No files provided")
		return
	}
	if len(files) > templatessvc.MaxFilesPerUpload {
		respond.Error(w, http.StatusBadRequest, "FILE_COUNT_LIMIT", "Too many files in a single upload")
		return
	}
	staging, err := templatessvc.StagingDirForUpload(id)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to stage upload")
		return
	}
	defer func() { _ = os.RemoveAll(staging) }()

	uploaded := make([]templatessvc.UploadedFile, 0, len(files))
	names := make([]string, 0, len(files))
	for _, header := range files {
		src, err := header.Open()
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to read uploaded file")
			return
		}
		out, err := os.CreateTemp(staging, "upload-*")
		if err != nil {
			_ = src.Close()
			respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to stage uploaded file")
			return
		}
		dest := out.Name()
		written, copyErr := io.Copy(out, io.LimitReader(src, templatessvc.MaxFileSize+1))
		closeOutErr := out.Close()
		_ = src.Close()
		if copyErr != nil || closeOutErr != nil {
			respond.Error(w, http.StatusInternalServerError, "UPLOAD_ERROR", "Failed to stage uploaded file")
			return
		}
		if written > templatessvc.MaxFileSize {
			respond.Error(w, http.StatusBadRequest, "FILE_TOO_LARGE", "Uploaded file exceeds maximum allowed size")
			return
		}
		uploaded = append(uploaded, templatessvc.UploadedFile{TempPath: dest, OriginalName: header.Filename})
		names = append(names, header.Filename)
	}
	var relativePaths []string
	if raw := r.FormValue("relativePaths"); raw != "" {
		_ = json.Unmarshal([]byte(raw), &relativePaths)
	}
	result, svcErr := svc.UploadFiles(r.Context(), id, uploaded, templatessvc.UploadOptions{
		TargetPath: r.FormValue("targetPath"), RelativePaths: relativePaths,
	})
	if svcErr != nil {
		handleTemplateServiceErr(w, svcErr)
		return
	}
	auditFn(r, "upload", id, map[string]any{"uploadedFiles": names, "targetPath": r.FormValue("targetPath")})
	respond.Success(w, result)
}

func handleTemplateExtractZip(w http.ResponseWriter, r *http.Request, svc *templatessvc.Service, auditFn func(*http.Request, string, string, map[string]any)) {
	defer cleanupMultipartForm(r)
	id := chi.URLParam(r, "id")
	if !parseTemplateMultipartForm(w, r, "EXTRACT_ERROR") {
		return
	}
	file, header, err := r.FormFile("zipFile")
	if err != nil {
		respond.Error(w, http.StatusBadRequest, "NO_FILE", "No ZIP file provided")
		return
	}
	defer func() { _ = file.Close() }()
	staging, err := templatessvc.StagingDirForUpload(id)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "EXTRACT_ERROR", "Failed to stage upload")
		return
	}
	defer func() { _ = os.RemoveAll(staging) }()

	out, err := os.CreateTemp(staging, "zip-*.zip")
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "EXTRACT_ERROR", "Failed to stage ZIP")
		return
	}
	zipPath := out.Name()
	written, copyErr := io.Copy(out, io.LimitReader(file, templatessvc.MaxTemplateSize+1))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		respond.Error(w, http.StatusInternalServerError, "EXTRACT_ERROR", "Failed to stage ZIP")
		return
	}
	if written > templatessvc.MaxTemplateSize {
		respond.Error(w, http.StatusBadRequest, "SIZE_LIMIT", "ZIP file exceeds maximum allowed size")
		return
	}
	clearExisting := r.FormValue("clearExisting") == "true"
	result, svcErr := svc.ExtractZip(r.Context(), id, zipPath, clearExisting)
	if svcErr != nil {
		handleTemplateServiceErr(w, svcErr)
		return
	}
	auditFn(r, "extract_zip", id, map[string]any{"zipFileName": header.Filename, "clearExisting": clearExisting, "extractedFiles": result.FileCount})
	respond.Success(w, result)
}

func restCreateTemplateInput(body map[string]any) (templatessvc.CreateInput, bool) {
	name, _ := body["name"].(string)
	if strings.TrimSpace(name) == "" {
		return templatessvc.CreateInput{}, false
	}
	cfg, ok := body["defaultConfig"].(map[string]any)
	if !ok {
		return templatessvc.CreateInput{}, false
	}
	mem, okMem := cfg["memory"].(float64)
	if !okMem || mem < 512 {
		return templatessvc.CreateInput{}, false
	}
	input := templatessvc.CreateInput{Name: name, DefaultConfig: cfg}
	if v, ok := body["description"].(string); ok {
		input.Description = &v
	}
	if v, ok := body["serverSoftware"].(string); ok {
		input.ServerSoftware = v
	}
	if v, ok := body["minecraftVersion"].(string); ok {
		input.MinecraftVersion = v
	}
	if v, ok := body["category"].(string); ok {
		input.Category = v
	}
	if v, ok := body["type"].(string); ok {
		input.Type = v
	}
	if v, ok := body["version"].(string); ok {
		input.Version = v
	}
	if arr, ok := body["allowedNodeIds"].([]any); ok {
		for _, item := range arr {
			if s, ok := item.(string); ok {
				input.AllowedNodeIDs = append(input.AllowedNodeIDs, s)
			}
		}
	}
	return input, true
}

func restUpdateTemplateInput(body map[string]any) (templatessvc.UpdateInput, bool) {
	input := templatessvc.UpdateInput{}
	if v, ok := body["name"].(string); ok {
		input.Name = &v
	}
	if v, ok := body["description"].(string); ok {
		input.Description = &v
	}
	if v, ok := body["serverSoftware"].(string); ok {
		input.ServerSoftware = &v
	}
	if v, ok := body["minecraftVersion"].(string); ok {
		input.MinecraftVersion = &v
	}
	if v, ok := body["category"].(string); ok {
		input.Category = &v
	}
	if v, ok := body["type"].(string); ok {
		input.Type = &v
	}
	if v, ok := body["version"].(string); ok {
		input.Version = &v
	}
	if arr, ok := body["allowedNodeIds"].([]any); ok {
		input.SetAllowedNodes = true
		for _, item := range arr {
			if s, ok := item.(string); ok {
				input.AllowedNodeIDs = append(input.AllowedNodeIDs, s)
			}
		}
	}
	if cfg, ok := body["defaultConfig"].(map[string]any); ok {
		input.DefaultConfig = cfg
	}
	return input, true
}

func mapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
