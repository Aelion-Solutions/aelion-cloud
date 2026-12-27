// Package ha provides Redis-backed distributed leader election leases for
// multi-panel high availability deployments, with graceful single-panel
// fallback when Redis is disabled or unavailable.
package ha

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

const (
	defaultKeyPrefix = "aelion:ha:leader:"
	defaultLeaseTTL  = 45 * time.Second
	minLeaseTTL      = 300 * time.Millisecond
	renewOpTimeout   = 5 * time.Second
	releaseOpTimeout = 5 * time.Second

	// Named distributed leader locks for singleton background loops.
	LockAutoScaler           = "autoscaler"
	LockReconciliation       = "reconciliation"
	LockSchedules            = "schedules"
	LockPluginUpdateChecker  = "plugin-update-checker"
	LockMetricsCollector     = "metrics-collector"
	LockBackupScheduler      = "backup-scheduler"
	LockConsoleLogPruner     = "console-log-pruner"
	LockProvisioningRecovery = "provisioning-recovery"
	LockTrackingRecovery     = "tracking-recovery"
	LockNodeSecurityEnforcer = "node-security-enforcer"

	TTLAutoScaler           = 45 * time.Second
	TTLReconciliation       = 60 * time.Second
	TTLSchedules            = 45 * time.Second
	TTLPluginUpdateChecker  = 120 * time.Second
	TTLMetricsCollector     = 90 * time.Second
	TTLBackupScheduler      = 90 * time.Second
	TTLConsoleLogPruner     = 90 * time.Second
	TTLProvisioningRecovery = 60 * time.Second
	TTLTrackingRecovery     = 60 * time.Second
	TTLNodeSecurityEnforcer = 120 * time.Second
)

// renewLeaseLua atomically extends the lease TTL only if the key is still
// owned by this panel instance.
const renewLeaseLua = `if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("PEXPIRE", KEYS[1], ARGV[2])
else
	return 0
end`

// releaseLeaseLua atomically deletes the lease key only if it is still owned
// by this panel instance.
const releaseLeaseLua = `if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
else
	return 0
end`

// RedisBackend is the minimal Redis command subset required by the distributed
// lease manager. *redis.Client is wrapped automatically by NewManager; tests
// can pass a pure-Go in-memory backend without opening any sockets.
type RedisBackend interface {
	SetNX(ctx context.Context, key, value string, ttl time.Duration) (bool, error)
	Eval(ctx context.Context, script string, keys []string, args ...any) (any, error)
}

type goRedisBackend struct {
	rdb *redis.Client
}

func (b goRedisBackend) SetNX(ctx context.Context, key, value string, ttl time.Duration) (bool, error) {
	ttlMs := ttl.Milliseconds()
	if ttlMs < 1 {
		ttlMs = 1
	}
	res, err := b.rdb.Do(ctx, "SET", key, value, "NX", "PX", ttlMs).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	str, ok := res.(string)
	return ok && strings.EqualFold(str, "OK"), nil
}

func (b goRedisBackend) Eval(ctx context.Context, script string, keys []string, args ...any) (any, error) {
	return b.rdb.Eval(ctx, script, keys, args...).Result()
}

// Status is exposed on GET /api/system/health to report HA leadership state.
type Status struct {
	Enabled     bool     `json:"enabled"`
	InstanceID  string   `json:"instanceId"`
	ActiveLocks []string `json:"activeLocks"`
}

// Options customizes a Manager instance.
type Options struct {
	InstanceID string
	KeyPrefix  string
	Logger     *slog.Logger
}

type activeLease struct {
	key    string
	ttl    time.Duration
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

// Manager coordinates Redis-backed distributed leader leases across multiple
// Panel replicas behind a load balancer. A nil *Manager is safe to use and
// behaves as an always-leader single-panel instance.
type Manager struct {
	backend    RedisBackend
	enabled    bool
	instanceID string
	keyPrefix  string
	log        *slog.Logger

	mu     sync.Mutex
	leases map[string]*activeLease
	closed bool
}

// NewManager constructs a Redis-backed leader Manager. When rdb is nil, HA
// locking is disabled and the panel operates in single-panel always-leader mode.
func NewManager(rdb *redis.Client, opts ...Options) *Manager {
	var backend RedisBackend
	if rdb != nil {
		backend = goRedisBackend{rdb: rdb}
	}
	return NewManagerWithBackend(backend, opts...)
}

// NewManagerWithBackend constructs a Manager over an explicit RedisBackend
// (primarily for unit tests and custom Redis wrappers).
func NewManagerWithBackend(backend RedisBackend, opts ...Options) *Manager {
	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	prefix := strings.TrimSpace(opt.KeyPrefix)
	if prefix == "" {
		prefix = defaultKeyPrefix
	}
	instanceID := strings.TrimSpace(opt.InstanceID)
	if instanceID == "" {
		instanceID = generateInstanceID()
	}
	logger := opt.Logger
	if logger == nil {
		logger = applog.With("ha")
	}
	return &Manager{
		backend:    backend,
		enabled:    backend != nil,
		instanceID: instanceID,
		keyPrefix:  prefix,
		log:        logger,
		leases:     make(map[string]*activeLease),
	}
}

func generateInstanceID() string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "panel"
	}
	host = sanitizeIDPart(host)
	var suffix [6]byte
	_, _ = rand.Read(suffix[:])
	return fmt.Sprintf("%s-%d-%s", host, os.Getpid(), hex.EncodeToString(suffix[:]))
}

func sanitizeIDPart(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "panel"
	}
	if len(out) > 48 {
		return out[:48]
	}
	return out
}

func sanitizeLogVal(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), "\r", ""), "\n", "")
}

// Enabled reports whether distributed Redis leader locking is active.
func (m *Manager) Enabled() bool {
	return m != nil && m.enabled
}

// InstanceID returns this panel replica's unique leader identity.
func (m *Manager) InstanceID() string {
	if m == nil {
		return ""
	}
	return m.instanceID
}

// ActiveLocks returns a sorted list of lock names currently held by this instance.
func (m *Manager) ActiveLocks() []string {
	if m == nil {
		return []string{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.leases) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(m.leases))
	for name := range m.leases {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Status returns the HA leadership summary for /api/system/health.
func (m *Manager) Status() Status {
	if m == nil {
		return Status{
			Enabled:     false,
			InstanceID:  "",
			ActiveLocks: []string{},
		}
	}
	return Status{
		Enabled:     m.enabled,
		InstanceID:  m.instanceID,
		ActiveLocks: m.ActiveLocks(),
	}
}

// IsLeader reports whether this instance currently holds the named lease
// (always true when m is nil or HA locking is disabled).
func (m *Manager) IsLeader(lockName string) bool {
	if m == nil || !m.enabled {
		return true
	}
	name := strings.TrimSpace(lockName)
	if name == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.leases[name]
	return ok
}

// AcquireOrHold ensures this panel instance holds the distributed lease for
// lockName. If already held, it returns true immediately while the background
// renewer keeps the lease alive every ttl/3. When HA locking is enabled and
// Redis returns an error, AcquireOrHold fails closed (returns false) to prevent
// multi-panel split-brain execution.
func (m *Manager) AcquireOrHold(ctx context.Context, lockName string, ttl time.Duration) bool {
	_, ok := m.acquireOrHoldEntry(ctx, lockName, ttl)
	return ok
}

// AcquireOrHoldContext ensures this panel instance holds the distributed lease
// for lockName and returns a lease-fenced child context derived from ctx that
// is immediately cancelled if lease renewal fails or leadership is lost.
// Callers must invoke the returned cancel function when their tick finishes.
func (m *Manager) AcquireOrHoldContext(ctx context.Context, lockName string, ttl time.Duration) (context.Context, context.CancelFunc, bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	entry, ok := m.acquireOrHoldEntry(ctx, lockName, ttl)
	if !ok {
		return nil, func() {}, false
	}
	if entry == nil || entry.ctx == nil {
		return ctx, func() {}, true
	}
	fenced, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(entry.ctx, cancel)
	return fenced, func() {
		stop()
		cancel()
	}, true
}

func (m *Manager) acquireOrHoldEntry(ctx context.Context, lockName string, ttl time.Duration) (*activeLease, bool) {
	if m == nil || !m.enabled {
		return nil, true
	}
	name := strings.TrimSpace(lockName)
	if name == "" {
		return nil, false
	}
	if ttl <= 0 {
		ttl = defaultLeaseTTL
	}
	if ttl < minLeaseTTL {
		ttl = minLeaseTTL
	}
	if ctx == nil {
		ctx = context.Background()
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, false
	}
	if existing, held := m.leases[name]; held {
		m.mu.Unlock()
		return existing, true
	}
	m.mu.Unlock()

	key := m.keyPrefix + name
	acqCtx, cancel := context.WithTimeout(ctx, renewOpTimeout)
	acquired, err := m.backend.SetNX(acqCtx, key, m.instanceID, ttl)
	cancel()
	if err != nil {
		// Fail closed in multi-panel HA mode so a transient Redis outage never
		// triggers split-brain execution across multiple panel replicas.
		m.log.Warn("Redis unavailable for HA leader lock; failing closed",
			"lock", sanitizeLogVal(name),
			"error", err,
		)
		return nil, false
	}
	if !acquired {
		return nil, false
	}

	renewCtx, renewCancel := context.WithCancel(context.Background())
	entry := &activeLease{
		key:    key,
		ttl:    ttl,
		ctx:    renewCtx,
		cancel: renewCancel,
		done:   make(chan struct{}),
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		renewCancel()
		close(entry.done)
		_ = m.releaseKey(context.Background(), name, key)
		return nil, false
	}
	if existing, already := m.leases[name]; already {
		m.mu.Unlock()
		renewCancel()
		close(entry.done)
		return existing, true
	}
	m.leases[name] = entry
	m.mu.Unlock()

	go m.renewLoop(renewCtx, name, entry)
	m.log.Info("Acquired HA leader lock",
		"lock", sanitizeLogVal(name),
		"instanceId", m.instanceID,
		"ttlMs", ttl.Milliseconds(),
	)
	return entry, true
}

// RunIfLeader executes fn with a lease-fenced context only when this panel
// instance acquires or holds the distributed lease for lockName. Returns true
// if fn was executed.
func (m *Manager) RunIfLeader(ctx context.Context, lockName string, ttl time.Duration, fn func(context.Context)) bool {
	leaseCtx, releaseCtx, ok := m.AcquireOrHoldContext(ctx, lockName, ttl)
	if !ok {
		return false
	}
	defer releaseCtx()
	if fn != nil {
		fn(leaseCtx)
	}
	return true
}

func (m *Manager) renewLoop(ctx context.Context, name string, entry *activeLease) {
	defer close(entry.done)
	interval := entry.ttl / 3
	if interval < 50*time.Millisecond {
		interval = 50 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			opCtx, cancel := context.WithTimeout(ctx, renewOpTimeout)
			res, err := m.backend.Eval(opCtx, renewLeaseLua, []string{entry.key}, m.instanceID, entry.ttl.Milliseconds())
			cancel()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				m.log.Warn("Failed to renew HA leader lock; dropping local lease",
					"lock", sanitizeLogVal(name),
					"error", err,
				)
				m.evictLease(name, entry)
				entry.cancel()
				return
			}
			if !luaReplyPositive(res) {
				m.log.Warn("Lost HA leader lock ownership during renewal",
					"lock", sanitizeLogVal(name),
					"instanceId", m.instanceID,
				)
				m.evictLease(name, entry)
				entry.cancel()
				return
			}
		}
	}
}

func (m *Manager) evictLease(name string, entry *activeLease) {
	m.mu.Lock()
	if m.leases[name] == entry {
		delete(m.leases, name)
	}
	m.mu.Unlock()
}

// Release stops renewal and atomically releases the named lock in Redis if
// owned by this instance.
func (m *Manager) Release(ctx context.Context, lockName string) error {
	if m == nil || !m.enabled {
		return nil
	}
	name := strings.TrimSpace(lockName)
	if name == "" {
		return nil
	}
	m.mu.Lock()
	entry, ok := m.leases[name]
	if ok {
		delete(m.leases, name)
	}
	m.mu.Unlock()

	if !ok {
		return nil
	}
	entry.cancel()
	waitLeaseDone(ctx, entry.done)
	return m.releaseKey(ctx, name, entry.key)
}

// ReleaseAll stops all background renewers and releases every active Redis
// leader lock held by this instance (invoked during graceful shutdown).
func (m *Manager) ReleaseAll(ctx context.Context) error {
	if m == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	m.mu.Lock()
	m.closed = true
	entries := make(map[string]*activeLease, len(m.leases))
	for name, entry := range m.leases {
		entries[name] = entry
		delete(m.leases, name)
	}
	m.mu.Unlock()

	if !m.enabled || len(entries) == 0 {
		return nil
	}

	for _, entry := range entries {
		entry.cancel()
	}
	for _, entry := range entries {
		waitLeaseDone(ctx, entry.done)
	}

	var firstErr error
	for name, entry := range entries {
		if err := m.releaseKey(ctx, name, entry.key); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (m *Manager) releaseKey(ctx context.Context, name, key string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	opCtx, cancel := context.WithTimeout(ctx, releaseOpTimeout)
	defer cancel()
	_, err := m.backend.Eval(opCtx, releaseLeaseLua, []string{key}, m.instanceID)
	if err != nil {
		m.log.Warn("Failed to release HA leader lock",
			"lock", sanitizeLogVal(name),
			"error", err,
		)
		return err
	}
	return nil
}

func waitLeaseDone(ctx context.Context, done <-chan struct{}) {
	if ctx == nil {
		<-done
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func luaReplyPositive(v any) bool {
	switch n := v.(type) {
	case int64:
		return n > 0
	case int:
		return n > 0
	case uint64:
		return n > 0
	case float64:
		return n > 0
	case bool:
		return n
	default:
		return false
	}
}
