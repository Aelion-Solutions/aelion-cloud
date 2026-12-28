// Package daemonauth ports backend/middleware/daemon-auth.ts and
// backend/rpc/interceptors/daemon-auth.ts: challenge/signature daemon
// authentication with timestamp window, nonce replay protection (Redis with
// TTL - debt fix over the TS in-process map), version gating and lockout
// counters.
package daemonauth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	authWindow           = 60 * time.Second
	nonceRetention       = 5 * time.Minute
	maxIPAuthAttemptsMin = 120
	ipAuthRateWindow     = time.Minute
	memFailureMaxEntries = 8192
	failKeyPrefix        = "daemon:auth:fail:"
	failLockKeyPrefix    = "daemon:auth:lock:"
	ipRateKeyPrefix      = "daemon:auth:iprate:"
	rotateKeyGraceWindow = 7 * 24 * time.Hour
)

var recordIPNodeFailureScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
local ttlMs = tonumber(ARGV[1])
local maxFailures = tonumber(ARGV[2])
if count == 1 or redis.call('PTTL', KEYS[1]) < 0 then
	redis.call('PEXPIRE', KEYS[1], ttlMs)
end
if count >= maxFailures then
	redis.call('SET', KEYS[2], '1', 'PX', ttlMs)
end
return count
`)

var incrementIPRateScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
local ttlMs = tonumber(ARGV[1])
if count == 1 or redis.call('PTTL', KEYS[1]) < 0 then
	redis.call('PEXPIRE', KEYS[1], ttlMs)
end
return count
`)

// SupportedDaemonVersions mirrors spec/project.tsp (generated in internal/project).
var SupportedDaemonVersions = project.DaemonVersions

// Context is the authenticated daemon identity (ports DaemonAuthContext).
type Context struct {
	NodeID        string
	NodeName      string
	DaemonVersion string
}

// Headers are the parsed x-* daemon auth headers.
type Headers struct {
	NodeID        string
	Challenge     string
	Signature     string
	Timestamp     float64
	DaemonVersion string
	ClientIP      string
}

// AuthOptions customizes Authenticate behavior for specific RPC procedures.
type AuthOptions struct {
	// AllowOverdueKeyRotation permits RotateDaemonKeys to authenticate during
	// the overdue grace window so offline daemons can self-recover.
	AllowOverdueKeyRotation bool
}

// FailureCode ports DaemonAuthFailureCode.
type FailureCode string

const (
	FailMissingHeaders          FailureCode = "MISSING_HEADERS"
	FailInvalidTimestamp        FailureCode = "INVALID_TIMESTAMP"
	FailInvalidChallenge        FailureCode = "INVALID_CHALLENGE"
	FailChallengeMismatch       FailureCode = "CHALLENGE_MISMATCH"
	FailVersionInvalid          FailureCode = "VERSION_INVALID"
	FailVersionTooOld           FailureCode = "VERSION_TOO_OLD"
	FailVersionTooNew           FailureCode = "VERSION_TOO_NEW"
	FailVersionPinMismatch      FailureCode = "VERSION_PIN_MISMATCH"
	FailChallengeExpired        FailureCode = "CHALLENGE_EXPIRED"
	FailChallengeReused         FailureCode = "CHALLENGE_REUSED"
	FailNodeNotFound            FailureCode = "NODE_NOT_FOUND"
	FailNodeNotRegistered       FailureCode = "NODE_NOT_REGISTERED"
	FailNodeLocked              FailureCode = "NODE_LOCKED"
	FailKeyRotationOverdue      FailureCode = "KEY_ROTATION_OVERDUE"
	FailInvalidSignature        FailureCode = "INVALID_SIGNATURE"
	FailNodeLockedAfterFailures FailureCode = "NODE_LOCKED_AFTER_FAILURES"
	FailUnauthorized            FailureCode = "UNAUTHORIZED"
	FailRateLimited             FailureCode = "RATE_LIMITED"
	FailServiceUnavailable      FailureCode = "SERVICE_UNAVAILABLE"
)

// Failure ports DaemonAuthFailure.
type Failure struct {
	Code       FailureCode
	Message    string
	HTTPStatus int
}

func (f *Failure) Error() string { return f.Message }

func fail(code FailureCode, message string, status int) *Failure {
	return &Failure{Code: code, Message: message, HTTPStatus: status}
}

type memFailState struct {
	count       int
	windowUntil time.Time
	lockedUntil time.Time
}

type memIPRateState struct {
	count   int
	resetAt time.Time
}

// Authenticator verifies daemon requests against node_security.
type Authenticator struct {
	q        *db.Queries
	rdb      *redis.Client
	settings *settings.Service
	events   events.Events
	log      *slog.Logger
	// now allows tests to control the clock.
	now func() time.Time

	throttleMu sync.Mutex
	memFails   map[string]*memFailState
	memIPRates map[string]*memIPRateState
}

func New(st *store.Store, rdb *redis.Client, settingsSvc *settings.Service, ev events.Events) *Authenticator {
	if ev == nil {
		ev = events.Nop{}
	}
	return &Authenticator{
		q:          st.Queries,
		rdb:        rdb,
		settings:   settingsSvc,
		events:     ev,
		log:        applog.With("rpc"),
		now:        time.Now,
		memFails:   map[string]*memFailState{},
		memIPRates: map[string]*memIPRateState{},
	}
}

// parseSemver ports parseSemver (trim, strip leading v, drop pre-release,
// leading-integer parse per component like Number.parseInt).
func parseSemver(version string) ([3]int, bool) {
	normalized := strings.TrimSpace(version)
	normalized = strings.TrimPrefix(strings.TrimPrefix(normalized, "v"), "V")
	normalized = strings.SplitN(normalized, "-", 2)[0]
	parts := strings.Split(normalized, ".")
	if len(parts) < 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i := 0; i < 3; i++ {
		n, ok := leadingInt(parts[i])
		if !ok {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}

// leadingInt mimics Number.parseInt(s, 10): parse the leading integer, NaN
// when there is none.
func leadingInt(s string) (int, bool) {
	s = strings.TrimSpace(s)
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j == i {
		return 0, false
	}
	n, err := strconv.Atoi(s[:j])
	if err != nil {
		return 0, false
	}
	return n, true
}

func compareSemver(left, right string) int {
	l, lok := parseSemver(left)
	r, rok := parseSemver(right)
	if !lok || !rok {
		return -1
	}
	for i := 0; i < 3; i++ {
		if l[i] > r[i] {
			return 1
		}
		if l[i] < r[i] {
			return -1
		}
	}
	return 0
}

var entropyPattern = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)

// ParsedChallenge is the decoded `nodeId:timestamp:entropy` challenge.
type ParsedChallenge struct {
	NodeID    string
	Timestamp float64
}

// ParseChallenge ports parseDaemonChallenge.
func ParseChallenge(challenge string) *ParsedChallenge {
	parts := strings.Split(challenge, ":")
	if len(parts) != 3 {
		return nil
	}
	nodeID, tsRaw, entropy := parts[0], parts[1], parts[2]
	if nodeID == "" || entropy == "" || !entropyPattern.MatchString(entropy) {
		return nil
	}
	ts, err := strconv.ParseFloat(strings.TrimSpace(tsRaw), 64)
	if err != nil {
		return nil
	}
	return &ParsedChallenge{NodeID: nodeID, Timestamp: ts}
}

func verifySignature(challenge, signature, publicKeyPEM string) bool {
	block, _ := pem.Decode([]byte(publicKeyPEM))
	if block == nil {
		return false
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return false
	}
	rsaKey, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	hash := sha256.Sum256([]byte(challenge))
	return rsa.VerifyPKCS1v15(rsaKey, crypto.SHA256, hash[:], sig) == nil
}

// ReadHeaders ports readDaemonAuthHeaders (nil when incomplete/invalid).
func ReadHeaders(h http.Header) *Headers {
	nodeID := h.Get("x-node-id")
	challenge := h.Get("x-challenge")
	signature := h.Get("x-signature")
	tsRaw := h.Get("x-timestamp")
	daemonVersion := h.Get("x-daemon-version")
	if nodeID == "" || challenge == "" || signature == "" || tsRaw == "" || daemonVersion == "" {
		return nil
	}
	ts, err := strconv.ParseFloat(strings.TrimSpace(tsRaw), 64)
	if err != nil {
		return nil
	}
	return &Headers{
		NodeID:        nodeID,
		Challenge:     challenge,
		Signature:     signature,
		Timestamp:     ts,
		DaemonVersion: daemonVersion,
	}
}

func nonceKey(nodeID, challenge string) string {
	return "daemon:auth:nonce:" + nodeID + ":" + challenge
}

// versionGateFailure ports the version gate: pinned version (emergency
// lockdown) overrides the min/max range; empty overrides fall back to
// SupportedDaemonVersions.
func versionGateFailure(daemonVersion, pinned, minVersion, maxVersion string) *Failure {
	if _, ok := parseSemver(daemonVersion); !ok {
		return fail(FailVersionInvalid, "Invalid daemon version: "+daemonVersion, 403)
	}
	if pinned != "" {
		if compareSemver(daemonVersion, pinned) != 0 {
			return fail(FailVersionPinMismatch,
				fmt.Sprintf("Daemon version %s does not match pinned version %s", daemonVersion, pinned), 403)
		}
		return nil
	}
	if minVersion == "" {
		minVersion = SupportedDaemonVersions.Min
	}
	if compareSemver(daemonVersion, minVersion) < 0 {
		return fail(FailVersionTooOld,
			fmt.Sprintf("Daemon version %s is below minimum required %s", daemonVersion, minVersion), 403)
	}
	if maxVersion == "" {
		maxVersion = SupportedDaemonVersions.Max
	}
	if compareSemver(daemonVersion, maxVersion) > 0 {
		return fail(FailVersionTooNew,
			fmt.Sprintf("Daemon version %s is above maximum supported %s", daemonVersion, maxVersion), 403)
	}
	return nil
}

// challengeExpired checks the +/- authWindow tolerance around now.
func challengeExpired(now time.Time, timestampMs float64) bool {
	windowMs := float64(authWindow.Milliseconds())
	nowMs := float64(now.UnixMilli())
	return nowMs-timestampMs > windowMs || timestampMs-nowMs > windowMs
}

func normalizeClientIP(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "unknown"
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	s = strings.TrimPrefix(strings.TrimSuffix(s, "]"), "[")
	if ip := net.ParseIP(s); ip != nil {
		return ip.String()
	}
	return s
}

func (a *Authenticator) allowClientIP(ctx context.Context, clientIP string, now time.Time) bool {
	if clientIP == "" || clientIP == "unknown" {
		return true
	}
	if a.rdb != nil {
		n, err := incrementIPRateScript.Run(ctx, a.rdb, []string{ipRateKeyPrefix + clientIP}, int64(ipAuthRateWindow/time.Millisecond)).Int64()
		if err == nil {
			return n <= maxIPAuthAttemptsMin
		}
	}
	a.throttleMu.Lock()
	defer a.throttleMu.Unlock()
	if a.memIPRates == nil {
		a.memIPRates = map[string]*memIPRateState{}
	}
	if len(a.memIPRates) >= memFailureMaxEntries {
		for k, st := range a.memIPRates {
			if !now.Before(st.resetAt) {
				delete(a.memIPRates, k)
			}
		}
	}
	st, ok := a.memIPRates[clientIP]
	if !ok || !now.Before(st.resetAt) {
		a.memIPRates[clientIP] = &memIPRateState{count: 1, resetAt: now.Add(ipAuthRateWindow)}
		return true
	}
	st.count++
	return st.count <= maxIPAuthAttemptsMin
}

func (a *Authenticator) isIPNodeLocked(ctx context.Context, clientIP, nodeID string, now time.Time) bool {
	scopeKey := clientIP + "|" + nodeID
	if a.rdb != nil {
		n, err := a.rdb.Exists(ctx, failLockKeyPrefix+scopeKey).Result()
		if err == nil && n > 0 {
			return true
		}
	}
	a.throttleMu.Lock()
	defer a.throttleMu.Unlock()
	if st, ok := a.memFails[scopeKey]; ok && now.Before(st.lockedUntil) {
		return true
	}
	return false
}

func (a *Authenticator) recordIPNodeFailure(ctx context.Context, clientIP, nodeID string, now time.Time) {
	maxFailures := a.settings.GetNumber(ctx, "node.maxAuthFailures", 5)
	if maxFailures < 1 {
		maxFailures = 5
	}
	lockoutSec := a.settings.GetNumber(ctx, "node.lockoutDuration", 900)
	if lockoutSec < 1 {
		lockoutSec = 900
	}
	lockoutTTL := time.Duration(lockoutSec) * time.Second
	scopeKey := clientIP + "|" + nodeID

	if a.rdb != nil {
		_, _ = recordIPNodeFailureScript.Run(
			ctx,
			a.rdb,
			[]string{failKeyPrefix + scopeKey, failLockKeyPrefix + scopeKey},
			int64(lockoutTTL/time.Millisecond),
			maxFailures,
		).Result()
	}

	a.throttleMu.Lock()
	defer a.throttleMu.Unlock()
	if a.memFails == nil {
		a.memFails = map[string]*memFailState{}
	}
	if len(a.memFails) >= memFailureMaxEntries {
		for k, st := range a.memFails {
			if !now.Before(st.windowUntil) && !now.Before(st.lockedUntil) {
				delete(a.memFails, k)
			}
		}
	}
	st, ok := a.memFails[scopeKey]
	if !ok || !now.Before(st.windowUntil) {
		st = &memFailState{windowUntil: now.Add(lockoutTTL)}
		a.memFails[scopeKey] = st
	}
	st.count++
	if st.count >= maxFailures {
		st.lockedUntil = now.Add(lockoutTTL)
	}
}

func (a *Authenticator) clearIPNodeFailures(ctx context.Context, clientIP, nodeID string) {
	scopeKey := clientIP + "|" + nodeID
	if a.rdb != nil {
		_ = a.rdb.Del(ctx, failKeyPrefix+scopeKey, failLockKeyPrefix+scopeKey).Err()
	}
	a.throttleMu.Lock()
	delete(a.memFails, scopeKey)
	a.throttleMu.Unlock()
}

// Authenticate ports authenticateDaemonRequest. Returns (*Context, nil) on
// success or (nil, *Failure).
func (a *Authenticator) Authenticate(ctx context.Context, h *Headers) (*Context, *Failure) {
	return a.AuthenticateWithOptions(ctx, h, AuthOptions{})
}

// AuthenticateWithOptions verifies daemon credentials with per-(clientIP, nodeID)
// pre-auth failure throttling and uniform 401 UNAUTHORIZED responses to prevent
// node-ID enumeration and remote global node lockouts.
func (a *Authenticator) AuthenticateWithOptions(ctx context.Context, h *Headers, opts AuthOptions) (*Context, *Failure) {
	now := a.now()
	clientIP := normalizeClientIP(h.ClientIP)
	if !a.allowClientIP(ctx, clientIP, now) {
		return nil, fail(FailRateLimited, "Too many authentication attempts", http.StatusTooManyRequests)
	}

	parsed := ParseChallenge(h.Challenge)
	if parsed == nil {
		return nil, fail(FailInvalidChallenge, "Invalid authentication challenge", http.StatusUnauthorized)
	}
	if parsed.NodeID != h.NodeID {
		return nil, fail(FailChallengeMismatch, "Authentication challenge node mismatch", http.StatusUnauthorized)
	}
	if parsed.Timestamp != h.Timestamp {
		return nil, fail(FailInvalidTimestamp, "Authentication timestamp mismatch", http.StatusUnauthorized)
	}

	pinned := strings.TrimSpace(a.settings.GetString(ctx, "daemon.pinnedVersion", SupportedDaemonVersions.Pinned))
	minVersion := strings.TrimSpace(a.settings.GetString(ctx, "daemon.minVersion", SupportedDaemonVersions.Min))
	maxVersion := strings.TrimSpace(a.settings.GetString(ctx, "daemon.maxVersion", SupportedDaemonVersions.Max))
	if failure := versionGateFailure(h.DaemonVersion, pinned, minVersion, maxVersion); failure != nil {
		return nil, failure
	}

	if challengeExpired(now, parsed.Timestamp) {
		return nil, fail(FailChallengeExpired, "Challenge expired", http.StatusUnauthorized)
	}

	if a.isIPNodeLocked(ctx, clientIP, h.NodeID, now) {
		return nil, fail(FailUnauthorized, "Authentication failed", http.StatusUnauthorized)
	}

	node, err := a.q.GetNodeByID(ctx, h.NodeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			a.recordIPNodeFailure(ctx, clientIP, h.NodeID, now)
			return nil, fail(FailUnauthorized, "Authentication failed", http.StatusUnauthorized)
		}
		a.log.Error("Daemon auth node lookup failed", "nodeId", h.NodeID, "error", err)
		return nil, fail(FailServiceUnavailable, "Authentication service unavailable", http.StatusServiceUnavailable)
	}

	security, err := a.q.GetNodeSecurityByNodeID(ctx, h.NodeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			a.recordIPNodeFailure(ctx, clientIP, h.NodeID, now)
			return nil, fail(FailUnauthorized, "Authentication failed", http.StatusUnauthorized)
		}
		safeNodeID := strings.ReplaceAll(strings.ReplaceAll(h.NodeID, "\r", ""), "\n", "")
		a.log.Error("Daemon auth security lookup failed", "nodeId", safeNodeID, "error", err)
		return nil, fail(FailServiceUnavailable, "Authentication service unavailable", http.StatusServiceUnavailable)
	}
	if !security.IsRegistered || security.PublicKey == nil || *security.PublicKey == "" {
		a.recordIPNodeFailure(ctx, clientIP, h.NodeID, now)
		return nil, fail(FailUnauthorized, "Authentication failed", http.StatusUnauthorized)
	}

	if !verifySignature(h.Challenge, h.Signature, *security.PublicKey) {
		a.recordIPNodeFailure(ctx, clientIP, h.NodeID, now)
		return nil, fail(FailUnauthorized, "Authentication failed", http.StatusUnauthorized)
	}

	// Post-signature checks only run after cryptographic proof of node identity,
	// preventing unauthenticated callers from probing node lock/rotation status.
	if security.LockedUntil != nil && security.LockedUntil.After(now) {
		a.events.OnNodeLocked(h.NodeID, "Node temporarily locked", *security.LockedUntil)
		return nil, fail(FailNodeLocked, "Node temporarily locked", http.StatusForbidden)
	}

	enforceKeyRotation := a.settings.GetBool(ctx, "node.enforceKeyRotation", true)
	if enforceKeyRotation && security.KeyRotationDue != nil && security.KeyRotationDue.Before(now) {
		allowGrace := opts.AllowOverdueKeyRotation && now.Sub(*security.KeyRotationDue) <= rotateKeyGraceWindow
		if !allowGrace {
			return nil, fail(FailKeyRotationOverdue, "Node key rotation overdue", http.StatusForbidden)
		}
	}

	// Atomically claim the nonce after signature verification so concurrent
	// replays cannot slip past a check-then-set window and Redis failures
	// fail closed rather than allowing replay.
	claimed, err := a.rdb.SetNX(ctx, nonceKey(node.ID, h.Challenge), now.UnixMilli(), nonceRetention).Result()
	if err != nil {
		a.log.Error("Daemon auth nonce claim failed", "nodeId", node.ID, "error", err)
		return nil, fail(FailServiceUnavailable, "Authentication service unavailable", http.StatusServiceUnavailable)
	}
	if !claimed {
		return nil, fail(FailChallengeReused, "Authentication challenge already used", http.StatusUnauthorized)
	}

	a.clearIPNodeFailures(ctx, clientIP, node.ID)

	if err := a.q.ResetNodeSecurityAuth(ctx, db.ResetNodeSecurityAuthParams{
		NodeID:     node.ID,
		LastAuthAt: &now,
	}); err != nil {
		a.log.Error("Failed to reset node auth state", "nodeId", node.ID, "error", err)
	}

	a.log.Info(fmt.Sprintf("Node authenticated: %s (%s)", node.Name, node.ID), "source", "node", "nodeId", node.ID)

	return &Context{NodeID: node.ID, NodeName: node.Name, DaemonVersion: h.DaemonVersion}, nil
}
