package nodes

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Service ports backend/services/node.ts (crud/auth/config modules).
type Service struct {
	st       *store.Store
	q        *db.Queries
	manager  *Manager
	settings *settings.Service
	secrets  *secrets.Manager
	cfg      *config.Config
	events   events.Events
	audit    *audit.Logger
	leader   *ha.Manager
	log      *slog.Logger

	drainMu sync.Mutex
	drains  map[string]*nodeDrainRun
	// drainEvacuator continues stored drains after a panel restart.
	drainEvacuator DrainEvacuator
	drainPoll      time.Duration
	drainRetry     time.Duration
}

func NewService(
	st *store.Store,
	manager *Manager,
	settingsSvc *settings.Service,
	secretsMgr *secrets.Manager,
	cfg *config.Config,
	ev events.Events,
	auditLog *audit.Logger,
) *Service {
	if ev == nil {
		ev = events.Nop{}
	}
	return &Service{
		st:         st,
		q:          st.Queries,
		manager:    manager,
		settings:   settingsSvc,
		secrets:    secretsMgr,
		cfg:        cfg,
		events:     ev,
		audit:      auditLog,
		log:        applog.With("nodes"),
		drains:     make(map[string]*nodeDrainRun),
		drainPoll:  nodeDrainPollInterval,
		drainRetry: nodeDrainRetryInterval,
	}
}

// SetLeader attaches an optional HA distributed leader manager for background
// security enforcement loops.
func (s *Service) SetLeader(leader *ha.Manager) {
	if s != nil {
		s.leader = leader
	}
}

// SetEvents swaps the event sink (phases 3/4 provide the real implementation).
func (s *Service) SetEvents(ev events.Events) {
	if ev == nil {
		ev = events.Nop{}
	}
	s.events = ev
}

// Manager exposes the node manager (used by routes and the RPC layer).
func (s *Service) Manager() *Manager { return s.manager }

// loadBundle fetches a node with its satellite rows (nil satellites when absent).
func (s *Service) loadBundle(ctx context.Context, q *db.Queries, id string) (*Bundle, error) {
	return LoadBundle(ctx, q, id)
}
