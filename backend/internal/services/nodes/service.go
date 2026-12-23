package nodes

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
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
	log      *slog.Logger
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
		st:       st,
		q:        st.Queries,
		manager:  manager,
		settings: settingsSvc,
		secrets:  secretsMgr,
		cfg:      cfg,
		events:   ev,
		audit:    auditLog,
		log:      applog.With("nodes"),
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
	node, err := q.GetNodeByID(ctx, id)
	if err != nil {
		return nil, err
	}
	bundle := &Bundle{Node: node}
	if res, err := q.GetNodeResourcesByNodeID(ctx, id); err == nil {
		bundle.Resources = &res
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if sec, err := q.GetNodeSecurityByNodeID(ctx, id); err == nil {
		bundle.Security = &sec
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if hw, err := q.GetNodeHardwareByNodeID(ctx, id); err == nil {
		bundle.Hardware = &hw
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if cfgRow, err := q.GetNodeConfigByNodeID(ctx, id); err == nil {
		bundle.Config = &cfgRow
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return bundle, nil
}
