// templateapply.go ports the validation half of POST /:id/template/apply
// (backend/services/servers/routes/actions.ts): server/template lookup,
// GROUP_MANAGED_SERVER and node-restriction checks. The actual apply is
// enqueued via TemplateApplier (templates.Applier → TEMPLATE_DEPLOY job).
package servers

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// TemplateApplyOptions mirrors RestApplyTemplateRequest's optional flags.
type TemplateApplyOptions struct {
	OverwriteFiles    bool
	RestartAfterApply bool
	CreateSnapshot    bool
}

// TemplateApplier runs (or enqueues) a template apply for a server.
type TemplateApplier interface {
	ApplyTemplate(ctx context.Context, serverID, templateID string, opts TemplateApplyOptions) (jobID string, err error)
}

// NopTemplateApplier satisfies TemplateApplier without doing any work.
type NopTemplateApplier struct{}

func (NopTemplateApplier) ApplyTemplate(context.Context, string, string, TemplateApplyOptions) (string, error) {
	return "", errors.New("template apply is not implemented yet")
}

// TemplateApplyService validates and dispatches a template apply request.
type TemplateApplyService struct {
	q       *db.Queries
	applier TemplateApplier
}

func NewTemplateApplyService(q *db.Queries, applier TemplateApplier) *TemplateApplyService {
	if applier == nil {
		applier = NopTemplateApplier{}
	}
	return &TemplateApplyService{q: q, applier: applier}
}

// TemplateApplyResult mirrors RestApplyTemplateResult.
type TemplateApplyResult struct {
	JobID      string `json:"jobId"`
	ServerID   string `json:"serverId"`
	TemplateID string `json:"templateId"`
	Message    string `json:"message"`
}

// ApplyTemplate ports the router handler body (minus idempotency-key job
// dedup and audit, which stay HTTP-layer concerns).
func (s *TemplateApplyService) ApplyTemplate(ctx context.Context, serverID, templateID string, opts TemplateApplyOptions) (TemplateApplyResult, *common.ServiceError) {
	server, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return TemplateApplyResult{}, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return TemplateApplyResult{}, common.Err(err.Error(), "TEMPLATE_APPLY_ERROR")
	}
	if server.ManagementType == db.ServerManagementTypeGROUP {
		return TemplateApplyResult{}, common.Err("Template apply is not available for group-managed servers", "GROUP_MANAGED_SERVER")
	}

	template, err := s.q.GetTemplateForApplyByID(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return TemplateApplyResult{}, common.Err("Template not found", "NOT_FOUND")
	}
	if err != nil {
		return TemplateApplyResult{}, common.Err(err.Error(), "TEMPLATE_APPLY_ERROR")
	}

	allowedNodeIDs := common.StringsFromJSON(template.AllowedNodeIds)
	if len(allowedNodeIDs) > 0 {
		allowed := false
		for _, id := range allowedNodeIDs {
			if id == server.NodeID {
				allowed = true
				break
			}
		}
		if !allowed {
			return TemplateApplyResult{}, common.Err("Template is not allowed on this server node", "TEMPLATE_NODE_RESTRICTED")
		}
	}

	jobID, applyErr := s.applier.ApplyTemplate(ctx, serverID, templateID, opts)
	if applyErr != nil {
		return TemplateApplyResult{}, common.Err("Failed to queue template apply job", "JOB_CREATE_FAILED")
	}

	return TemplateApplyResult{
		JobID:      jobID,
		ServerID:   server.ID,
		TemplateID: templateID,
		Message:    "Queued template apply for " + server.Name,
	}, nil
}
