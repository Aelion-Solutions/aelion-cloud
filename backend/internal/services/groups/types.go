// types.go ports backend/services/groups/types.ts.
package groups

import (
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// CapacityDrainState mirrors CapacityDrainState.
type CapacityDrainState struct {
	StartedAt   string  `json:"startedAt"`
	KickMessage *string `json:"kickMessage,omitempty"`
}

// GroupScaleEvent mirrors GroupScaleEvent.
type GroupScaleEvent struct {
	At               string   `json:"at"`
	Action           string   `json:"action"`
	Message          string   `json:"message"`
	Utilization      *float64 `json:"utilization,omitempty"`
	CurrentInstances *int     `json:"currentInstances,omitempty"`
	DesiredInstances *int     `json:"desiredInstances,omitempty"`
}

// ScalingScheduleEntry mirrors scaling.schedule entries.
type ScalingScheduleEntry struct {
	Time      string `json:"time"`
	Instances int    `json:"instances"`
}

// ScalingConfig mirrors ScalingConfig (REST wire).
type ScalingConfig struct {
	Enabled                bool                   `json:"enabled"`
	MinInstances           int                    `json:"minInstances"`
	MaxInstances           int                    `json:"maxInstances"`
	MinNonEmpty            int                    `json:"minNonEmpty"`
	TargetPlayersPerServer *int                   `json:"targetPlayersPerServer,omitempty"`
	ScalingMetric          string                 `json:"scalingMetric"`
	ScaleUpThreshold       int                    `json:"scaleUpThreshold"`
	ScaleDownThreshold     int                    `json:"scaleDownThreshold"`
	EvaluationPeriod       int                    `json:"evaluationPeriod"`
	CooldownPeriod         int                    `json:"cooldownPeriod"`
	ScaleUpIncrement       int                    `json:"scaleUpIncrement"`
	ScaleDownIncrement     int                    `json:"scaleDownIncrement"`
	Schedule               []ScalingScheduleEntry `json:"schedule,omitempty"`
	LastScaleEvent         *GroupScaleEvent       `json:"lastScaleEvent,omitempty"`
	CapacityDrain          *CapacityDrainState    `json:"capacityDrain,omitempty"`
	HealCircuitMaxHeals    int                    `json:"healCircuitMaxHeals,omitempty"`
	HealCircuitWindowSec   int                    `json:"healCircuitWindowSec,omitempty"`
	HealCircuitOpen        bool                   `json:"healCircuitOpen,omitempty"`
}

// ServerConfig mirrors group serverConfig JSON.
type ServerConfig map[string]any

// NodeSelector mirrors NodeSelector.
type NodeSelector struct {
	Tags           []string `json:"tags,omitempty"`
	ExcludeNodes   []string `json:"excludeNodes,omitempty"`
	PreferredNodes []string `json:"preferredNodes,omitempty"`
}

// GroupTemplateRolloutTarget mirrors GroupTemplateRolloutTarget.
type GroupTemplateRolloutTarget struct {
	TemplateID string `json:"templateId"`
	Revision   int    `json:"revision"`
}

// GroupTemplatePendingRollout mirrors GroupTemplatePendingRollout.
type GroupTemplatePendingRollout struct {
	Mode             string `json:"mode"`
	TargetTemplateID string `json:"targetTemplateId"`
	TargetRevision   int    `json:"targetRevision"`
	RequestedAt      string `json:"requestedAt"`
	// Options are the settings the rollout starts with once the sync is done.
	Options *RolloutOptions `json:"options,omitempty"`
}

// GroupTemplateDeploy mirrors GroupTemplateDeploy.
type GroupTemplateDeploy struct {
	TemplateID     string                       `json:"templateId"`
	Revision       int                          `json:"revision"`
	Rollout        *GroupTemplateRolloutActive  `json:"rollout,omitempty"`
	PendingRollout *GroupTemplatePendingRollout `json:"pendingRollout,omitempty"`
	Refill         *GroupRefill                 `json:"refill,omitempty"`
	// ReleasedAt is when all servers were released. A rollout that began before then
	// brings no servers back.
	ReleasedAt string `json:"releasedAt,omitempty"`
}

// GroupRefill is what a rollout that did not finish still owes the group. It is stored,
// so the servers come back even when the panel stops in between.
type GroupRefill struct {
	Servers int `json:"servers"`
	Created int `json:"created,omitempty"`
	// Failures counts failed attempts in a row to create one of them.
	Failures int `json:"failures,omitempty"`
}

// GroupTemplateRolloutActive is the rollout sub-object inside templateDeploy.
type GroupTemplateRolloutActive struct {
	Mode                     string `json:"mode"`
	TargetTemplateID         string `json:"targetTemplateId"`
	TargetRevision           int    `json:"targetRevision"`
	StartedAt                string `json:"startedAt"`
	MaxSurge                 int    `json:"maxSurge,omitempty"`
	DrainStrategy            string `json:"drainStrategy,omitempty"`
	DrainTimeoutSeconds      int    `json:"drainTimeoutSeconds,omitempty"`
	DrainPlayers             *bool  `json:"drainPlayers,omitempty"`
	DrainingServerID         string `json:"drainingServerId,omitempty"`
	DrainingStartedAt        string `json:"drainingStartedAt,omitempty"`
	SurgeServerID            string `json:"surgeServerId,omitempty"`
	ConsecutiveSurgeFailures int    `json:"consecutiveSurgeFailures,omitempty"`
	// CrashedReplacements counts new servers that crashed after they had taken over.
	CrashedReplacements int `json:"crashedReplacements,omitempty"`
	// MissingServers is how many of those have not been made up for yet.
	MissingServers int `json:"missingServers,omitempty"`
	// ServersBefore is how many servers the group had when a full rollout began.
	ServersBefore *int `json:"serversBefore,omitempty"`
}

// RolloutOptions carries optional rollout strategy parameters.
type RolloutOptions struct {
	MaxSurge            int    `json:"maxSurge,omitempty"`
	DrainStrategy       string `json:"drainStrategy,omitempty"`
	DrainTimeoutSeconds int    `json:"drainTimeoutSeconds,omitempty"`
	DrainPlayers        *bool  `json:"drainPlayers,omitempty"`
}

// GroupTemplateDrift mirrors GroupTemplateDrift.
type GroupTemplateDrift struct {
	Detected           bool   `json:"detected"`
	Reason             string `json:"reason,omitempty"`
	CurrentTemplateID  string `json:"currentTemplateId"`
	CurrentRevision    int    `json:"currentRevision"`
	DeployedTemplateID string `json:"deployedTemplateId"`
	DeployedRevision   int    `json:"deployedRevision"`
	StaleServerCount   int    `json:"staleServerCount"`
	RolloutActive      bool   `json:"rolloutActive"`
	RolloutMode        string `json:"rolloutMode,omitempty"`
	TemplateFileCount  int    `json:"templateFileCount"`
	TemplateEmpty      bool   `json:"templateEmpty"`
}

// GroupTemplateSyncNode mirrors GroupTemplateSyncNode.
type GroupTemplateSyncNode struct {
	NodeID   string  `json:"nodeId"`
	NodeName string  `json:"nodeName"`
	Status   string  `json:"status"`
	Progress *int    `json:"progress,omitempty"`
	Error    *string `json:"error"`
}

// GroupTemplateSync mirrors GroupTemplateSync.
type GroupTemplateSync struct {
	Ready           bool                    `json:"ready"`
	RequiredNodeIDs []string                `json:"requiredNodeIds"`
	Nodes           []GroupTemplateSyncNode `json:"nodes"`
}

// TemplateRef is the embedded template summary on a group.
type TemplateRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Revision  int    `json:"revision,omitempty"`
	FileCount int    `json:"fileCount,omitempty"`
}

// Data mirrors GroupData / RestServerGroup.
type Data struct {
	ID                   string               `json:"id"`
	Name                 string               `json:"name"`
	Description          *string              `json:"description,omitempty"`
	Type                 string               `json:"type"`
	TemplateID           string               `json:"templateId"`
	Template             *TemplateRef         `json:"template,omitempty"`
	TemplateDeploy       *GroupTemplateDeploy `json:"templateDeploy,omitempty"`
	TemplateDrift        *GroupTemplateDrift  `json:"templateDrift,omitempty"`
	TemplateSync         *GroupTemplateSync   `json:"templateSync,omitempty"`
	Scaling              ScalingConfig        `json:"scaling"`
	ServerConfig         ServerConfig         `json:"serverConfig"`
	NodeSelector         *NodeSelector        `json:"nodeSelector,omitempty"`
	PlayerDistribution   string               `json:"playerDistribution"`
	Status               string               `json:"status"`
	Servers              []string             `json:"servers"`
	Mode                 string               `json:"mode"`
	StaticMemberCount    int                  `json:"staticMemberCount"`
	StaticTemplatePolicy string               `json:"staticTemplatePolicy"`
	CreatedAt            time.Time            `json:"createdAt"`
	UpdatedAt            time.Time            `json:"updatedAt"`
}

// CreateInput mirrors CreateGroupInput.
type CreateInput struct {
	Name                 string
	Type                 string
	TemplateID           string
	Scaling              ScalingConfig
	ServerConfig         ServerConfig
	Description          *string
	NodeSelector         *NodeSelector
	PlayerDistribution   string
	StaticTemplatePolicy string
	CreatorUserID        string
}

// UpdateInput mirrors UpdateGroupInput.
type UpdateInput struct {
	Name                 *string
	Description          *string
	Type                 *string
	TemplateID           *string
	Scaling              *ScalingConfig
	ServerConfig         ServerConfig
	NodeSelector         *NodeSelector
	PlayerDistribution   *string
	Status               *string
	StaticTemplatePolicy *string
	ClearCapacityDrain   bool
	ResetHealCircuit     bool
	ActorUserID          string
}

// RolloutStartResult mirrors GroupRolloutStartResult.
type RolloutStartResult struct {
	Group     *Data  `json:"group,omitempty"`
	JobID     string `json:"jobId,omitempty"`
	NeedsSync bool   `json:"needsSync,omitempty"`
	SyncJobID string `json:"syncJobId,omitempty"`
}

// GroupServerRolloutRecord is the sqlc summary row used for rollout/drift checks.
type GroupServerRolloutRecord = db.ListGroupServerSummariesRow
