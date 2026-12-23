package aero

import (
	"context"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

// GroupCreateInput is the Aero create-group payload (ports AeroCreateGroupBody).
type GroupCreateInput struct {
	Name               string
	Description        *string
	Type               string
	TemplateID         string
	Scaling            GroupScalingInput
	ServerConfig       map[string]any
	NodeSelector       *GroupNodeSelectorInput
	PlayerDistribution string
	CreatorUserID      string
}

type GroupScalingInput struct {
	Enabled        bool
	MinInstances   int
	MaxInstances   int
	CooldownPeriod int
}

type GroupNodeSelectorInput struct {
	Tags []string
}

// GroupCreateResult is the Aero create-group success payload.
type GroupCreateResult struct {
	ID, Name, Status string
}

// GroupCreator creates groups from Aero routes without importing groups package.
type GroupCreator interface {
	CreateGroup(ctx context.Context, in GroupCreateInput) (GroupCreateResult, *common.ServiceError)
}
