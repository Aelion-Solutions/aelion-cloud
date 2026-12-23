package groups

import (
	"context"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

// AeroAdapter implements aero.GroupCreator for in-game group creation.
type AeroAdapter struct{ Svc *Service }

func (a AeroAdapter) CreateGroup(ctx context.Context, in aero.GroupCreateInput) (aero.GroupCreateResult, *common.ServiceError) {
	var nodeSelector *NodeSelector
	if in.NodeSelector != nil {
		nodeSelector = &NodeSelector{Tags: in.NodeSelector.Tags}
	}
	data, svcErr := a.Svc.Create(ctx, CreateInput{
		Name:        in.Name,
		Description: in.Description,
		Type:        in.Type,
		TemplateID:  in.TemplateID,
		Scaling: ScalingConfig{
			Enabled:        in.Scaling.Enabled,
			MinInstances:   in.Scaling.MinInstances,
			MaxInstances:   in.Scaling.MaxInstances,
			CooldownPeriod: in.Scaling.CooldownPeriod,
		},
		ServerConfig:       ServerConfig(in.ServerConfig),
		NodeSelector:       nodeSelector,
		PlayerDistribution: in.PlayerDistribution,
		CreatorUserID:      in.CreatorUserID,
	})
	if svcErr != nil {
		return aero.GroupCreateResult{}, svcErr
	}
	return aero.GroupCreateResult{ID: data.ID, Name: data.Name, Status: data.Status}, nil
}
