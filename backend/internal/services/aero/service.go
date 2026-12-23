// Package aero ports backend/services/aero/*.ts: Aelion Aero plugin
// tokens, config injection, fleet notify, player management, self-status
// cache, and create-from-Aero server provisioning.
//
// create-from-Aero group/server flows live in create.go (wired via Creator).
package aero

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ports"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Service implements the Aero plugin API business logic: tokens, config
// injection, fleet notify, player management, and self-status caching. It
// satisfies servers.AeroInjector and servers.FleetNotifier structurally.
type Service struct {
	q        *db.Queries
	nodes    *nodes.Manager
	settings *settings.Service
	secrets  *secrets.Manager
	stats    *servers.StatsCache
	redis    *redis.Client
	log      *slog.Logger
	rr       *roundRobinState
}

func NewService(q *db.Queries, nodeManager *nodes.Manager, settingsSvc *settings.Service, secretsMgr *secrets.Manager, stats *servers.StatsCache, rdb *redis.Client) *Service {
	return &Service{
		q:        q,
		nodes:    nodeManager,
		settings: settingsSvc,
		secrets:  secretsMgr,
		stats:    stats,
		redis:    rdb,
		log:      applog.With("aero"),
		rr:       newRoundRobinState(),
	}
}

// findAvailablePort ports the port pick used by findAvailablePortInTx
// (shared with ports.FindAvailablePortForNode).
func (s *Service) findAvailablePort(ctx context.Context, nodeID string) (int32, error) {
	return ports.FindAvailablePortForNode(ctx, s.q, nodeID)
}

func newID() string {
	return store.NewID()
}

// isUniqueViolation ports isUniqueViolation (Prisma P2002 -> Postgres 23505).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
