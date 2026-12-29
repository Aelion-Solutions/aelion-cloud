// deployment.go ports backend/services/templates/deployment.ts.
package templates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	syncAckTimeout          = 5 * time.Second
	templateSyncWaitTimeout = 30 * time.Minute
	syncPollInterval        = 2 * time.Second
	syncCheckInterval       = 10 * time.Second
	templateReconcileMaxAge = 90 * time.Second
)

// AssertTemplateAccessibleOnNode validates daemon pull access.
func (s *Service) AssertTemplateAccessibleOnNode(ctx context.Context, templateID, nodeID string) *common.ServiceError {
	if baseID, _, ok := ParseRevisionID(templateID); ok {
		templateID = baseID
	}
	allowedRaw, err := s.q.GetTemplateAllowedNodeIDs(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return common.Err("Template not found", "NOT_FOUND")
	}
	allowed := common.StringsFromJSON(allowedRaw)
	if len(allowed) > 0 && !containsString(allowed, nodeID) {
		return common.Err("Template is not allowed on this node", "TEMPLATE_NODE_RESTRICTED")
	}
	if _, err := s.q.GetTemplateNodeSync(ctx, db.GetTemplateNodeSyncParams{TemplateID: templateID, NodeID: nodeID}); errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Template is not assigned to this node", "TEMPLATE_NOT_ON_NODE")
	} else if err != nil {
		return common.Err("Template is not assigned to this node", "TEMPLATE_NOT_ON_NODE")
	}
	return nil
}

// SyncToNodes starts background sync on the given nodes.
func (s *Service) SyncToNodes(ctx context.Context, templateID string, nodeIDs []string) (SyncStartResult, *common.ServiceError) {
	template, err := s.q.GetTemplateByID(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return SyncStartResult{}, common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return SyncStartResult{}, common.Err("Failed to sync template", "SYNC_ERROR")
	}
	manifest, buildErr := s.buildManifest(template)
	if buildErr != nil {
		return SyncStartResult{}, common.Err("Failed to build template manifest", "MANIFEST_ERROR")
	}
	fileCount := 0
	for _, f := range manifest.Files {
		if f.GetIsDirectory() {
			continue
		}
		fileCount++
	}
	if fileCount == 0 {
		return SyncStartResult{}, common.Err("Template has no files to sync. Upload files to the template first.", "MANIFEST_EMPTY")
	}
	if _, err := BuildTemplateArchive(templateID, manifest.Checksum); err != nil {
		s.log.Warn("failed to build template archive", "templateId", templateID, "error", err)
	}
	if template.Checksum == nil || *template.Checksum != manifest.Checksum {
		_ = s.q.UpdateTemplateChecksum(ctx, db.UpdateTemplateChecksumParams{
			ID: templateID, Checksum: &manifest.Checksum, TotalSize: manifest.TotalSize, FileCount: int32(len(manifest.Files)),
		})
	}

	started := make([]string, 0)
	failed := make([]SyncNodeFailure, 0)
	for _, nodeID := range nodeIDs {
		if !s.nodes.IsNodeConnected(nodeID) {
			msg := "Node not connected"
			s.updateSyncStatus(ctx, templateID, nodeID, db.TemplateSyncStateERROR, nil, &msg)
			failed = append(failed, SyncNodeFailure{NodeID: nodeID, Error: msg})
			continue
		}
		checksum := manifest.Checksum
		s.updateSyncStatus(ctx, templateID, nodeID, db.TemplateSyncStateSYNCING, &checksum, nil)
		req := &types.SyncTemplateRequest{
			TemplateId:      templateID,
			Manifest:        manifest,
			ArchiveChecksum: &checksum,
		}
		result := s.nodes.RequestNodeControl(ctx, nodeID, controls.SyncTemplate(req), syncAckTimeout, false)
		if result != nil && result.Success {
			started = append(started, nodeID)
		} else {
			msg := "Failed to start template sync"
			if result != nil && result.Error != "" {
				msg = result.Error
			}
			s.updateSyncStatus(ctx, templateID, nodeID, db.TemplateSyncStateERROR, nil, &msg)
			failed = append(failed, SyncNodeFailure{NodeID: nodeID, Error: msg})
		}
	}
	return SyncStartResult{Started: started, Failed: failed}, nil
}

// SyncToAllNodes syncs to all connected nodes respecting allowedNodeIds.
func (s *Service) SyncToAllNodes(ctx context.Context, templateID string) (SyncStartResult, *common.ServiceError) {
	allowedRaw, err := s.q.GetTemplateAllowedNodeIDs(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return SyncStartResult{}, common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return SyncStartResult{}, common.Err("Failed to sync template", "SYNC_ERROR")
	}
	allowed := common.StringsFromJSON(allowedRaw)
	connected := s.nodes.ConnectedNodeIDs()
	if len(connected) == 0 {
		return SyncStartResult{}, common.Err("No online nodes available", "NO_NODES")
	}
	nodeIDs := connected
	if len(allowed) > 0 {
		filtered := make([]string, 0)
		for _, id := range connected {
			if containsString(allowed, id) {
				filtered = append(filtered, id)
			}
		}
		nodeIDs = filtered
	}
	if len(nodeIDs) == 0 {
		if len(allowed) > 0 {
			return SyncStartResult{}, common.Err("No online nodes from the allowed list", "NO_ALLOWED_NODES")
		}
		return SyncStartResult{}, common.Err("No online nodes available", "NO_NODES")
	}
	return s.SyncToNodes(ctx, templateID, nodeIDs)
}

// WaitForTemplateSync polls until nodes are synced or error.
func (s *Service) WaitForTemplateSync(ctx context.Context, templateID string, nodeIDs []string, timeout time.Duration) (SyncWaitResult, *common.ServiceError) {
	if len(nodeIDs) == 0 {
		return SyncWaitResult{}, nil
	}
	if timeout <= 0 {
		timeout = templateSyncWaitTimeout
	}
	deadline := time.Now().Add(timeout)
	lastCheck := time.Now()
	for time.Now().Before(deadline) {
		rows, err := s.q.ListTemplateNodeSyncForNodes(ctx, db.ListTemplateNodeSyncForNodesParams{
			TemplateID: templateID,
			Column2:    nodeIDs,
		})
		if err != nil {
			return SyncWaitResult{}, common.Err("Template sync timed out", "SYNC_TIMEOUT")
		}
		byNode := make(map[string]db.TemplateNodeSync, len(rows))
		for _, row := range rows {
			byNode[row.NodeID] = row
		}
		pending := 0
		for _, nodeID := range nodeIDs {
			row, ok := byNode[nodeID]
			if !ok || !isSyncOver(row.Status) {
				pending++
			}
		}
		if pending == 0 {
			synced := make([]string, 0)
			failed := make([]SyncNodeFailure, 0)
			for _, nodeID := range nodeIDs {
				row := byNode[nodeID]
				switch row.Status {
				case db.TemplateSyncStateSYNCED, db.TemplateSyncStateOUTDATED:
					synced = append(synced, nodeID)
				case db.TemplateSyncStateERROR:
					msg := "Sync failed"
					if row.ErrorMessage != nil {
						msg = *row.ErrorMessage
					}
					failed = append(failed, SyncNodeFailure{NodeID: nodeID, Error: msg})
				}
			}
			if len(failed) > 0 {
				return SyncWaitResult{}, common.Err(failed[0].Error, "SYNC_FAILED")
			}
			return SyncWaitResult{Synced: synced, Failed: failed}, nil
		}
		// The node's final report can get lost, so ask it now and then.
		if time.Since(lastCheck) >= syncCheckInterval {
			lastCheck = time.Now()
			for _, row := range byNode {
				s.settleFinishedSync(ctx, row)
			}
		}
		select {
		case <-ctx.Done():
			return SyncWaitResult{}, common.Err("Template sync timed out", "SYNC_TIMEOUT")
		case <-time.After(syncPollInterval):
		}
	}
	for _, nodeID := range nodeIDs {
		row, err := s.q.GetTemplateNodeSync(ctx, db.GetTemplateNodeSyncParams{TemplateID: templateID, NodeID: nodeID})
		if err != nil || isSyncOver(row.Status) {
			continue
		}
		msg := "Template sync timed out"
		s.updateSyncStatus(ctx, templateID, nodeID, db.TemplateSyncStateERROR, nil, &msg)
	}
	return SyncWaitResult{}, common.Err("Template sync timed out", "SYNC_TIMEOUT")
}

// isSyncOver reports whether a node is done with a sync. OUTDATED means that it got
// the files and that the template was edited afterwards.
func isSyncOver(status db.TemplateSyncState) bool {
	return status == db.TemplateSyncStateSYNCED || status == db.TemplateSyncStateOUTDATED || status == db.TemplateSyncStateERROR
}

// markSynced stores that a node has the files with this checksum. The template may
// have been edited while they were sent.
func (s *Service) markSynced(ctx context.Context, templateID, nodeID, checksum string) {
	status := db.TemplateSyncStateSYNCED
	if current, err := s.q.GetTemplateChecksum(ctx, templateID); err == nil && current != nil && *current != "" && *current != checksum {
		status = db.TemplateSyncStateOUTDATED
	}
	s.updateSyncStatus(ctx, templateID, nodeID, status, &checksum, nil)
}

// settleFinishedSync marks a sync as done when the node already has the files.
func (s *Service) settleFinishedSync(ctx context.Context, row db.TemplateNodeSync) bool {
	if row.Status != db.TemplateSyncStateSYNCING || row.Checksum == nil || *row.Checksum == "" {
		return false
	}
	exists, outdated := s.checkCachedTemplate(ctx, row.TemplateID, row.NodeID, *row.Checksum)
	if !exists || outdated {
		return false
	}
	s.markSynced(ctx, row.TemplateID, row.NodeID, *row.Checksum)
	return true
}

// SettleFinishedSyncs repairs sync rows that still say "syncing" although the node
// has the files, for example after a panel restart.
func (s *Service) SettleFinishedSyncs(ctx context.Context, templateID string, nodeIDs []string) {
	rows, err := s.q.ListTemplateNodeSyncForNodes(ctx, db.ListTemplateNodeSyncForNodesParams{TemplateID: templateID, Column2: nodeIDs})
	if err != nil {
		return
	}
	for _, row := range rows {
		s.settleFinishedSync(ctx, row)
	}
}

// CheckSync asks the daemon whether the template cache matches checksum.
func (s *Service) CheckSync(ctx context.Context, templateID, nodeID string, expectedChecksum *string) (bool, bool, *common.ServiceError) {
	template, err := s.q.GetTemplateChecksum(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, true, common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return false, true, common.Err("Failed to check sync status", "CHECK_ERROR")
	}
	checksum := ""
	if expectedChecksum != nil {
		checksum = *expectedChecksum
	} else if template != nil {
		checksum = *template
	}
	exists, outdated := s.checkCachedTemplate(ctx, templateID, nodeID, checksum)
	return exists, outdated, nil
}

// checkCachedTemplate asks the node about a template it cached under cacheID.
func (s *Service) checkCachedTemplate(ctx context.Context, cacheID, nodeID, checksum string) (exists, outdated bool) {
	req := &types.CheckTemplateRequest{TemplateId: cacheID, Checksum: checksum}
	result := s.nodes.RequestNodeControl(ctx, nodeID, controls.CheckTemplate(req), 0, false)
	if result == nil || !result.Success || len(result.Data) == 0 {
		return false, true
	}
	var payload types.CheckTemplateResponse
	opts := protojson.UnmarshalOptions{DiscardUnknown: true}
	if err := opts.Unmarshal(result.Data, &payload); err != nil {
		var legacy map[string]any
		if json.Unmarshal(result.Data, &legacy) == nil {
			exists, _ := legacy["exists"].(bool)
			inSync, _ := legacy["inSync"].(bool)
			if !inSync {
				inSync, _ = legacy["in_sync"].(bool)
			}
			return exists, exists && !inSync
		}
		return false, true
	}
	return payload.Exists, payload.Exists && !payload.InSync
}

// EnsureSynced syncs the template to a node when needed.
func (s *Service) EnsureSynced(ctx context.Context, templateID, nodeID string, timeout time.Duration) *common.ServiceError {
	template, err := s.q.GetTemplateChecksum(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return common.Err("Failed to ensure template sync", "ENSURE_SYNC_ERROR")
	}
	nodeSync, err := s.q.GetTemplateNodeSync(ctx, db.GetTemplateNodeSyncParams{TemplateID: templateID, NodeID: nodeID})
	expected := ""
	if template != nil {
		expected = *template
	}
	if err == nil && nodeSync.Status == db.TemplateSyncStateSYNCED && expected != "" && nodeSync.Checksum != nil && *nodeSync.Checksum == expected {
		return nil
	}
	if err == nil && nodeSync.Status == db.TemplateSyncStateSYNCING {
		if _, waitErr := s.WaitForTemplateSync(ctx, templateID, []string{nodeID}, timeout); waitErr != nil {
			return waitErr
		}
		return nil
	}
	exists, outdated, checkErr := s.CheckSync(ctx, templateID, nodeID, nil)
	if checkErr != nil {
		return checkErr
	}
	if !exists || outdated {
		start, syncErr := s.SyncToNodes(ctx, templateID, []string{nodeID})
		if syncErr != nil {
			return syncErr
		}
		if len(start.Failed) > 0 {
			return common.Err(start.Failed[0].Error, "SYNC_FAILED")
		}
		if len(start.Started) == 0 {
			return common.Err("Failed to start template sync", "SYNC_FAILED")
		}
		if _, waitErr := s.WaitForTemplateSync(ctx, templateID, []string{nodeID}, timeout); waitErr != nil {
			return waitErr
		}
	}
	return nil
}

// HandleTemplateSyncProgress updates sync rows from daemon progress events.
func (s *Service) HandleTemplateSyncProgress(ctx context.Context, templateID, nodeID, stage string, message *string) {
	if revisionTemplateID, _, ok := ParseRevisionID(templateID); ok {
		s.handleRevisionSyncProgress(templateID, revisionTemplateID, nodeID, stage, message)
		return
	}
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "complete":
		s.finalizeTemplateSyncComplete(ctx, templateID, nodeID)
		return
	case "error", "failed":
		msg := "Sync failed"
		if message != nil {
			msg = *message
		}
		s.updateSyncStatus(ctx, templateID, nodeID, db.TemplateSyncStateERROR, nil, &msg)
		return
	default:
		_ = s.q.UpdateTemplateNodeSyncProgress(ctx, db.UpdateTemplateNodeSyncProgressParams{
			TemplateID: templateID, NodeID: nodeID, ErrorMessage: message,
		})
		s.NotifyChanged(templateID)
	}
}

func (s *Service) finalizeTemplateSyncComplete(ctx context.Context, templateID, nodeID string) {
	templateChecksum, _ := s.q.GetTemplateChecksum(ctx, templateID)
	nodeSync, _ := s.q.GetTemplateNodeSync(ctx, db.GetTemplateNodeSyncParams{TemplateID: templateID, NodeID: nodeID})
	expected := ""
	if nodeSync.Checksum != nil && *nodeSync.Checksum != "" {
		expected = *nodeSync.Checksum
	} else if templateChecksum != nil {
		expected = *templateChecksum
	}
	for attempt := 1; attempt <= 3; attempt++ {
		exists, outdated, _ := s.CheckSync(ctx, templateID, nodeID, &expected)
		if exists && !outdated {
			s.markSynced(ctx, templateID, nodeID, expected)
			return
		}
		if exists && outdated {
			msg := "Template checksum mismatch after sync"
			s.updateSyncStatus(ctx, templateID, nodeID, db.TemplateSyncStateERROR, nil, &msg)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
	s.markSynced(ctx, templateID, nodeID, expected)
}

func (s *Service) updateSyncStatus(ctx context.Context, templateID, nodeID string, status db.TemplateSyncState, checksum *string, errMsg *string) {
	var syncedAt *time.Time
	if status == db.TemplateSyncStateSYNCED {
		now := time.Now()
		syncedAt = &now
	}
	row, err := s.q.GetTemplateNodeSync(ctx, db.GetTemplateNodeSyncParams{TemplateID: templateID, NodeID: nodeID})
	finalChecksum := checksum
	if err == nil && finalChecksum == nil {
		finalChecksum = row.Checksum
	}
	_ = s.q.UpsertTemplateNodeSync(ctx, db.UpsertTemplateNodeSyncParams{
		ID:           store.NewID(),
		TemplateID:   templateID,
		NodeID:       nodeID,
		Status:       status,
		Checksum:     finalChecksum,
		ErrorMessage: errMsg,
		SyncedAt:     syncedAt,
	})
	s.NotifyChanged(templateID)
}

type scanFlightCall struct {
	wg  sync.WaitGroup
	res ScanResult
	err error
}

type scanSingleflight struct {
	mu    sync.Mutex
	calls map[string]*scanFlightCall
}

func (g *scanSingleflight) do(key string, fn func() (ScanResult, error)) (ScanResult, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*scanFlightCall)
	}
	if c, ok := g.calls[key]; ok {
		g.mu.Unlock()
		c.wg.Wait()
		return c.res, c.err
	}
	c := &scanFlightCall{}
	c.wg.Add(1)
	g.calls[key] = c
	g.mu.Unlock()

	c.res, c.err = fn()
	c.wg.Done()

	g.mu.Lock()
	delete(g.calls, key)
	g.mu.Unlock()
	return c.res, c.err
}

var scanTemplateFlight scanSingleflight

func (s *Service) buildManifest(template db.Template) (*types.TemplateManifest, error) {
	templatePath := filepath.Join(StorageDir, template.ID)
	if _, err := os.Stat(templatePath); err != nil {
		return nil, fmt.Errorf("template directory not found")
	}
	scan, err := scanTemplateFlight.do(templatePath, func() (ScanResult, error) {
		return ScanTemplateDirectory(template.ID)
	})
	if err != nil {
		return nil, err
	}
	return manifestFromFiles(template, scan.Files, scan.TotalSize, scan.Checksum), nil
}

func manifestFromFiles(template db.Template, fileList []FileMeta, totalSize int64, checksum string) *types.TemplateManifest {
	files := make([]*types.TemplateFile, 0, len(fileList))
	for _, f := range fileList {
		tf := &types.TemplateFile{
			Path:     f.Path,
			Size:     f.Size,
			Checksum: f.Checksum,
		}
		if f.UploadedAt != "" {
			tf.UploadedAt = &f.UploadedAt
		}
		if f.IsDirectory {
			isDir := true
			tf.IsDirectory = &isDir
		}
		files = append(files, tf)
	}
	manifest := &types.TemplateManifest{
		TemplateId:   template.ID,
		TemplateName: template.Name,
		Version:      template.MinecraftVersion,
		Files:        files,
		TotalSize:    totalSize,
		Checksum:     checksum,
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if template.EntryPointJar != nil {
		manifest.EntryPointJar = template.EntryPointJar
	}
	return manifest
}

func containsString(slice []string, v string) bool {
	for _, s := range slice {
		if s == v {
			return true
		}
	}
	return false
}

// ReconcileNodeTemplates deletes orphaned cached templates on a node.
func (s *Service) ReconcileNodeTemplates(ctx context.Context, nodeID string) {
	result := s.nodes.RequestNodeControl(ctx, nodeID, controls.ListTemplates(), 0, true)
	if result == nil || !result.Success || len(result.Data) == 0 {
		return
	}
	var list types.ListTemplatesResponse
	if err := protojson.Unmarshal(result.Data, &list); err != nil {
		return
	}
	dbIDs, err := s.q.ListAllTemplateIDs(ctx)
	if err != nil {
		return
	}
	dbSet := make(map[string]struct{}, len(dbIDs))
	for _, id := range dbIDs {
		dbSet[id] = struct{}{}
	}
	for _, entry := range list.Templates {
		tid := entry.GetTemplateId()
		if tid == "" {
			continue
		}
		if templateID, revision, ok := ParseRevisionID(tid); ok {
			if _, known := dbSet[templateID]; known {
				if _, err := s.SavedRevision(templateID, revision); err == nil {
					continue
				}
			}
		}
		if _, ok := dbSet[tid]; !ok {
			s.nodes.RequestNodeControl(ctx, nodeID, controls.DeleteTemplate(tid), 0, true)
			continue
		}
		s.SettleFinishedSyncs(ctx, tid, []string{nodeID})
	}
}
