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
	"sync"
	"time"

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

const (
	// defaultFleetCacheTTL bounds in-memory Aero fleet snapshot caching so
	// high-frequency plugin polling does not storm Postgres/Redis while
	// keeping fleet state fresh (mutations also invalidate immediately).
	defaultFleetCacheTTL = 1500 * time.Millisecond

	// defaultTokenCacheTTL caches valid Aero bearer token hashes briefly to
	// avoid hitting Postgres on every polling request.
	defaultTokenCacheTTL = 5 * time.Second
)

type cachedServersEntry struct {
	items     []AeroServerInfoPayload
	expiresAt time.Time
}

type cachedGroupsEntry struct {
	items     []AeroGroupInfoPayload
	expiresAt time.Time
}

type cachedTokenEntry struct {
	ref       AeroTokenServerRef
	expiresAt time.Time
}

type cachedActorOwnerEntry struct {
	ownerID   string
	hasOwner  bool
	expiresAt time.Time
}

type fleetFlightCall struct {
	wg  sync.WaitGroup
	val any
	err any
}

type aeroCacheState struct {
	mu           sync.RWMutex
	fleetTTL     time.Duration
	tokenTTL     time.Duration
	serversByOwn map[string]cachedServersEntry
	groupsByOwn  map[string]cachedGroupsEntry
	tokenByHash  map[string]cachedTokenEntry
	actorOwner   map[string]cachedActorOwnerEntry
	flightsMu    sync.Mutex
	flights      map[string]*fleetFlightCall
}

func newAeroCacheState() *aeroCacheState {
	return &aeroCacheState{
		fleetTTL:     defaultFleetCacheTTL,
		tokenTTL:     defaultTokenCacheTTL,
		serversByOwn: make(map[string]cachedServersEntry),
		groupsByOwn:  make(map[string]cachedGroupsEntry),
		tokenByHash:  make(map[string]cachedTokenEntry),
		actorOwner:   make(map[string]cachedActorOwnerEntry),
		flights:      make(map[string]*fleetFlightCall),
	}
}

func (c *aeroCacheState) doFlight(key string, fn func() (any, any)) (any, any) {
	c.flightsMu.Lock()
	if call, ok := c.flights[key]; ok {
		c.flightsMu.Unlock()
		call.wg.Wait()
		return call.val, call.err
	}
	call := &fleetFlightCall{}
	call.wg.Add(1)
	c.flights[key] = call
	c.flightsMu.Unlock()

	call.val, call.err = fn()
	call.wg.Done()

	c.flightsMu.Lock()
	delete(c.flights, key)
	c.flightsMu.Unlock()
	return call.val, call.err
}

// Service implements the Aero plugin API business logic: tokens, config
// injection, fleet notify, player management, and self-status caching. It
// satisfies servers.AeroInjector and servers.FleetNotifier structurally.
type Service struct {
	q                    *db.Queries
	nodes                *nodes.Manager
	settings             *settings.Service
	secrets              *secrets.Manager
	stats                *servers.StatsCache
	redis                *redis.Client
	log                  *slog.Logger
	rr                   *roundRobinState
	cache                *aeroCacheState
	isGracefullyDraining func(serverID string) bool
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
		cache:    newAeroCacheState(),
	}
}

// SetGracefulDrainChecker attaches an optional callback that reports whether a
// server is currently inside a graceful-drain shutdown window (F8).
func (s *Service) SetGracefulDrainChecker(fn func(serverID string) bool) {
	if s == nil {
		return
	}
	s.isGracefullyDraining = fn
}

// SetFleetCacheTTL overrides the in-memory fleet snapshot TTL (<= 0 disables caching).
func (s *Service) SetFleetCacheTTL(ttl time.Duration) {
	if s == nil || s.cache == nil {
		return
	}
	s.cache.mu.Lock()
	s.cache.fleetTTL = ttl
	s.cache.mu.Unlock()
}

// InvalidateFleetCache evicts cached Aero fleet snapshots for one owner.
func (s *Service) InvalidateFleetCache(ownerID string) {
	if s == nil || s.cache == nil {
		return
	}
	if ownerID == "" {
		s.InvalidateAllFleetCache()
		return
	}
	s.cache.mu.Lock()
	delete(s.cache.serversByOwn, ownerID)
	delete(s.cache.groupsByOwn, ownerID)
	s.cache.mu.Unlock()
}

// invalidateFleetLists evicts the cached fleet snapshots of all owners. Token and
// owner lookups stay, because a self-status push can't change them.
func (s *Service) invalidateFleetLists() {
	if s == nil || s.cache == nil {
		return
	}
	s.cache.mu.Lock()
	clear(s.cache.serversByOwn)
	clear(s.cache.groupsByOwn)
	s.cache.mu.Unlock()
}

// InvalidateAllFleetCache evicts all cached Aero fleet snapshots, actor-owner
// lookups, and bearer token lookups.
func (s *Service) InvalidateAllFleetCache() {
	if s == nil || s.cache == nil {
		return
	}
	s.cache.mu.Lock()
	clear(s.cache.serversByOwn)
	clear(s.cache.groupsByOwn)
	clear(s.cache.tokenByHash)
	clear(s.cache.actorOwner)
	s.cache.mu.Unlock()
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
