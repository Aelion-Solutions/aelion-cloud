// jobs.go implements jobs.TemplateDomain (template-sync + template-deploy processors).
package templates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// JobDomain implements jobs.TemplateDomain using the templates service.
type JobDomain struct {
	Svc    *Service
	Q      *db.Queries
	Groups GroupRolloutResume
	Pub    events.Publisher
}

// GroupRolloutResume resumes pending group rollouts after template sync.
type GroupRolloutResume interface {
	ResumePendingRollout(ctx context.Context, groupID string)
}

func (d JobDomain) SyncTemplate(ctx context.Context, args jobs.TemplateSyncArgs) error {
	if d.Svc == nil {
		return fmt.Errorf("template sync: service not configured")
	}
	if args.TrackingID != "" {
		_ = jobs.UpdateJobProgress(ctx, d.Q, d.Pub, db.UpdateJobProgressParams{ID: args.TrackingID, Progress: 5})
	}
	var start SyncStartResult
	var svcErr *common.ServiceError
	if len(args.NodeIDs) > 0 {
		start, svcErr = d.Svc.SyncToNodes(ctx, args.TemplateID, args.NodeIDs)
	} else {
		start, svcErr = d.Svc.SyncToAllNodes(ctx, args.TemplateID)
	}
	if svcErr != nil {
		return errors.New(svcErr.Message)
	}
	if len(start.Failed) > 0 {
		return errors.New(start.Failed[0].Error)
	}
	if len(start.Started) == 0 {
		return errors.New("no nodes started template sync")
	}
	if args.TrackingID != "" {
		_ = jobs.UpdateJobProgress(ctx, d.Q, d.Pub, db.UpdateJobProgressParams{ID: args.TrackingID, Progress: 20})
	}
	if _, waitErr := d.Svc.WaitForTemplateSync(ctx, args.TemplateID, start.Started, 0); waitErr != nil {
		return errors.New(waitErr.Message)
	}
	if args.TrackingID != "" {
		_ = jobs.UpdateJobProgress(ctx, d.Q, d.Pub, db.UpdateJobProgressParams{ID: args.TrackingID, Progress: 100})
	}
	if args.GroupID != "" && d.Groups != nil {
		d.Groups.ResumePendingRollout(ctx, args.GroupID)
	}
	return nil
}

func (d JobDomain) DeployTemplate(ctx context.Context, args jobs.TemplateDeployArgs) error {
	if d.Svc == nil || d.Q == nil {
		return fmt.Errorf("template deploy: service not configured")
	}
	server, err := d.Q.GetServerByID(ctx, args.ServerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("server not found: %s", args.ServerID)
	}
	if err != nil {
		return err
	}
	if server.ManagementType == db.ServerManagementTypeGROUP {
		return errors.New("template apply is not supported for group-managed servers")
	}
	if args.TrackingID != "" {
		_ = jobs.UpdateJobProgress(ctx, d.Q, d.Pub, db.UpdateJobProgressParams{ID: args.TrackingID, Progress: 15})
	}
	if err := d.Svc.EnsureSynced(ctx, args.TemplateID, server.NodeID, 0); err != nil {
		return errors.New(err.Message)
	}
	if args.TrackingID != "" {
		progressJSON, _ := json.Marshal(map[string]any{
			"stage": "applying_template", "serverId": server.ID, "templateId": args.TemplateID, "nodeId": server.NodeID,
		})
		_ = jobs.UpdateJobProgress(ctx, d.Q, d.Pub, db.UpdateJobProgressParams{ID: args.TrackingID, Progress: 55, Result: progressJSON})
	}
	applyReq := buildApplyTemplateRequest(server, args)
	result := d.Svc.NodeManager().RequestNodeControl(ctx, server.NodeID, controls.ApplyTemplate(applyReq), 120*time.Second, false)
	if result == nil {
		return fmt.Errorf("node %s unavailable or timed out for template:apply", server.NodeID)
	}
	if !result.Success {
		msg := result.Error
		if msg == "" {
			msg = "Template apply rejected by daemon"
		}
		return errors.New(msg)
	}
	var snapshotID *string
	if len(result.Data) > 0 {
		var payload map[string]any
		if json.Unmarshal(result.Data, &payload) == nil {
			if snap, ok := payload["snapshot"].(map[string]any); ok {
				if id, err := persistSnapshotFromDaemon(d.Q, server, snap); err == nil && id != "" {
					snapshotID = &id
				}
			}
		}
	}
	if err := d.Q.UpdateServerTemplateAssignment(ctx, db.UpdateServerTemplateAssignmentParams{
		ID: args.ServerID, TemplateID: &args.TemplateID,
	}); err != nil {
		return err
	}
	if args.TrackingID != "" {
		progressJSON, _ := json.Marshal(map[string]any{
			"stage": "complete", "serverId": server.ID, "templateId": args.TemplateID,
			"nodeId": server.NodeID, "snapshotId": snapshotID,
		})
		_ = jobs.UpdateJobProgress(ctx, d.Q, d.Pub, db.UpdateJobProgressParams{ID: args.TrackingID, Progress: 100, Result: progressJSON})
	}
	return nil
}

func (d JobDomain) RolloutGroupTemplate(ctx context.Context, args jobs.GroupTemplateRolloutArgs) error {
	if d.Groups == nil {
		return fmt.Errorf("group template rollout: groups service not configured")
	}
	exec, ok := d.Groups.(interface {
		ExecuteFullRollout(context.Context, string) (map[string]any, *common.ServiceError)
	})
	if !ok {
		return fmt.Errorf("group template rollout: ExecuteFullRollout not available")
	}
	if args.TrackingID != "" {
		_ = jobs.UpdateJobProgress(ctx, d.Q, d.Pub, db.UpdateJobProgressParams{ID: args.TrackingID, Progress: 10})
	}
	result, svcErr := exec.ExecuteFullRollout(ctx, args.GroupID)
	if svcErr != nil {
		return errors.New(svcErr.Message)
	}
	if args.TrackingID != "" {
		_ = jobs.UpdateJobProgress(ctx, d.Q, d.Pub, db.UpdateJobProgressParams{ID: args.TrackingID, Progress: 100})
	}
	_ = result
	return nil
}

func buildApplyTemplateRequest(server db.Server, args jobs.TemplateDeployArgs) *types.ApplyTemplateRequest {
	javaPath := "java"
	if server.JavaPath != nil && *server.JavaPath != "" {
		javaPath = *server.JavaPath
	}
	req := &types.ApplyTemplateRequest{
		ServerId:          server.ID,
		TemplateId:        args.TemplateID,
		ServerName:        server.Name,
		Memory:            server.Memory,
		Port:              server.Port,
		JavaPath:          javaPath,
		JvmArgs:           common.StringsFromJSON(server.JvmArgs),
		ServerArgs:        common.StringsFromJSON(server.ServerArgs),
		Environment:       common.StringMapFromJSON(server.Environment),
		RestartOnCrash:    server.RestartOnCrash,
		MaxRestarts:       server.MaxRestarts,
		OverwriteFiles:    &args.OverwriteFiles,
		RestartAfterApply: &args.RestartAfterApply,
		CreateSnapshot:    &args.CreateSnapshot,
	}
	return req
}

func persistSnapshotFromDaemon(q *db.Queries, server db.Server, snapshot map[string]any) (string, error) {
	id, _ := snapshot["id"].(string)
	if id == "" {
		return "", nil
	}
	serverName := server.Name
	if name, ok := snapshot["serverName"].(string); ok && name != "" {
		serverName = name
	}
	var compressed *bool
	if c, ok := snapshot["compressed"].(bool); ok {
		compressed = &c
	}
	var storagePath *string
	if p, ok := snapshot["path"].(string); ok && p != "" {
		storagePath = &p
	}
	metadata, _ := json.Marshal(map[string]any{"source": "template-apply-snapshot", "raw": snapshot})
	err := q.UpsertServerSnapshot(context.Background(), db.UpsertServerSnapshotParams{
		ID:              store.NewID(),
		ServerID:        server.ID,
		NodeID:          server.NodeID,
		SnapshotID:      id,
		ServerName:      &serverName,
		BackupCreatedAt: servers.ParseDaemonSnapshotTimestamp(snapshot["timestamp"]),
		SizeBytes:       servers.ParseDaemonSnapshotSize(snapshot["size"]),
		Compressed:      compressed,
		StoragePath:     storagePath,
		Metadata:        metadata,
	})
	return id, err
}

// Applier enqueues template deploy jobs used by group rollout internals.
type Applier struct {
	Dispatcher *jobs.Dispatcher
}

func (a Applier) ApplyTemplate(ctx context.Context, serverID, templateID string, opts servers.TemplateApplyOptions) (string, error) {
	if a.Dispatcher == nil {
		return "", errors.New("template apply is not configured")
	}
	args := jobs.TemplateDeployArgs{
		ServerID:          serverID,
		TemplateID:        templateID,
		OverwriteFiles:    opts.OverwriteFiles,
		RestartAfterApply: opts.RestartAfterApply,
		CreateSnapshot:    opts.CreateSnapshot,
	}
	resourceType := "server"
	job, err := jobs.Enqueue(ctx, a.Dispatcher, db.JobTypeTEMPLATEDEPLOY, args, jobs.DispatchOptions{
		ResourceType: &resourceType,
		ResourceID:   &serverID,
	})
	if err != nil {
		return "", err
	}
	return job.ID, nil
}
