package templates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// A saved revision keeps the settings and files of a template as they were at one
// revision, so a group can keep creating servers from the version it runs while
// the template is edited. The settings live in .archives/revisions/<revision>.json
// and point to the archive with the files.
//
// Nodes cache a saved revision like a template of its own, under the ID
// "<templateID>.r<revision>".
const (
	revisionsDirName        = "revisions"
	revisionIDSeparator     = ".r"
	revisionSyncTimeout     = 10 * time.Minute
	revisionSyncPollDefault = time.Second
)

// ErrRevisionNotSaved reports that the files of a template revision were not kept.
var ErrRevisionNotSaved = errors.New("template revision is not saved")

// RevisionID is the ID under which nodes cache a saved template revision.
func RevisionID(templateID string, revision int32) string {
	return templateID + revisionIDSeparator + strconv.Itoa(int(revision))
}

// ParseRevisionID splits an ID made by RevisionID.
func ParseRevisionID(id string) (templateID string, revision int32, ok bool) {
	i := strings.LastIndex(id, revisionIDSeparator)
	if i <= 0 {
		return "", 0, false
	}
	n, err := strconv.ParseInt(id[i+len(revisionIDSeparator):], 10, 32)
	if err != nil || n <= 0 {
		return "", 0, false
	}
	return id[:i], int32(n), true
}

func templateArchiveDir(templateID string) (string, error) {
	if templateID == "" || templateID == "." || strings.Contains(templateID, "..") || strings.ContainsAny(templateID, `/\`+"\x00") {
		return "", errors.New("invalid template id")
	}
	rootAbs, err := filepath.Abs(StorageDir)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(rootAbs, filepath.Base(templateID), ".archives")
	if !strings.HasPrefix(dir, rootAbs+string(filepath.Separator)) {
		return "", errors.New("invalid template path")
	}
	return dir, nil
}

func revisionPath(archiveDir string, revision int32) string {
	return filepath.Join(archiveDir, revisionsDirName, strconv.Itoa(int(revision))+".json")
}

func readSavedRevision(archiveDir string, revision int32) (db.Template, error) {
	raw, err := os.ReadFile(revisionPath(archiveDir, revision))
	if errors.Is(err, os.ErrNotExist) {
		return db.Template{}, ErrRevisionNotSaved
	}
	if err != nil {
		return db.Template{}, err
	}
	var tpl db.Template
	if err := json.Unmarshal(raw, &tpl); err != nil {
		return db.Template{}, err
	}
	if tpl.Checksum == nil || *tpl.Checksum == "" {
		return db.Template{}, ErrRevisionNotSaved
	}
	if _, err := os.Stat(filepath.Join(archiveDir, filepath.Base(*tpl.Checksum)+".tar.gz")); err != nil {
		return db.Template{}, ErrRevisionNotSaved
	}
	return tpl, nil
}

// savedRevisionChecksums lists the archives that saved revisions still need.
func savedRevisionChecksums(archiveDir string) map[string]struct{} {
	out := map[string]struct{}{}
	entries, err := os.ReadDir(filepath.Join(archiveDir, revisionsDirName))
	if err != nil {
		return out
	}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(archiveDir, revisionsDirName, entry.Name()))
		if err != nil {
			continue
		}
		var tpl struct{ Checksum *string }
		if json.Unmarshal(raw, &tpl) == nil && tpl.Checksum != nil {
			out[*tpl.Checksum] = struct{}{}
		}
	}
	return out
}

// SavedRevision returns the template as it was at the given revision, or
// ErrRevisionNotSaved.
func (s *Service) SavedRevision(templateID string, revision int32) (db.Template, error) {
	dir, err := templateArchiveDir(templateID)
	if err != nil {
		return db.Template{}, err
	}
	return readSavedRevision(dir, revision)
}

// SaveCurrentRevision keeps the settings and files of the template's current
// revision and returns the saved template. Saving a revision twice is cheap.
func (s *Service) SaveCurrentRevision(ctx context.Context, templateID string) (db.Template, error) {
	dir, err := templateArchiveDir(templateID)
	if err != nil {
		return db.Template{}, err
	}
	row, err := s.q.GetTemplateByID(ctx, templateID)
	if err != nil {
		return db.Template{}, err
	}
	if saved, err := readSavedRevision(dir, row.Revision); err == nil {
		return saved, nil
	}

	// File changes take the write lock until the new revision is stored, so the
	// files and the row match while this lock is held.
	mu := lockTemplate(templateID)
	mu.RLock()
	defer mu.RUnlock()
	if row, err = s.q.GetTemplateByID(ctx, templateID); err != nil {
		return db.Template{}, err
	}
	if !archiveMatchesRow(dir, row) {
		scan, err := ScanTemplateDirectory(templateID)
		if err != nil {
			return db.Template{}, err
		}
		if scan.FileCount == 0 {
			return db.Template{}, errors.New("template has no files")
		}
		files, err := json.Marshal(scan.Files)
		if err != nil {
			return db.Template{}, err
		}
		row.Files, row.Checksum, row.TotalSize, row.FileCount = files, &scan.Checksum, scan.TotalSize, scan.FileCount
	}
	if err := writeSavedRevision(templateID, dir, row); err != nil {
		return db.Template{}, err
	}
	return row, nil
}

// archiveMatchesRow reports whether the archive for the row's file list exists,
// which makes reading all template files again unnecessary.
func archiveMatchesRow(archiveDir string, row db.Template) bool {
	if row.Checksum == nil || *row.Checksum == "" || ComputeManifestChecksum(parseFilesJSON(row.Files)) != *row.Checksum {
		return false
	}
	_, err := os.Stat(filepath.Join(archiveDir, filepath.Base(*row.Checksum)+".tar.gz"))
	return err == nil
}

func writeSavedRevision(templateID, archiveDir string, row db.Template) error {
	raw, err := json.Marshal(row)
	if err != nil {
		return err
	}
	path := revisionPath(archiveDir, row.Revision)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	// The entry goes first: it keeps the archive safe from pruning.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	archivePath := filepath.Join(archiveDir, filepath.Base(*row.Checksum)+".tar.gz")
	if _, err := os.Stat(archivePath); err == nil {
		return nil
	}
	built, err := buildTemplateArchiveAtomic(templateID, *row.Checksum, filepath.Dir(archiveDir), archiveDir, archivePath)
	if err == nil && built == "" {
		err = errors.New("template has no files")
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// IDsWithSavedRevisions lists the templates that have saved revisions on disk.
func IDsWithSavedRevisions() []string {
	dirs, err := filepath.Glob(filepath.Join(StorageDir, "*", ".archives", revisionsDirName))
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		ids = append(ids, filepath.Base(filepath.Dir(filepath.Dir(dir))))
	}
	return ids
}

// PruneRevisions drops the saved revisions of a template that no group runs or
// rolls out anymore. The current revision always stays.
func (s *Service) PruneRevisions(ctx context.Context, templateID string) {
	dir, err := templateArchiveDir(templateID)
	if err != nil {
		return
	}
	entries, err := os.ReadDir(filepath.Join(dir, revisionsDirName))
	if err != nil {
		return
	}
	keep, err := s.revisionsInUse(ctx, templateID)
	if err != nil {
		s.log.Warn("Skipping cleanup of saved template revisions", "templateId", templateID, "error", err)
		return
	}
	removed := false
	for _, entry := range entries {
		n, err := strconv.ParseInt(strings.TrimSuffix(entry.Name(), ".json"), 10, 32)
		if err != nil || keep[int32(n)] {
			continue
		}
		if os.Remove(filepath.Join(dir, revisionsDirName, entry.Name())) != nil {
			continue
		}
		removed = true
		if s.nodes == nil {
			continue
		}
		for _, nodeID := range s.nodes.ConnectedNodeIDs() {
			s.nodes.RequestNodeControl(ctx, nodeID, controls.DeleteTemplate(RevisionID(templateID, int32(n))), 0, true)
		}
	}
	if !removed {
		return
	}
	current := ""
	if checksum, err := s.q.GetTemplateChecksum(ctx, templateID); err == nil && checksum != nil {
		current = *checksum
	}
	PruneTemplateArchives(templateID, current, maxRetainedPreviousArchives)
}

func (s *Service) revisionsInUse(ctx context.Context, templateID string) (map[int32]bool, error) {
	keep := map[int32]bool{}
	row, err := s.q.GetTemplateByID(ctx, templateID)
	if err != nil {
		return nil, err
	}
	keep[row.Revision] = true
	groups, err := s.q.ListServerGroups(ctx, nil)
	if err != nil {
		return nil, err
	}
	type target struct {
		TargetTemplateID string `json:"targetTemplateId"`
		TargetRevision   int32  `json:"targetRevision"`
	}
	for _, group := range groups {
		var deploy struct {
			TemplateID     string  `json:"templateId"`
			Revision       int32   `json:"revision"`
			Rollout        *target `json:"rollout"`
			PendingRollout *target `json:"pendingRollout"`
		}
		if len(group.TemplateDeploy) == 0 {
			continue
		}
		if err := json.Unmarshal(group.TemplateDeploy, &deploy); err != nil {
			return nil, fmt.Errorf("read template deploy of group %s: %w", group.ID, err)
		}
		if deploy.TemplateID == templateID {
			keep[deploy.Revision] = true
		}
		for _, t := range []*target{deploy.Rollout, deploy.PendingRollout} {
			if t != nil && t.TargetTemplateID == templateID {
				keep[t.TargetRevision] = true
			}
		}
	}
	return keep, nil
}

// EnsureRevisionOnNode copies a saved revision to a node unless the node has it.
func (s *Service) EnsureRevisionOnNode(ctx context.Context, templateID string, revision int32, nodeID string) *common.ServiceError {
	saved, err := s.SavedRevision(templateID, revision)
	if err != nil {
		return common.Err(fmt.Sprintf("Files of template revision %d are not available", revision), "REVISION_NOT_SAVED")
	}
	id := RevisionID(templateID, revision)
	if exists, outdated := s.checkCachedTemplate(ctx, id, nodeID, *saved.Checksum); exists && !outdated {
		return nil
	}
	if err := s.assignTemplateToNode(ctx, templateID, nodeID); err != nil {
		return common.Err("Failed to copy the template to the node", "SYNC_ERROR")
	}

	key := id + "|" + nodeID
	s.revisionSyncErrors.Delete(key)
	manifest := manifestFromFiles(saved, parseFilesJSON(saved.Files), saved.TotalSize, *saved.Checksum)
	manifest.TemplateId = id
	result := s.nodes.RequestNodeControl(ctx, nodeID, controls.SyncTemplate(&types.SyncTemplateRequest{
		TemplateId: id, Manifest: manifest, ArchiveChecksum: saved.Checksum,
	}), syncAckTimeout, false)
	if result == nil || !result.Success {
		msg := "Failed to copy the template to the node"
		if result != nil && result.Error != "" {
			msg += ": " + result.Error
		}
		return common.Err(msg, "SYNC_ERROR")
	}

	poll := s.revisionSyncPoll
	if poll <= 0 {
		poll = revisionSyncPollDefault
	}
	ctx, cancel := context.WithTimeout(ctx, revisionSyncTimeout)
	defer cancel()
	for {
		if exists, outdated := s.checkCachedTemplate(ctx, id, nodeID, *saved.Checksum); exists && !outdated {
			return nil
		}
		if msg, failed := s.revisionSyncErrors.LoadAndDelete(key); failed {
			return common.Err(msg.(string), "SYNC_FAILED")
		}
		select {
		case <-ctx.Done():
			return common.Err("Template sync timed out", "SYNC_TIMEOUT")
		case <-time.After(poll):
		}
	}
}

func (s *Service) handleRevisionSyncProgress(id, templateID, nodeID, stage string, message *string) {
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "error", "failed":
		msg := "Sync failed"
		if message != nil {
			msg = *message
		}
		s.log.Warn("Copying a saved template revision failed", "templateId", templateID, "nodeId", nodeID, "error", msg)
		s.revisionSyncErrors.Store(id+"|"+nodeID, msg)
	}
}

// assignTemplateToNode makes sure that the node may download the template.
func (s *Service) assignTemplateToNode(ctx context.Context, templateID, nodeID string) error {
	_, err := s.q.GetTemplateNodeSync(ctx, db.GetTemplateNodeSyncParams{TemplateID: templateID, NodeID: nodeID})
	if errors.Is(err, pgx.ErrNoRows) {
		s.updateSyncStatus(ctx, templateID, nodeID, db.TemplateSyncStatePENDING, nil, nil)
		return nil
	}
	return err
}

// ArchiveForDownload returns the archive a node asks for, by template ID or by the
// ID of a saved revision.
func (s *Service) ArchiveForDownload(ctx context.Context, id string) (string, *common.ServiceError) {
	if templateID, revision, ok := ParseRevisionID(id); ok {
		saved, err := s.SavedRevision(templateID, revision)
		if err != nil {
			return "", common.Err("Template revision not found", "NOT_FOUND")
		}
		dir, err := templateArchiveDir(templateID)
		if err != nil {
			return "", common.Err("Template revision not found", "NOT_FOUND")
		}
		return filepath.Join(dir, filepath.Base(*saved.Checksum)+".tar.gz"), nil
	}
	row, svcErr := s.FindByID(ctx, id)
	if svcErr != nil {
		return "", svcErr
	}
	if row.Checksum == nil || *row.Checksum == "" {
		return "", common.Err("Template has no checksum", "NO_CHECKSUM")
	}
	path, err := BuildTemplateArchive(filepath.Base(row.ID), *row.Checksum)
	if err != nil || path == "" {
		return "", common.Err("Template archive could not be built", "ARCHIVE_ERROR")
	}
	return path, nil
}
