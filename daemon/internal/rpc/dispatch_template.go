package rpc

//UNTESTED: Handlers delegate to template.Default and provision.Default singletons,
// and handleApplyTemplate/handleSyncTemplate perform network I/O.
// Testable after extracting TemplateManager and HTTPClient interfaces.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/provision"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/snapshot"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const maxTemplateDownloadFileBytes = 500 * 1024 * 1024

func handleSyncTemplate(ev *services.ControlEvent_SyncTemplate, dc *DispatchContext, respond respondFn) {
	data := ev.SyncTemplate
	manifest := protoManifestToCached(data.GetManifest())
	if strings.TrimSpace(manifest.TemplateID) == "" && strings.TrimSpace(data.GetTemplateId()) != "" {
		manifest.TemplateID = strings.TrimSpace(data.GetTemplateId())
	}
	if strings.TrimSpace(manifest.TemplateID) == "" {
		respond(false, "template id is required", nil)
		return
	}
	if !template.IsValidTemplateID(strings.TrimSpace(manifest.TemplateID)) {
		respond(false, "invalid template id", nil)
		return
	}
	respond(true, "", nil)
	go runTemplateSyncBackground(dc, data, manifest)
}

func handleCheckTemplate(ev *services.ControlEvent_CheckTemplate, respond respondFn) {
	exists := template.Default.HasTemplate(ev.CheckTemplate.GetTemplateId())
	if !exists {
		respond(true, "", &cloudv2.CheckTemplateResponse{Exists: false, InSync: false})
	} else {
		outdated := template.Default.IsOutdated(ev.CheckTemplate.GetTemplateId(), ev.CheckTemplate.GetChecksum())
		respond(true, "", &cloudv2.CheckTemplateResponse{Exists: true, InSync: !outdated})
	}
}

func handleListTemplates(respond respondFn) {
	cached := template.Default.ListCached()
	resp := &cloudv2.ListTemplatesResponse{}
	for _, entry := range cached {
		resp.Templates = append(resp.Templates, &cloudv2.CachedTemplateEntry{
			TemplateId: entry.TemplateID,
			Manifest:   cachedManifestToProto(entry.Manifest),
		})
	}
	respond(true, "", resp)
}

func handleDeleteTemplate(ev *services.ControlEvent_DeleteTemplate, respond respondFn) {
	result := template.Default.DeleteTemplate(ev.DeleteTemplate.GetId())
	if result.Success {
		respond(true, "", nil)
	} else {
		respond(false, result.Error, nil)
	}
}

func handleApplyTemplate(ctx context.Context, ev *services.ControlEvent_ApplyTemplate, dc *DispatchContext, respond respondFn) {
	result, err := applyTemplate(ctx, ev.ApplyTemplate, dc)
	switch {
	case err != nil:
		respond(false, err.Error(), nil)
	case result.success:
		respond(true, "", result.payload)
	default:
		respond(false, result.errMsg, nil)
	}
}

type applyResult struct {
	success bool
	errMsg  string
	payload any
}

func applyTemplate(_ context.Context, req *cloudv2.ApplyTemplateRequest, dc *DispatchContext) (applyResult, error) {
	if err := paths.ValidateResourceID(req.GetServerId()); err != nil {
		return applyResult{success: false, errMsg: "invalid server_id"}, nil
	}
	if !template.IsValidTemplateID(req.GetTemplateId()) {
		return applyResult{success: false, errMsg: "invalid template_id"}, nil
	}
	serverPath := filepath.Join(config.C.Paths.Servers, req.GetServerId())
	emit := func(stage cloudv2.TemplateApplyStage, progress int32, message string, filesProcessed, totalFiles int32) {
		p := &cloudv2.TemplateApplyProgress{
			NodeId: dc.NodeID, ServerId: req.GetServerId(), TemplateId: req.GetTemplateId(),
			Stage: stage, Progress: progress, Message: strPtr(message),
		}
		if filesProcessed > 0 {
			p.FilesProcessed = &filesProcessed
		}
		if totalFiles > 0 {
			p.TotalFiles = &totalFiles
		}
		dc.Push(&services.DaemonEvent{Event: &services.DaemonEvent_TemplateApplyProgress{TemplateApplyProgress: p}})
	}

	emit(cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_PREPARING, 0, "Preparing template apply...", 0, 0)
	wasRunning := false
	for _, id := range server.Default.GetRunningServers() {
		if id == req.GetServerId() {
			wasRunning = true
			break
		}
	}
	if wasRunning {
		emit(cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_STOPPING_SERVER, 10, "Stopping server...", 0, 0)
		if _, err := server.Default.StopServer(req.GetServerId(), true); err != nil {
			emit(cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_FAILED, 0, err.Error(), 0, 0)
			return applyResult{success: false, errMsg: err.Error()}, nil
		}
	}
	if req.GetCreateSnapshot() {
		emit(cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_CREATING_SNAPSHOT, 25, "Creating snapshot...", 0, 0)
		if _, err := snapshot.Default.CreateSnapshot(req.GetServerId(), req.GetServerName(), nil); err != nil {
			emit(cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_FAILED, 0, err.Error(), 0, 0)
			return applyResult{success: false, errMsg: err.Error()}, nil
		}
	}
	emit(cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_APPLYING_FILES, 40, "Applying template files...", 0, 0)
	err := provision.Default.ApplyTemplateToServer(req.GetTemplateId(), serverPath, req.GetOverwriteFiles(), true, func(p provision.TemplateApplyProgress) {
		stage := cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_PREPARING
		switch p.Stage {
		case "applying_files":
			stage = cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_APPLYING_FILES
		case "complete":
			stage = cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_COMPLETE
		}
		emit(stage, int32(p.Progress), p.Message, int32(p.FilesProcessed), int32(p.TotalFiles))
	})
	if err != nil {
		emit(cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_FAILED, 0, err.Error(), 0, 0)
		return applyResult{success: false, errMsg: err.Error()}, nil
	}
	safeEnv := stripAeroProcessEnv(req.GetEnvironment())
	provision.InterpolateServerFiles(serverPath, provision.SetupRequest{
		ServerID: req.GetServerId(), Name: req.GetServerName(), Memory: int(req.GetMemory()),
		Port: int(req.GetPort()), Environment: safeEnv, JvmArgs: req.GetJvmArgs(),
	})
	restarted := false
	if req.GetRestartAfterApply() && wasRunning {
		emit(cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_RESTARTING_SERVER, 90, "Restarting server...", 0, 0)
		_, _ = server.Default.StartServerQueued(server.Info{
			ID: req.GetServerId(), Name: req.GetServerName(), Port: int(req.GetPort()), Memory: int(req.GetMemory()),
			JavaPath: req.GetJavaPath(), JvmArgs: req.GetJvmArgs(), ServerArgs: req.GetServerArgs(),
			Environment: stripAeroProcessEnv(req.GetEnvironment()), RestartOnCrash: req.GetRestartOnCrash(), MaxRestarts: int(req.GetMaxRestarts()),
		})
		restarted = true
	}
	emit(cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_COMPLETE, 100, "Template apply complete", 0, 0)
	return applyResult{success: true, payload: map[string]any{"restarted": restarted}}, nil
}

func protoManifestToCached(m *cloudv2.TemplateManifest) template.CachedTemplateManifest {
	if m == nil {
		return template.CachedTemplateManifest{}
	}
	out := template.CachedTemplateManifest{
		TemplateID: m.GetTemplateId(), TemplateName: m.GetTemplateName(), Version: m.GetVersion(),
		TotalSize: m.GetTotalSize(), Checksum: m.GetChecksum(), GeneratedAt: m.GetGeneratedAt(),
		EntryPointJar: m.GetEntryPointJar(),
	}
	for _, f := range m.GetFiles() {
		out.Files = append(out.Files, template.CachedTemplateFile{
			Path: f.GetPath(), Size: f.GetSize(), Checksum: f.GetChecksum(),
			IsDirectory: f.GetIsDirectory(), MimeType: f.GetMimeType(), UploadedAt: f.GetUploadedAt(),
		})
	}
	return out
}

func cachedManifestToProto(m template.CachedTemplateManifest) *cloudv2.TemplateManifest {
	out := &cloudv2.TemplateManifest{
		TemplateId: m.TemplateID, TemplateName: m.TemplateName, Version: m.Version,
		TotalSize: m.TotalSize, Checksum: m.Checksum, GeneratedAt: m.GeneratedAt,
	}
	if m.EntryPointJar != "" {
		out.EntryPointJar = &m.EntryPointJar
	}
	for _, f := range m.Files {
		file := &cloudv2.TemplateFile{
			Path: f.Path, Size: f.Size, Checksum: f.Checksum,
		}
		if f.IsDirectory {
			v := true
			file.IsDirectory = &v
		}
		if f.MimeType != "" {
			file.MimeType = &f.MimeType
		}
		if f.UploadedAt != "" {
			file.UploadedAt = &f.UploadedAt
		}
		out.Files = append(out.Files, file)
	}
	return out
}

func runTemplateSyncBackground(dc *DispatchContext, data *cloudv2.SyncTemplateRequest, manifest template.CachedTemplateManifest) {
	templateID := manifest.TemplateID
	archiveChecksum := strings.TrimSpace(data.GetArchiveChecksum())

	if archiveChecksum != "" {
		body, statusCode, err := downloadTemplateArchive(dc.BackendURL, dc.NodeID, dc.PrivateKey, templateID)
		if err == nil {
			if statusCode == http.StatusOK {
				result := template.Default.SyncTemplateFromArchive(manifest, body)
				_ = body.Close()
				if result.Success {
					return
				}
				log.Warn("archive template sync failed, falling back to per-file download", "templateId", templateID, "error", result.Error)
			} else {
				_ = body.Close()
				if statusCode != http.StatusNotFound {
					log.Warn("archive download failed", "templateId", templateID, "status", statusCode)
				}
			}
		} else {
			log.Warn("archive download error", "templateId", templateID, "error", err)
		}
	}

	if err := syncTemplateFilesStreaming(dc.BackendURL, dc.NodeID, dc.PrivateKey, templateID, manifest); err != nil {
		template.Default.FailSync(templateID, err.Error())
		return
	}
}

func syncTemplateFilesStreaming(backendURL, nodeID, privateKey, templateID string, manifest template.CachedTemplateManifest) error {
	client, err := newTemplateHTTPClient(120 * time.Second)
	if err != nil {
		return err
	}
	res := template.Default.SyncTemplateStream(manifest, func(relPath string, dst io.Writer) error {
		return downloadTemplateFileToWriter(client, backendURL, nodeID, privateKey, templateID, relPath, dst)
	})
	if !res.Success {
		// SyncTemplateStream already emitted the failure progress event.
		return nil
	}
	return nil
}

func downloadTemplateFileToWriter(client *http.Client, backendURL, nodeID, privateKey, templateID, relPath string, dst io.Writer) error {
	if !template.IsValidTemplateID(templateID) {
		return fmt.Errorf("invalid template id")
	}
	if err := validateTemplatePath(relPath); err != nil {
		return err
	}
	headers, err := buildAuthHeaders(nodeID, privateKey)
	if err != nil {
		return err
	}
	downloadURL := fmt.Sprintf("%s/api/daemon/templates/%s/files?path=%s",
		strings.TrimRight(backendURL, "/"), url.PathEscape(templateID), url.QueryEscape(relPath))
	req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("download failed for %s: %s", relPath, resp.Status)
	}
	n, err := io.Copy(dst, io.LimitReader(resp.Body, maxTemplateDownloadFileBytes+1))
	if err != nil {
		return err
	}
	if n > maxTemplateDownloadFileBytes {
		return fmt.Errorf("template file %s exceeds maximum allowed size", relPath)
	}
	return nil
}

func downloadTemplateArchive(backendURL, nodeID, privateKey, templateID string) (io.ReadCloser, int, error) {
	if !template.IsValidTemplateID(templateID) {
		return nil, 0, fmt.Errorf("invalid template id")
	}
	headers, err := buildAuthHeaders(nodeID, privateKey)
	if err != nil {
		return nil, 0, err
	}
	downloadURL := fmt.Sprintf("%s/api/daemon/templates/%s/archive", strings.TrimRight(backendURL, "/"), url.PathEscape(templateID))
	req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, 0, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client, err := newTemplateHTTPClient(30 * time.Minute)
	if err != nil {
		return nil, 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	return resp.Body, resp.StatusCode, nil
}

func downloadTemplateFiles(backendURL, nodeID, privateKey, templateID string, manifest template.CachedTemplateManifest) (map[string][]byte, error) {
	out := make(map[string][]byte)
	client, err := newTemplateHTTPClient(120 * time.Second)
	if err != nil {
		return nil, err
	}
	for _, f := range manifest.Files {
		if f.IsDirectory {
			continue
		}
		var buf bytes.Buffer
		if err := downloadTemplateFileToWriter(client, backendURL, nodeID, privateKey, templateID, f.Path, &buf); err != nil {
			return nil, err
		}
		out[f.Path] = buf.Bytes()
	}
	return out, nil
}

func validateTemplatePath(path string) error {
	if path == "" {
		return fmt.Errorf("template file path is empty")
	}
	if strings.Contains(path, "..") {
		return fmt.Errorf("template file path contains traversal: %s", path)
	}
	if strings.HasPrefix(path, "/") || strings.HasPrefix(path, "\\") {
		return fmt.Errorf("template file path is absolute: %s", path)
	}
	return nil
}
