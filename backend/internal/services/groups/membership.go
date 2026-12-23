package groups

import (
	"context"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// QueueTemplateApply ports queueTemplateApply.
func (s *Service) QueueTemplateApply(ctx context.Context, serverID, templateID, nodeID, createdBy string) (string, *common.ServiceError) {
	if s.jobs == nil {
		return "", common.Err("Failed to queue template apply", "JOB_CREATE_FAILED")
	}
	args := jobs.TemplateDeployArgs{
		ServerID:          serverID,
		TemplateID:        templateID,
		OverwriteFiles:    true,
		RestartAfterApply: true,
		CreateSnapshot:    false,
	}
	resourceType := "server"
	job, err := jobs.Enqueue(ctx, s.jobs, db.JobTypeTEMPLATEDEPLOY, args, jobs.DispatchOptions{
		Priority:     5,
		CreatedBy:    &createdBy,
		ResourceType: &resourceType,
		ResourceID:   &serverID,
	})
	if err != nil {
		return "", common.Err("Failed to queue template apply", "JOB_CREATE_FAILED")
	}
	return job.ID, nil
}

// ValidateGroupAssignment rejects manual membership. Game Server Groups are
// ephemeral-only; organization uses tags instead of standalone assign.
func (s *Service) ValidateGroupAssignment(ctx context.Context, groupID string, userID string, serverManagementType string, prospectiveTemplateID *string, applyTemplate bool) *common.ServiceError {
	_ = ctx
	_ = groupID
	_ = userID
	_ = serverManagementType
	_ = prospectiveTemplateID
	_ = applyTemplate
	return common.Err(
		"Standalone servers cannot be assigned to groups; use tags for organization",
		"GROUP_ASSIGN_REMOVED",
	)
}

// CountStaticGroupMembers ports countStaticGroupMembers.
func (s *Service) CountStaticGroupMembers(ctx context.Context, groupID string) (int64, error) {
	return s.q.CountStaticGroupMembers(ctx, &groupID)
}
