package eventbus

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Publisher implements internal/rpc/events.Publisher on top of Bus,
// converting each domain call into the matching PanelEvent/ConsoleEvent
// (ports the individual publishXxx helpers in backend/rpc/publish.ts /
// daemon-service.ts that all funnel into rpcEventBus.publishPanel /
// publishConsole).
type Publisher struct {
	bus   *Bus
	q     *db.Queries
	nodes *nodes.Manager
	log   *slog.Logger
}

// NewPublisher builds the real Publisher wired to bus. q is used by
// PublishServerCreated/Updated and node panel events to load rows for the
// event payload. Call SetNodeManager once the nodes.Manager exists.
func NewPublisher(bus *Bus, q *db.Queries) *Publisher {
	return &Publisher{bus: bus, q: q, log: applog.With("rpc")}
}

// SetNodeManager wires live connection state for nodeUpdated publishes.
func (p *Publisher) SetNodeManager(nodeManager *nodes.Manager) {
	p.nodes = nodeManager
}

var _ events.Publisher = (*Publisher)(nil)

// PublishServerStatusChanged ports publishPanelEvent({ serverStatusChanged }).
func (p *Publisher) PublishServerStatusChanged(serverID string, status types.ServerStatus, reason string) {
	ev := &types.ServerStatusEvent{ServerId: serverID, Status: status}
	if reason != "" {
		ev.Reason = &reason
	}
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerStatusChanged{ServerStatusChanged: ev}})
}

// PublishServerStats ports publishPanelEvent({ serverStats }).
func (p *Publisher) PublishServerStats(stats *types.ServerStats) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerStats{ServerStats: stats}})
}

// PublishConsoleLine ports rpcEventBus.publishConsole(serverId, { line }).
func (p *Publisher) PublishConsoleLine(line *types.ConsoleLine) {
	p.bus.PublishConsole(line.GetServerId(), &types.ConsoleEvent{Event: &types.ConsoleEvent_Line{Line: line}})
}

// PublishProvisionProgress ports publishPanelEvent({ provisionProgress }).
func (p *Publisher) PublishProvisionProgress(ev *types.ProvisionProgress) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ProvisionProgress{ProvisionProgress: ev}})
}

// PublishTemplateSyncProgress ports publishPanelEvent({ templateSyncProgress }).
func (p *Publisher) PublishTemplateSyncProgress(ev *types.TemplateSyncProgress) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_TemplateSyncProgress{TemplateSyncProgress: ev}})
}

// PublishTemplateApplyProgress ports publishPanelEvent({ templateApplyProgress }).
func (p *Publisher) PublishTemplateApplyProgress(ev *types.TemplateApplyProgress) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_TemplateApplyProgress{TemplateApplyProgress: ev}})
}

// PublishNodeHeartbeat ports publishPanelEvent({ nodeHeartbeat }). The wall-
// clock arg mirrors the Events interface (used upstream for bookkeeping);
// TS's nodeHeartbeat payload carries its own timestamp field.
func (p *Publisher) PublishNodeHeartbeat(nodeID string, hb *types.NodeHeartbeat, at time.Time) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_NodeHeartbeat{NodeHeartbeat: hb}})
}

// PublishNodeHardware ports publishPanelEvent({ nodeHardware }).
func (p *Publisher) PublishNodeHardware(nodeID string, hw *types.DetectedHardware) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_NodeHardware{NodeHardware: hw}})
}

// PublishServerCreated ports publishServerCreated: loads the full row (the
// Publisher interface only carries the ID at these call sites) and emits
// serverCreated.
func (p *Publisher) PublishServerCreated(serverID string) {
	p.publishServerSnapshot(serverID, func(s *types.Server) *services.PanelEvent {
		return &services.PanelEvent{Event: &services.PanelEvent_ServerCreated{ServerCreated: s}}
	})
}

// PublishServerUpdated ports publishServerUpdated / publishNodeUpdatedById's
// pattern applied to servers: reload by ID, emit serverUpdated.
func (p *Publisher) PublishServerUpdated(serverID string) {
	p.publishServerSnapshot(serverID, func(s *types.Server) *services.PanelEvent {
		return &services.PanelEvent{Event: &services.PanelEvent_ServerUpdated{ServerUpdated: s}}
	})
}

// PublishServerDeleted ports publishServerDeleted (the row is already gone,
// so only the ID is available/needed).
func (p *Publisher) PublishServerDeleted(serverID string) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerDeleted{ServerDeleted: serverID}})
}

// PublishGroupDeleted ports publishGroupDeleted.
func (p *Publisher) PublishGroupDeleted(groupID string) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_GroupDeleted{GroupDeleted: groupID}})
}

// PublishGroupCreated ports publishGroupCreated.
func (p *Publisher) PublishGroupCreated(group any) {
	if g, ok := group.(groups.Data); ok {
		p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_GroupCreated{GroupCreated: groups.ToProto(g)}})
	}
}

// PublishGroupUpdated ports publishGroupUpdated.
func (p *Publisher) PublishGroupUpdated(group any) {
	if g, ok := group.(groups.Data); ok {
		p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_GroupUpdated{GroupUpdated: groups.ToProto(g)}})
	}
}

var _ events.GroupPublisher = (*Publisher)(nil)

const publishQueryTimeout = 5 * time.Second

func (p *Publisher) publishServerSnapshot(serverID string, build func(*types.Server) *services.PanelEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), publishQueryTimeout)
	defer cancel()
	row, err := p.q.GetServerByID(ctx, serverID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			p.log.Error("Failed to load server for panel publish", "serverId", serverID, "error", err)
		}
		return
	}
	p.bus.PublishPanel(build(servers.ToProto(row)))
}

// PublishNodeStatusChanged ports publishNodeStatus.
func (p *Publisher) PublishNodeStatusChanged(nodeID string, status types.NodeLiveStatus) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_NodeStatusChanged{
		NodeStatusChanged: &types.NodeStatusEvent{NodeId: nodeID, Status: status},
	}})
}

// PublishNodeConnected ports nodeConnected panel event.
func (p *Publisher) PublishNodeConnected(nodeID string) {
	p.PublishNodeStatusChanged(nodeID, types.NodeLiveStatus_NODE_LIVE_STATUS_ONLINE)
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_NodeConnected{NodeConnected: nodeID}})
}

// PublishNodeDisconnected ports nodeDisconnected panel event.
func (p *Publisher) PublishNodeDisconnected(nodeID string) {
	p.PublishNodeStatusChanged(nodeID, types.NodeLiveStatus_NODE_LIVE_STATUS_OFFLINE)
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_NodeDisconnected{NodeDisconnected: nodeID}})
}

// PublishNodeRegistered ports publishNodeRegistered.
func (p *Publisher) PublishNodeRegistered(nodeID, hostname string) {
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_NodeRegistered{
		NodeRegistered: &types.NodeRegisteredEvent{NodeId: nodeID, Hostname: hostname},
	}})
}

// PublishNodeUpdated ports publishNodeUpdatedById.
func (p *Publisher) PublishNodeUpdated(nodeID string) {
	ctx, cancel := context.WithTimeout(context.Background(), publishQueryTimeout)
	defer cancel()
	bundle, err := nodes.LoadBundle(ctx, p.q, nodeID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			p.log.Error("Failed to load node for panel publish", "nodeId", nodeID, "error", err)
		}
		return
	}
	var conn *nodes.Connection
	connected := false
	if p.nodes != nil {
		conn = p.nodes.GetConnection(nodeID)
		connected = conn != nil
	}
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_NodeUpdated{
		NodeUpdated: nodes.ToProto(bundle, connected, conn),
	}})
}

// PublishNodeLocked ports publishNodeLocked.
func (p *Publisher) PublishNodeLocked(nodeID, reason string, lockedUntil *time.Time) {
	ev := &types.NodeLockedEvent{NodeId: nodeID, Reason: reason}
	if lockedUntil != nil {
		ev.LockedUntil = timestamppb.New(*lockedUntil)
	}
	p.bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_NodeLocked{NodeLocked: ev}})
}

// PublishJobUpdated ports publishJobUpdated / publishJobToUser.
func (p *Publisher) PublishJobUpdated(job *types.Job, createdBy *string) {
	ev := &services.PanelEvent{Event: &services.PanelEvent_JobUpdated{JobUpdated: job}}
	if createdBy != nil && *createdBy != "" {
		p.bus.PublishJobToUser(*createdBy, ev)
		return
	}
	p.bus.PublishPanel(ev)
}

// PublishLog ports publishRpcLog / rpcEventBus.publishLog. Kept as a plain
// method (not part of events.Publisher) so internal/store's log sink can
// depend on the narrow store.LogPublisher interface instead of the full
// Publisher surface.
func (p *Publisher) PublishLog(entry *types.LogEntry) {
	p.bus.PublishLog(entry)
}

var _ store.LogPublisher = (*Publisher)(nil)

// PublishSystemLog implements store.LogPublisher, ports
// publishSystemLogToRpc / systemLogRecordToLogEntry: called by the
// system-log persist path (internal/store.LogSink) right after a row is
// written, so SubscribeLogs sees it live.
func (p *Publisher) PublishSystemLog(rec store.SystemLogRecord) {
	entry := &types.LogEntry{
		Id:        rec.ID,
		Source:    mappers.LogSourceFromDb(string(rec.Source)),
		Level:     mappers.LogLevelFromDb(string(rec.Level)),
		Message:   rec.Message,
		NodeId:    rec.NodeID,
		ServerId:  rec.ServerID,
		UserId:    rec.UserID,
		Timestamp: timestamppb.New(rec.Timestamp),
	}
	if len(rec.Context) > 0 {
		ctxStr := string(rec.Context)
		entry.Context = &ctxStr
	}
	p.PublishLog(entry)
}
