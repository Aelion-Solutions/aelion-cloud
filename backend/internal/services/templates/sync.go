// sync.go ports backend/services/templates/sync.ts.
package templates

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// GetManifest returns the template manifest for sync.
func (s *Service) GetManifest(ctx context.Context, id string) (ManifestResponse, *common.ServiceError) {
	row, err := s.q.GetTemplateByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ManifestResponse{}, common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return ManifestResponse{}, common.Err("Failed to fetch manifest", "FETCH_ERROR")
	}
	return ManifestResponse{
		TemplateID:   row.ID,
		TemplateName: row.Name,
		Version:      row.MinecraftVersion,
		Revision:     row.Revision,
		Files:        parseFilesJSON(row.Files),
		TotalSize:    row.TotalSize,
		Checksum:     row.Checksum,
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// GetSyncStatus returns per-node sync status for a template.
func (s *Service) GetSyncStatus(ctx context.Context, id string) ([]SyncStatusRow, *common.ServiceError) {
	if _, err := s.q.GetTemplateByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return nil, common.Err("Failed to fetch sync status", "FETCH_ERROR")
	}
	syncRows, err := s.q.ListTemplateNodeSyncRows(ctx, id)
	if err != nil {
		return nil, common.Err("Failed to fetch sync status", "FETCH_ERROR")
	}
	syncByNode := make(map[string]db.ListTemplateNodeSyncRowsRow, len(syncRows))
	for _, row := range syncRows {
		syncByNode[row.NodeID] = row
	}
	nodes, err := s.q.ListNodesBasic(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch sync status", "FETCH_ERROR")
	}
	out := make([]SyncStatusRow, 0, len(nodes))
	for _, node := range nodes {
		sync, hasSync := syncByNode[node.ID]
		status := db.TemplateSyncStatePENDING
		if hasSync {
			status = sync.Status
		}
		var syncedAt *time.Time
		var checksum, errMsg *string
		if hasSync {
			syncedAt = sync.SyncedAt
			checksum = sync.Checksum
			errMsg = sync.ErrorMessage
		}
		out = append(out, SyncStatusRow{
			NodeID:       node.ID,
			NodeName:     node.Name,
			NodeStatus:   nodeLiveStatus(node.Status, s.nodes.IsNodeConnected(node.ID)),
			Status:       templateSyncStateToJSON(status),
			SyncedAt:     syncedAt,
			Checksum:     checksum,
			ErrorMessage: errMsg,
		})
	}
	return out, nil
}

func nodeLiveStatus(status *db.PersistedNodeStatus, connected bool) string {
	if status != nil {
		switch *status {
		case db.PersistedNodeStatusMAINTENANCE:
			return "maintenance"
		case db.PersistedNodeStatusERROR:
			return "error"
		}
	}
	if connected {
		return "online"
	}
	return "offline"
}
