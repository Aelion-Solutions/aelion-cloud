// lifecycle.go ports the generic POST /:id/:action handler from
// backend/services/servers/routes/actions.ts (start/stop/restart/kill):
// validate the action against live status, flip the desired status, run the
// Aero pre-start hook, dispatch the daemon control and publish the result.
//
// REST keeps this sync path (no River tracking row). Jobs API creates for
// SERVER_START/STOP/RESTART use internal/jobs workers, which share
// BuildStartConfig. Idempotency replay and action throttling stay in
// internal/httpapi/routes (ActionThrottler/IdempotencyCache).
package servers

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// LifecycleAction mirrors ServerLifecycleAction ('start' | 'stop' | 'restart' | 'kill').
type LifecycleAction string

const (
	ActionStart   LifecycleAction = "start"
	ActionStop    LifecycleAction = "stop"
	ActionRestart LifecycleAction = "restart"
	ActionKill    LifecycleAction = "kill"
)

// ActionControlTimeout ports the 15_000ms requestNodeControl timeout.
const ActionControlTimeout = 15 * time.Second

type serverLifecycleLock struct {
	mu   sync.Mutex
	refs int
}

// serverOpLockRegistry serializes mutating operations for a single server. It
// is process-wide and shared between the lifecycle and version-change services
// so that, for example, a user Stop issued during a version change cannot
// interleave with the change's own stop/replace/start steps: the two run one
// after the other, and the later intent wins instead of being silently
// overridden.
type serverOpLockRegistry struct {
	mu    sync.Mutex
	locks map[string]*serverLifecycleLock
}

func (r *serverOpLockRegistry) with(serverID string, fn func()) {
	if serverID == "" {
		fn()
		return
	}
	r.mu.Lock()
	if r.locks == nil {
		r.locks = make(map[string]*serverLifecycleLock)
	}
	entry := r.locks[serverID]
	if entry == nil {
		entry = &serverLifecycleLock{}
		r.locks[serverID] = entry
	}
	entry.refs++
	r.mu.Unlock()

	entry.mu.Lock()
	defer func() {
		entry.mu.Unlock()
		r.mu.Lock()
		entry.refs--
		if entry.refs == 0 && r.locks[serverID] == entry {
			delete(r.locks, serverID)
		}
		r.mu.Unlock()
	}()
	fn()
}

// serverOps serializes per-server lifecycle and version-change operations.
var serverOps = &serverOpLockRegistry{locks: make(map[string]*serverLifecycleLock)}

// LifecycleService implements the start/stop/restart/kill business logic.
type LifecycleService struct {
	q     *db.Queries
	nodes *nodes.Manager
	aero  AeroInjector
	mods  ModuleSyncer
	pub   events.Publisher
	log   *slog.Logger

	drainMu     sync.RWMutex
	draining    map[string]struct{}
	drainBridge GracefulDrainBridge
}

// SetModuleSyncer wires the module list check before start and restart.
func (s *LifecycleService) SetModuleSyncer(m ModuleSyncer) { s.mods = m }

func NewLifecycleService(q *db.Queries, nodeManager *nodes.Manager, aero AeroInjector, pub events.Publisher) *LifecycleService {
	if aero == nil {
		aero = NopAeroInjector{}
	}
	if pub == nil {
		pub = events.NopPublisher{}
	}
	return &LifecycleService{
		q:           q,
		nodes:       nodeManager,
		aero:        aero,
		pub:         pub,
		log:         applog.With("server"),
		draining:    make(map[string]struct{}),
	}
}

func (s *LifecycleService) withServerLock(serverID string, fn func()) {
	serverOps.with(serverID, fn)
}

func (s *LifecycleService) revertStatusOnRPCFailure(ctx context.Context, server db.Server, desiredStatus db.ServerStatus, action LifecycleAction) {
	if server.Status == "" || server.Status == desiredStatus {
		return
	}
	revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.q.UpdateServerStatusOnly(revertCtx, db.UpdateServerStatusOnlyParams{
		ID:     server.ID,
		Status: server.Status,
	}); err != nil {
		s.log.Warn("Failed to revert server status after lifecycle RPC error",
			"source", "server", "serverId", server.ID, "action", action,
			"previousStatus", server.Status, "error", err)
		return
	}
	s.log.Warn("Reverted server status after lifecycle RPC error",
		"source", "server", "serverId", server.ID, "action", action, "revertedStatus", server.Status)
}

type startConfigFields struct {
	id             string
	name           string
	port           int32
	memory         int32
	javaPath       *string
	jvmArgs        []byte
	serverArgs     []byte
	environment    []byte
	restartOnCrash bool
	maxRestarts    int32
}

func buildStartConfigFromFields(f startConfigFields) *types.ServerStartConfig {
	javaPath := "java"
	if f.javaPath != nil && *f.javaPath != "" {
		javaPath = *f.javaPath
	}
	return &types.ServerStartConfig{
		Id:             f.id,
		Name:           f.name,
		Port:           f.port,
		Memory:         f.memory,
		JavaPath:       javaPath,
		JvmArgs:        common.StringsFromJSON(f.jvmArgs),
		ServerArgs:     common.StringsFromJSON(f.serverArgs),
		Environment:    common.StringMapFromJSON(f.environment),
		RestartOnCrash: f.restartOnCrash,
		MaxRestarts:    f.maxRestarts,
	}
}

// BuildStartConfig builds the daemon ServerStartConfig from persisted server
// fields. Shared by REST lifecycle, Jobs API workers, and snapshot-restore
// auto-start so start behavior stays consistent across paths.
func BuildStartConfig(server db.Server) *types.ServerStartConfig {
	return buildStartConfigFromFields(startConfigFields{
		id: server.ID, name: server.Name, port: server.Port, memory: server.Memory,
		javaPath: server.JavaPath, jvmArgs: server.JvmArgs, serverArgs: server.ServerArgs,
		environment: server.Environment, restartOnCrash: server.RestartOnCrash, maxRestarts: server.MaxRestarts,
	})
}

func lifecycleControl(action LifecycleAction, server db.Server) controls.Builder {
	switch action {
	case ActionStart:
		return controls.StartServerFromConfig(BuildStartConfig(server))
	case ActionStop:
		return controls.StopServer(server.ID)
	case ActionRestart:
		return controls.RestartServer(server.ID)
	case ActionKill:
		return controls.KillServer(server.ID)
	default:
		return nil
	}
}

func lifecycleDesiredStatus(action LifecycleAction) db.ServerStatus {
	switch action {
	case ActionStart:
		return db.ServerStatusSTARTING
	case ActionStop:
		return db.ServerStatusSTOPPING
	case ActionRestart:
		return db.ServerStatusRESTARTING
	default: // kill
		return db.ServerStatusSTOPPED
	}
}

// ValidateAction ports the live-status guard (caller mistakes -> 400).
func ValidateAction(action LifecycleAction, liveStatus types.ServerStatus) *common.ServiceError {
	if action == ActionStart && (liveStatus == types.ServerStatus_SERVER_STATUS_RUNNING ||
		liveStatus == types.ServerStatus_SERVER_STATUS_STARTING ||
		liveStatus == types.ServerStatus_SERVER_STATUS_RESTARTING) {
		return common.Err("Server is already running or starting", "INVALID_ACTION")
	}
	if (action == ActionStop || action == ActionRestart || action == ActionKill) &&
		(liveStatus == types.ServerStatus_SERVER_STATUS_STOPPED || liveStatus == types.ServerStatus_SERVER_STATUS_STOPPING) {
		return common.Err("Server is already stopped or stopping", "INVALID_ACTION")
	}
	return nil
}

// PerformAction ports the body of the generic /:id/:action handler from
// "Set desired status before daemon work" through the daemon dispatch and
// publish. The caller is responsible for: idempotency replay/storage,
// action-throttle check, server lookup + live-status validation (via
// ValidateAction), access control and audit logging.
func (s *LifecycleService) PerformAction(ctx context.Context, server db.Server, action LifecycleAction) (message string, newStatus types.ServerStatus, svcErr *common.ServiceError) {
	s.withServerLock(server.ID, func() {
		message, newStatus, svcErr = s.performActionLocked(ctx, server, action)
	})
	return message, newStatus, svcErr
}

func (s *LifecycleService) performActionLocked(ctx context.Context, server db.Server, action LifecycleAction) (message string, newStatus types.ServerStatus, svcErr *common.ServiceError) {
	desiredStatus := lifecycleDesiredStatus(action)

	var updateErr error
	if action == ActionStart {
		updateErr = s.q.UpdateServerStatusStarting(ctx, server.ID)
	} else {
		updateErr = s.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: server.ID, Status: desiredStatus})
	}
	if updateErr != nil {
		return "", types.ServerStatus_SERVER_STATUS_UNSPECIFIED, common.Err(updateErr.Error(), "ACTION_ERROR")
	}

	if server.NodeID != "" && (action == ActionStop || action == ActionKill) {
		s.nodes.RemoveServerFromHeartbeat(server.NodeID, server.ID)
	}

	if action == ActionStart || action == ActionRestart {
		if err := s.aero.EnsureRuntimeConfig(ctx, server.ID); err != nil {
			s.log.Warn("Aero runtime config inject before start failed", "source", "server", "serverId", server.ID, "error", err)
		}
		syncModulesBeforeStart(ctx, s.mods, s.log, server.ID)
	}

	result := s.nodes.RequestNodeControl(ctx, server.NodeID, lifecycleControl(action, server), ActionControlTimeout, true)
	if result == nil {
		s.revertStatusOnRPCFailure(ctx, server, desiredStatus, action)
		return "", types.ServerStatus_SERVER_STATUS_UNSPECIFIED, common.Err(fmt.Sprintf("Node is unavailable for %s operation", action), "ACTION_NODE_UNAVAILABLE")
	}
	if !result.Success {
		s.revertStatusOnRPCFailure(ctx, server, desiredStatus, action)
		msg := result.Error
		if msg == "" {
			msg = fmt.Sprintf("Failed to %s server", action)
		}
		return "", types.ServerStatus_SERVER_STATUS_UNSPECIFIED, common.Err(msg, "ACTION_FAILED")
	}

	statusEnum := lifecycleStatusEnum(action)
	s.pub.PublishServerStatusChanged(server.ID, statusEnum, "")

	return fmt.Sprintf("Server %s triggered successfully", action), statusEnum, nil
}

func lifecycleStatusEnum(action LifecycleAction) types.ServerStatus {
	switch action {
	case ActionStart:
		return types.ServerStatus_SERVER_STATUS_STARTING
	case ActionStop:
		return types.ServerStatus_SERVER_STATUS_STOPPING
	case ActionRestart:
		return types.ServerStatus_SERVER_STATUS_RESTARTING
	default: // kill
		return types.ServerStatus_SERVER_STATUS_STOPPED
	}
}
