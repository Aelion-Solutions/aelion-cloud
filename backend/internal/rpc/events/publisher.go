// Publisher defines the panel/console fan-out surface used by the events
// implementations in internal/services/servers (ports the rpcEventBus
// publishPanel/publishConsole calls in backend/rpc/daemon-service.ts and
// backend/services/servers/desired-sync.ts).
package events

import (
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

// Publisher fans daemon/server events out to connected panel clients.
type Publisher interface {
	// PublishServerStatusChanged ports publishPanelEvent({ serverStatusChanged }).
	PublishServerStatusChanged(serverID string, status types.ServerStatus, reason string)
	// PublishServerStats ports publishPanelEvent({ serverStats }).
	PublishServerStats(stats *types.ServerStats)
	// PublishConsoleLine ports rpcEventBus.publishConsole(serverId, { line }).
	PublishConsoleLine(line *types.ConsoleLine)
	// PublishProvisionProgress ports publishPanelEvent({ provisionProgress }).
	PublishProvisionProgress(ev *types.ProvisionProgress)
	// PublishTemplateSyncProgress ports publishPanelEvent({ templateSyncProgress }).
	PublishTemplateSyncProgress(ev *types.TemplateSyncProgress)
	// PublishTemplateApplyProgress ports publishPanelEvent({ templateApplyProgress }).
	PublishTemplateApplyProgress(ev *types.TemplateApplyProgress)
	// PublishNodeHeartbeat ports publishPanelEvent({ nodeHeartbeat }).
	PublishNodeHeartbeat(nodeID string, hb *types.NodeHeartbeat, at time.Time)
	// PublishNodeHardware ports publishPanelEvent({ nodeHardware }).
	PublishNodeHardware(nodeID string, hw *types.DetectedHardware)
	// PublishServerCreated/Updated/Deleted port publish.ts's publishServerCreated/
	// publishServerUpdated/publishServerDeleted (used from create/lifecycle flows,
	// not just daemon events).
	PublishServerCreated(serverID string)
	PublishServerUpdated(serverID string)
	PublishServerDeleted(serverID string)
	// Group panel events (ports publishGroupCreated/Updated/Deleted).
	PublishGroupCreated(group any)
	PublishGroupUpdated(group any)
	PublishGroupDeleted(groupID string)
	// Node lifecycle panel events (ports node-manager.ts / publish.ts).
	PublishNodeStatusChanged(nodeID string, status types.NodeLiveStatus)
	PublishNodeConnected(nodeID string)
	PublishNodeDisconnected(nodeID string)
	PublishNodeRegistered(nodeID, hostname string)
	PublishNodeUpdated(nodeID string)
	PublishNodeLocked(nodeID, reason string, lockedUntil *time.Time)
	// PublishJobUpdated ports publishJobUpdated.
	PublishJobUpdated(job *types.Job, createdBy *string)
}

// GroupPublisher is the narrow group-only surface; full Publisher embeds it.
type GroupPublisher interface {
	PublishGroupCreated(group any)
	PublishGroupUpdated(group any)
	PublishGroupDeleted(groupID string)
}

// NopGroupPublisher satisfies GroupPublisher without doing any work.
type NopGroupPublisher struct{}

func (NopGroupPublisher) PublishGroupCreated(any)    {}
func (NopGroupPublisher) PublishGroupUpdated(any)    {}
func (NopGroupPublisher) PublishGroupDeleted(string) {}

// NopPublisher satisfies Publisher without doing any work.
type NopPublisher struct{}

var _ Publisher = NopPublisher{}

func (NopPublisher) PublishServerStatusChanged(string, types.ServerStatus, string) {}
func (NopPublisher) PublishServerStats(*types.ServerStats)                         {}
func (NopPublisher) PublishConsoleLine(*types.ConsoleLine)                         {}
func (NopPublisher) PublishProvisionProgress(*types.ProvisionProgress)             {}
func (NopPublisher) PublishTemplateSyncProgress(*types.TemplateSyncProgress)       {}
func (NopPublisher) PublishTemplateApplyProgress(*types.TemplateApplyProgress)     {}
func (NopPublisher) PublishNodeHeartbeat(string, *types.NodeHeartbeat, time.Time)  {}
func (NopPublisher) PublishNodeHardware(string, *types.DetectedHardware)           {}
func (NopPublisher) PublishServerCreated(string)                                   {}
func (NopPublisher) PublishServerUpdated(string)                                   {}
func (NopPublisher) PublishServerDeleted(string)                                   {}
func (NopPublisher) PublishGroupCreated(any)                                       {}
func (NopPublisher) PublishGroupUpdated(any)                                       {}
func (NopPublisher) PublishGroupDeleted(string)                                    {}
func (NopPublisher) PublishNodeStatusChanged(string, types.NodeLiveStatus)         {}
func (NopPublisher) PublishNodeConnected(string)                                   {}
func (NopPublisher) PublishNodeDisconnected(string)                                {}
func (NopPublisher) PublishNodeRegistered(string, string)                          {}
func (NopPublisher) PublishNodeUpdated(string)                                     {}
func (NopPublisher) PublishNodeLocked(string, string, *time.Time)                  {}
func (NopPublisher) PublishJobUpdated(*types.Job, *string)                         {}

var _ GroupPublisher = NopPublisher{}
