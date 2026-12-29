// service.go is the groups domain entry point.
package groups

import (
	"context"
	"log/slog"
	"sync"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type groupScalingLock struct {
	mu   sync.Mutex
	refs int
}

// Service ports backend/services/groups/*.
type Service struct {
	q               *db.Queries
	nodes           *nodes.Manager
	servers         *servers.Service
	access          *servers.AccessService
	settings        *settings.Service
	templates       *templatessvc.Service
	topology        *topology.Service
	aero            *aero.Service
	readinessLookup func(ctx context.Context, serverID string) (aero.ReadinessSnapshot, bool)
	publisher       events.Publisher
	jobs            *jobs.Dispatcher
	// fullRolloutQueued tells whether the job of a group's full rollout can still run.
	fullRolloutQueued func(ctx context.Context, groupID string) (bool, error)
	scaler            *AutoScaler
	log               *slog.Logger

	scalingMu    sync.Mutex
	scalingLocks map[string]*groupScalingLock

	nodePurgeMu    sync.Mutex
	nodePurgeLocks map[string]*groupScalingLock
}

// NewService constructs the groups service.
func NewService(
	q *db.Queries,
	nodeManager *nodes.Manager,
	serversSvc *servers.Service,
	access *servers.AccessService,
	settingsSvc *settings.Service,
	templatesSvc *templatessvc.Service,
	topologySvc *topology.Service,
	aeroSvc *aero.Service,
	publisher events.Publisher,
	jobDispatcher *jobs.Dispatcher,
) *Service {
	if publisher == nil {
		publisher = events.NopPublisher{}
	}
	return &Service{
		q:              q,
		nodes:          nodeManager,
		servers:        serversSvc,
		access:         access,
		settings:       settingsSvc,
		templates:      templatesSvc,
		topology:       topologySvc,
		aero:           aeroSvc,
		publisher:      publisher,
		jobs:           jobDispatcher,
		log:            applog.With("groups"),
		scalingLocks:   make(map[string]*groupScalingLock),
		nodePurgeLocks: make(map[string]*groupScalingLock),
	}
}

// withNodePurgeLock serializes offline ephemeral purge vs stale member reclaim
// per node so concurrent loops never double-delete or race on the same server.
func (s *Service) withNodePurgeLock(nodeID string, fn func()) {
	if nodeID == "" {
		fn()
		return
	}
	s.nodePurgeMu.Lock()
	if s.nodePurgeLocks == nil {
		s.nodePurgeLocks = make(map[string]*groupScalingLock)
	}
	entry := s.nodePurgeLocks[nodeID]
	if entry == nil {
		entry = &groupScalingLock{}
		s.nodePurgeLocks[nodeID] = entry
	}
	entry.refs++
	s.nodePurgeMu.Unlock()

	entry.mu.Lock()
	defer func() {
		entry.mu.Unlock()
		s.nodePurgeMu.Lock()
		entry.refs--
		if entry.refs == 0 && s.nodePurgeLocks[nodeID] == entry {
			delete(s.nodePurgeLocks, nodeID)
		}
		s.nodePurgeMu.Unlock()
	}()
	fn()
}

// withGroupScalingLock serializes read-modify-write updates to a group's
// scaling JSONB document so scaler events and operator mutations cannot
// overwrite each other. Callers must not perform publish/reload calls inside fn.
func (s *Service) withGroupScalingLock(groupID string, fn func()) {
	s.scalingMu.Lock()
	if s.scalingLocks == nil {
		s.scalingLocks = make(map[string]*groupScalingLock)
	}
	entry := s.scalingLocks[groupID]
	if entry == nil {
		entry = &groupScalingLock{}
		s.scalingLocks[groupID] = entry
	}
	entry.refs++
	s.scalingMu.Unlock()

	entry.mu.Lock()
	defer func() {
		entry.mu.Unlock()
		s.scalingMu.Lock()
		entry.refs--
		if entry.refs == 0 && s.scalingLocks[groupID] == entry {
			delete(s.scalingLocks, groupID)
		}
		s.scalingMu.Unlock()
	}()
	fn()
}

// SetJobs wires the River dispatcher after construction (avoids duplicate Service instances).
func (s *Service) SetJobs(d *jobs.Dispatcher) {
	s.jobs = d
	s.fullRolloutQueued = nil
	if d != nil {
		s.fullRolloutQueued = d.IsGroupRolloutQueued
	}
}

// SetScaler wires the active auto-scaler loop so group updates can wake it.
func (s *Service) SetScaler(a *AutoScaler) { s.scaler = a }

// Scaler returns the auto-scaler engine bound to this service.
func (s *Service) Scaler() *AutoScaler {
	return &AutoScaler{svc: s}
}
