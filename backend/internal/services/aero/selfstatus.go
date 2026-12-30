// selfstatus.go ports backend/services/aero/self-status-cache.ts: the
// last Aero self-status (MOTD/players) push per server.
//
// DEBT FIX vs TS: the TS cache is in-process (lost across scale-out /
// restarts); this Go port moves it to Redis so it survives backend
// restarts and works across multiple panel replicas. TTL-based expiry is
// delegated to Redis (SET ... EX on every push, matching "any push
// refreshes TTL"), so no manual staleness check is needed on read.
package aero

import (
	"context"
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

// AeroSelfStatusTTL ports AERO_SELF_STATUS_TTL_MS.
const AeroSelfStatusTTL = 60 * time.Second

func selfStatusKey(serverID string) string {
	return "aero:selfstatus:" + serverID
}

// aeroSelfStatus is the Redis-serialized cache entry (ports AeroSelfStatus).
type aeroSelfStatus struct {
	Motd            string   `json:"motd"`
	CurrentPlayers  *int32   `json:"currentPlayers,omitempty"`
	MaxPlayers      *int32   `json:"maxPlayers,omitempty"`
	Tps             *float64 `json:"tps,omitempty"`
	Mspt            *float64 `json:"mspt,omitempty"`
	CustomState     string   `json:"customState,omitempty"`
	GameGroup       string   `json:"gameGroup,omitempty"`
	MapName         string   `json:"mapName,omitempty"`
	LocalJoinable   *bool    `json:"localJoinable,omitempty"`
	ReadinessState  string   `json:"readinessState,omitempty"`
	ReadinessReason string   `json:"readinessReason,omitempty"`
	UpdatedAtMs     int64    `json:"updatedAtMs"`
}

// AeroSelfStatusPatch ports AeroSelfStatusPatch. A nil field means "omitted"
// (keep previous value); a non-nil pointer (including a pointer to "") means
// "explicitly set".
type AeroSelfStatusPatch struct {
	ServerID        string
	Motd            *string
	CurrentPlayers  *int32
	MaxPlayers      *int32
	Tps             *float64
	Mspt            *float64
	CustomState     *string
	GameGroup       *string
	MapName         *string
	LocalJoinable   *bool
	ReadinessState  *string
	ReadinessReason *string
}

// ReadinessSnapshot is the cached Aero readiness state for one server.
type ReadinessSnapshot struct {
	State  string
	Reason string
}

func isBlockingReadinessState(state string) bool {
	return state == servers.ReadinessStatePending || state == servers.ReadinessStateFailed
}

func isUnblockedReadinessState(state string) bool {
	return state == servers.ReadinessStateReady || state == servers.ReadinessStateDisabled
}

func applyReadinessTransition(next *aeroSelfStatus, prevState string, patch AeroSelfStatusPatch) {
	if patch.ReadinessState != nil {
		next.ReadinessState = *patch.ReadinessState
		if isUnblockedReadinessState(*patch.ReadinessState) {
			if patch.ReadinessReason == nil {
				next.ReadinessReason = ""
			}
			if isBlockingReadinessState(prevState) && patch.LocalJoinable == nil {
				next.LocalJoinable = nil
			}
		}
	}
	if patch.ReadinessReason != nil {
		next.ReadinessReason = *patch.ReadinessReason
	}
}

func mergeAeroSelfStatus(prev aeroSelfStatus, patch AeroSelfStatusPatch, nowMs int64) aeroSelfStatus {
	next := aeroSelfStatus{
		Motd:            prev.Motd,
		CurrentPlayers:  prev.CurrentPlayers,
		MaxPlayers:      prev.MaxPlayers,
		Tps:             prev.Tps,
		Mspt:            prev.Mspt,
		CustomState:     prev.CustomState,
		GameGroup:       prev.GameGroup,
		MapName:         prev.MapName,
		LocalJoinable:   prev.LocalJoinable,
		ReadinessState:  prev.ReadinessState,
		ReadinessReason: prev.ReadinessReason,
		UpdatedAtMs:     nowMs,
	}
	if patch.Motd != nil {
		next.Motd = *patch.Motd
	}
	if patch.CurrentPlayers != nil {
		next.CurrentPlayers = patch.CurrentPlayers
	}
	if patch.MaxPlayers != nil {
		next.MaxPlayers = patch.MaxPlayers
	}
	if patch.Tps != nil {
		next.Tps = patch.Tps
	}
	if patch.Mspt != nil {
		next.Mspt = patch.Mspt
	}
	if patch.CustomState != nil {
		next.CustomState = *patch.CustomState
	}
	if patch.GameGroup != nil {
		next.GameGroup = *patch.GameGroup
	}
	if patch.MapName != nil {
		next.MapName = *patch.MapName
	}
	if patch.LocalJoinable != nil {
		v := *patch.LocalJoinable
		next.LocalJoinable = &v
	}
	applyReadinessTransition(&next, prev.ReadinessState, patch)
	return next
}

// RememberAeroSelfStatus ports rememberAeroSelfStatus: merge a self-status
// push into the cache. Omitted fields keep prior values; any push refreshes
// the TTL.
func (s *Service) RememberAeroSelfStatus(ctx context.Context, patch AeroSelfStatusPatch) {
	if patch.ServerID == "" || s.redis == nil {
		return
	}

	var prev aeroSelfStatus
	if raw, err := s.redis.Get(ctx, selfStatusKey(patch.ServerID)).Result(); err == nil {
		_ = json.Unmarshal([]byte(raw), &prev)
	}

	next := mergeAeroSelfStatus(prev, patch, time.Now().UnixMilli())

	data, err := json.Marshal(next)
	if err != nil {
		return
	}
	s.redis.Set(ctx, selfStatusKey(patch.ServerID), data, AeroSelfStatusTTL)
	if !sameFleetState(prev, next) {
		s.invalidateFleetLists()
	}
}

// sameFleetState reports whether a push leaves everything that players notice
// unchanged. TPS and MSPT differ in nearly every push. They reach the fleet
// lists when the cache expires, otherwise a large fleet would never use it.
func sameFleetState(a, b aeroSelfStatus) bool {
	sameJoinable := a.LocalJoinable == b.LocalJoinable ||
		(a.LocalJoinable != nil && b.LocalJoinable != nil && *a.LocalJoinable == *b.LocalJoinable)
	return sameJoinable &&
		a.Motd == b.Motd &&
		a.CustomState == b.CustomState &&
		a.GameGroup == b.GameGroup &&
		a.MapName == b.MapName &&
		a.ReadinessState == b.ReadinessState &&
		a.ReadinessReason == b.ReadinessReason
}

// GetAeroSelfStatus ports getAeroSelfStatus.
func (s *Service) GetAeroSelfStatus(ctx context.Context, serverID string) (aeroSelfStatus, bool) {
	if s.redis == nil {
		return aeroSelfStatus{}, false
	}
	raw, err := s.redis.Get(ctx, selfStatusKey(serverID)).Result()
	if err != nil {
		return aeroSelfStatus{}, false
	}
	var entry aeroSelfStatus
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		return aeroSelfStatus{}, false
	}
	return entry, true
}

// ClearAeroSelfStatus ports clearAeroSelfStatus.
func (s *Service) ClearAeroSelfStatus(ctx context.Context, serverID string) {
	if s.redis == nil {
		return
	}
	s.redis.Del(ctx, selfStatusKey(serverID))
	s.InvalidateAllFleetCache()
}

// GetAeroSelfStatuses batch-loads cached self-status entries for multiple
// servers in a single Redis MGET round-trip instead of N+1 GET calls.
func (s *Service) GetAeroSelfStatuses(ctx context.Context, serverIDs []string) map[string]aeroSelfStatus {
	out := make(map[string]aeroSelfStatus)
	if s.redis == nil || len(serverIDs) == 0 {
		return out
	}
	keys := make([]string, len(serverIDs))
	for i, id := range serverIDs {
		keys[i] = selfStatusKey(id)
	}
	vals, err := s.redis.MGet(ctx, keys...).Result()
	if err != nil {
		return out
	}
	for i, raw := range vals {
		if raw == nil || i >= len(serverIDs) {
			continue
		}
		var str string
		switch v := raw.(type) {
		case string:
			str = v
		case []byte:
			str = string(v)
		default:
			continue
		}
		var entry aeroSelfStatus
		if json.Unmarshal([]byte(str), &entry) == nil {
			out[serverIDs[i]] = entry
		}
	}
	return out
}

// GetAeroSelfMotds batch-loads non-empty cached MOTDs for multiple servers in
// one Redis MGET call.
func (s *Service) GetAeroSelfMotds(ctx context.Context, serverIDs []string) map[string]string {
	statuses := s.GetAeroSelfStatuses(ctx, serverIDs)
	out := make(map[string]string, len(statuses))
	for id, entry := range statuses {
		if entry.Motd != "" {
			out[id] = entry.Motd
		}
	}
	return out
}

// GetAeroSelfMotd ports getAeroSelfMotd: (motd, true) only when a non-empty
// MOTD is cached.
func (s *Service) GetAeroSelfMotd(ctx context.Context, serverID string) (string, bool) {
	entry, ok := s.GetAeroSelfStatus(ctx, serverID)
	if !ok || entry.Motd == "" {
		return "", false
	}
	return entry.Motd, true
}

// GetServerReadiness returns the cached readiness state/reason for serverID.
func (s *Service) GetServerReadiness(ctx context.Context, serverID string) (ReadinessSnapshot, bool) {
	if s == nil {
		return ReadinessSnapshot{}, false
	}
	entry, ok := s.GetAeroSelfStatus(ctx, serverID)
	if !ok || entry.ReadinessState == "" {
		return ReadinessSnapshot{}, false
	}
	return ReadinessSnapshot{
		State:  entry.ReadinessState,
		Reason: entry.ReadinessReason,
	}, true
}

// AeroSelfStatusBody ports AeroSelfStatusBody (POST /self/status request).
type AeroSelfStatusBody struct {
	Motd            *string  `json:"motd"`
	CurrentPlayers  *int32   `json:"currentPlayers"`
	MaxPlayers      *int32   `json:"maxPlayers"`
	Tps             *float64 `json:"tps"`
	Mspt            *float64 `json:"mspt"`
	CustomState     *string  `json:"customState"`
	GameGroup       *string  `json:"gameGroup"`
	MapName         *string  `json:"mapName"`
	LocalJoinable   *bool    `json:"localJoinable"`
	ReadinessState  *string  `json:"readinessState"`
	ReadinessReason *string  `json:"readinessReason"`
	// Modules is nil when the module loader is off.
	Modules *ModuleReport `json:"-"`
}

const (
	maxCustomStateLen     = 64
	maxReadinessReasonLen = 256
)

func sanitizeBoundedControlString(raw string, maxBytes int) string {
	cleaned := make([]rune, 0, len(raw))
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			continue
		}
		cleaned = append(cleaned, r)
	}
	s := string(cleaned)
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	s = s[start:end]
	if len(s) <= maxBytes {
		return s
	}
	// Truncate on a valid UTF-8 rune boundary.
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func sanitizeCustomState(raw string) string {
	return sanitizeBoundedControlString(raw, maxCustomStateLen)
}

func clampNonNegativeInt32(raw *int32) *int32 {
	if raw == nil {
		return nil
	}
	v := *raw
	if v < 0 {
		v = 0
	}
	return &v
}

func sanitizeOptionalBoundedString(raw *string, maxBytes int) *string {
	if raw == nil {
		return nil
	}
	clean := sanitizeBoundedControlString(*raw, maxBytes)
	return &clean
}

func buildAeroSelfStatusPatch(serverID string, body AeroSelfStatusBody) AeroSelfStatusPatch {
	patch := AeroSelfStatusPatch{
		ServerID:        serverID,
		Motd:            body.Motd,
		CurrentPlayers:  clampNonNegativeInt32(body.CurrentPlayers),
		MaxPlayers:      clampNonNegativeInt32(body.MaxPlayers),
		CustomState:     sanitizeOptionalBoundedString(body.CustomState, maxCustomStateLen),
		GameGroup:       sanitizeOptionalBoundedString(body.GameGroup, maxCustomStateLen),
		MapName:         sanitizeOptionalBoundedString(body.MapName, maxCustomStateLen),
		ReadinessReason: sanitizeOptionalBoundedString(body.ReadinessReason, maxReadinessReasonLen),
	}
	if body.Tps != nil && *body.Tps >= 0 && *body.Tps <= 100 {
		v := *body.Tps
		patch.Tps = &v
	}
	if body.Mspt != nil && *body.Mspt >= 0 && *body.Mspt <= 60000 {
		v := *body.Mspt
		patch.Mspt = &v
	}
	if body.LocalJoinable != nil {
		v := *body.LocalJoinable
		patch.LocalJoinable = &v
	}
	if body.ReadinessState != nil {
		if normalized, ok := servers.NormalizeReadinessState(*body.ReadinessState); ok {
			patch.ReadinessState = &normalized
		}
	}
	return patch
}

// RecordAeroSelfStatus ports recordAeroSelfStatus.
func (s *Service) RecordAeroSelfStatus(ctx context.Context, serverID string, body AeroSelfStatusBody) {
	s.RecordModuleReport(ctx, serverID, body.Modules)
	patch := buildAeroSelfStatusPatch(serverID, body)
	// Proxies send only the module fields, which say nothing about MOTD or players.
	if body.Modules != nil && patch == (AeroSelfStatusPatch{ServerID: serverID}) {
		return
	}
	s.RememberAeroSelfStatus(ctx, patch)
}
