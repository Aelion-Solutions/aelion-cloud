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
	"net/http"
	"regexp"
	"strconv"
	"strings"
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
	authWindow     = 60 * time.Second
	nonceRetention = 5 * time.Minute
)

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

// Authenticator verifies daemon requests against node_security.
type Authenticator struct {
	q        *db.Queries
	rdb      *redis.Client
	settings *settings.Service
	events   events.Events
	log      *slog.Logger
	// now allows tests to control the clock.
	now func() time.Time
}

func New(st *store.Store, rdb *redis.Client, settingsSvc *settings.Service, ev events.Events) *Authenticator {
	if ev == nil {
		ev = events.Nop{}
	}
	return &Authenticator{
		q:        st.Queries,
		rdb:      rdb,
		settings: settingsSvc,
		events:   ev,
		log:      applog.With("rpc"),
		now:      time.Now,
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

// Authenticate ports authenticateDaemonRequest. Returns (*Context, nil) on
// success or (nil, *Failure).
func (a *Authenticator) Authenticate(ctx context.Context, h *Headers) (*Context, *Failure) {
	parsed := ParseChallenge(h.Challenge)
	if parsed == nil {
		return nil, fail(FailInvalidChallenge, "Invalid authentication challenge", 401)
	}
	if parsed.NodeID != h.NodeID {
		return nil, fail(FailChallengeMismatch, "Authentication challenge node mismatch", 401)
	}
	if parsed.Timestamp != h.Timestamp {
		return nil, fail(FailInvalidTimestamp, "Authentication timestamp mismatch", 401)
	}

	pinned := strings.TrimSpace(a.settings.GetString(ctx, "daemon.pinnedVersion", SupportedDaemonVersions.Pinned))
	minVersion := strings.TrimSpace(a.settings.GetString(ctx, "daemon.minVersion", SupportedDaemonVersions.Min))
	maxVersion := strings.TrimSpace(a.settings.GetString(ctx, "daemon.maxVersion", SupportedDaemonVersions.Max))
	if failure := versionGateFailure(h.DaemonVersion, pinned, minVersion, maxVersion); failure != nil {
		return nil, failure
	}

	now := a.now()
	if challengeExpired(now, parsed.Timestamp) {
		return nil, fail(FailChallengeExpired, "Challenge expired", 401)
	}

	// Replay check (read-only here; the nonce is stored after the signature
	// verifies, matching the TS ordering).
	reused, err := a.rdb.Exists(ctx, nonceKey(h.NodeID, h.Challenge)).Result()
	if err != nil {
		a.log.Error("Daemon auth nonce check failed", "nodeId", h.NodeID, "error", err)
		return nil, fail(FailChallengeReused, "Authentication challenge already used", 401)
	}
	if reused > 0 {
		return nil, fail(FailChallengeReused, "Authentication challenge already used", 401)
	}

	node, err := a.q.GetNodeByID(ctx, h.NodeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fail(FailNodeNotFound, "Node not found", 404)
		}
		a.log.Error("Daemon auth node lookup failed", "nodeId", h.NodeID, "error", err)
		return nil, fail(FailNodeNotFound, "Node not found", 404)
	}

	security, err := a.q.GetNodeSecurityByNodeID(ctx, h.NodeID)
	if err != nil || !security.IsRegistered || security.PublicKey == nil || *security.PublicKey == "" {
		return nil, fail(FailNodeNotRegistered, "Node not registered", 403)
	}
	if security.LockedUntil != nil && security.LockedUntil.After(now) {
		a.events.OnNodeLocked(h.NodeID, "Node temporarily locked", *security.LockedUntil)
		return nil, fail(FailNodeLocked, "Node temporarily locked", 403)
	}

	enforceKeyRotation := a.settings.GetBool(ctx, "node.enforceKeyRotation", true)
	if enforceKeyRotation && security.KeyRotationDue != nil && security.KeyRotationDue.Before(now) {
		return nil, fail(FailKeyRotationOverdue, "Node key rotation overdue", 403)
	}

	if !verifySignature(h.Challenge, h.Signature, *security.PublicKey) {
		maxFailures := a.settings.GetNumber(ctx, "node.maxAuthFailures", 5)
		newFailures := security.AuthFailures + 1
		if int(newFailures) >= maxFailures {
			lockoutDuration := a.settings.GetNumber(ctx, "node.lockoutDuration", 900)
			lockedUntil := now.Add(time.Duration(lockoutDuration) * time.Second)
			if err := a.q.LockNodeSecurity(ctx, db.LockNodeSecurityParams{
				NodeID:       h.NodeID,
				AuthFailures: newFailures,
				LockedUntil:  &lockedUntil,
			}); err != nil {
				a.log.Error("Failed to lock node after auth failures", "nodeId", h.NodeID, "error", err)
			}
			a.events.OnNodeLocked(h.NodeID, "Too many failed authentication attempts", lockedUntil)
			return nil, fail(FailNodeLockedAfterFailures, "Too many failed attempts. Node locked.", 403)
		}
		if err := a.q.UpdateNodeSecurityAuthFailures(ctx, db.UpdateNodeSecurityAuthFailuresParams{
			NodeID:       h.NodeID,
			AuthFailures: newFailures,
		}); err != nil {
			a.log.Error("Failed to record node auth failure", "nodeId", h.NodeID, "error", err)
		}
		return nil, fail(FailInvalidSignature, "Invalid signature", 401)
	}

	if err := a.q.ResetNodeSecurityAuth(ctx, db.ResetNodeSecurityAuthParams{
		NodeID:     h.NodeID,
		LastAuthAt: &now,
	}); err != nil {
		a.log.Error("Failed to reset node auth state", "nodeId", h.NodeID, "error", err)
	}
	if err := a.rdb.Set(ctx, nonceKey(h.NodeID, h.Challenge), now.UnixMilli(), nonceRetention).Err(); err != nil {
		a.log.Error("Failed to store daemon auth nonce", "nodeId", h.NodeID, "error", err)
	}

	a.log.Info(fmt.Sprintf("Node authenticated: %s (%s)", node.Name, h.NodeID), "source", "node", "nodeId", h.NodeID)

	return &Context{NodeID: h.NodeID, NodeName: node.Name, DaemonVersion: h.DaemonVersion}, nil
}
