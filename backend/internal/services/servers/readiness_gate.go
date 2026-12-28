package servers

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
)

const (
	ReadinessGateMinTimeoutSec     = 5
	ReadinessGateMaxTimeoutSec     = 600
	ReadinessGateDefaultTimeoutSec = 60
	ReadinessGateMaxEntries        = 64
	ReadinessGateMaxEntryLen       = 128
	ReadinessGateMaxKickMessageLen = 512

	ReadinessActionShutdown = "shutdown"
	ReadinessActionBlock    = "block"

	ReadinessStateDisabled = "DISABLED"
	ReadinessStatePending  = "PENDING"
	ReadinessStateReady    = "READY"
	ReadinessStateFailed   = "FAILED"
)

var readinessEntrySafeRE = regexp.MustCompile(`^[A-Za-z0-9._:@/-]+$`)

// ReadinessGateConfig defines optional startup readiness gate enforcement
// configured inside group serverConfig JSON and injected into Aero's aero.ae.
// Field order is canonical for deterministic Aero config hashing.
type ReadinessGateConfig struct {
	Enabled               bool     `json:"enabled"`
	RequiredPlugins       []string `json:"requiredPlugins,omitempty"`
	RequireSignals        []string `json:"requireSignals,omitempty"`
	TimeoutSeconds        int      `json:"timeoutSeconds,omitempty"`
	ActionOnFailure       string   `json:"actionOnFailure,omitempty"`
	BlockLoginsUntilReady *bool    `json:"blockLoginsUntilReady,omitempty"`
	UnreadyKickMessage    string   `json:"unreadyKickMessage,omitempty"`
	FailedKickMessage     string   `json:"failedKickMessage,omitempty"`
}

// EffectiveTimeoutSeconds returns the configured timeout or the default (60s).
func (c *ReadinessGateConfig) EffectiveTimeoutSeconds() int {
	if c == nil || c.TimeoutSeconds < ReadinessGateMinTimeoutSec {
		return ReadinessGateDefaultTimeoutSec
	}
	if c.TimeoutSeconds > ReadinessGateMaxTimeoutSec {
		return ReadinessGateMaxTimeoutSec
	}
	return c.TimeoutSeconds
}

// NormalizeReadinessState validates and upper-cases a readiness state against
// the strict allowlist (DISABLED, PENDING, READY, FAILED).
func NormalizeReadinessState(raw string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case ReadinessStateDisabled:
		return ReadinessStateDisabled, true
	case ReadinessStatePending:
		return ReadinessStatePending, true
	case ReadinessStateReady:
		return ReadinessStateReady, true
	case ReadinessStateFailed:
		return ReadinessStateFailed, true
	default:
		return "", false
	}
}

func validateReadinessEntryList(field string, raw any) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	var items []string
	switch v := raw.(type) {
	case []string:
		items = v
	case []any:
		items = make([]string, 0, len(v))
		for _, elem := range v {
			s, ok := elem.(string)
			if !ok {
				return nil, fmt.Errorf("readinessGate.%s entries must be strings", field)
			}
			items = append(items, s)
		}
	default:
		return nil, fmt.Errorf("readinessGate.%s must be an array of strings", field)
	}
	if len(items) > ReadinessGateMaxEntries {
		return nil, fmt.Errorf("readinessGate.%s cannot exceed %d entries", field, ReadinessGateMaxEntries)
	}
	out := make([]string, 0, len(items))
	for _, entry := range items {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			return nil, fmt.Errorf("readinessGate.%s entries cannot be empty", field)
		}
		if len(trimmed) > ReadinessGateMaxEntryLen {
			return nil, fmt.Errorf("readinessGate.%s entry %q exceeds %d characters", field, trimmed[:16], ReadinessGateMaxEntryLen)
		}
		if !readinessEntrySafeRE.MatchString(trimmed) {
			return nil, fmt.Errorf("readinessGate.%s entry %q contains disallowed characters", field, trimmed)
		}
		out = append(out, trimmed)
	}
	return out, nil
}

func parseReadinessTimeout(raw any) (int, error) {
	switch v := raw.(type) {
	case int:
		return checkReadinessTimeoutRange(v)
	case int32:
		return checkReadinessTimeoutRange(int(v))
	case int64:
		return checkReadinessTimeoutRange(int(v))
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return 0, fmt.Errorf("readinessGate.timeoutSeconds must be an integer between %d and %d", ReadinessGateMinTimeoutSec, ReadinessGateMaxTimeoutSec)
		}
		return checkReadinessTimeoutRange(int(v))
	default:
		return 0, fmt.Errorf("readinessGate.timeoutSeconds must be an integer between %d and %d", ReadinessGateMinTimeoutSec, ReadinessGateMaxTimeoutSec)
	}
}

func checkReadinessTimeoutRange(sec int) (int, error) {
	if sec < ReadinessGateMinTimeoutSec || sec > ReadinessGateMaxTimeoutSec {
		return 0, fmt.Errorf("readinessGate.timeoutSeconds must be between %d and %d", ReadinessGateMinTimeoutSec, ReadinessGateMaxTimeoutSec)
	}
	return sec, nil
}

func validateReadinessAction(raw any) (string, error) {
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("readinessGate.actionOnFailure must be %q or %q", ReadinessActionShutdown, ReadinessActionBlock)
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case ReadinessActionShutdown:
		return ReadinessActionShutdown, nil
	case ReadinessActionBlock:
		return ReadinessActionBlock, nil
	default:
		return "", fmt.Errorf("readinessGate.actionOnFailure must be %q or %q", ReadinessActionShutdown, ReadinessActionBlock)
	}
}

func validateReadinessKickMessage(field string, raw any) (string, error) {
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("readinessGate.%s must be a string", field)
	}
	if len(s) > ReadinessGateMaxKickMessageLen {
		return "", fmt.Errorf("readinessGate.%s cannot exceed %d characters", field, ReadinessGateMaxKickMessageLen)
	}
	for _, r := range s {
		if (r < 0x20 && r != '\n') || r == 0x7f {
			return "", fmt.Errorf("readinessGate.%s contains disallowed control characters", field)
		}
	}
	return s, nil
}

// ValidateReadinessGateMap extracts and validates the optional readinessGate
// object from a serverConfig map. Returns (nil, nil) when omitted or null.
func ValidateReadinessGateMap(serverConfig map[string]any) (*ReadinessGateConfig, error) {
	if serverConfig == nil {
		return nil, nil
	}
	raw, exists := serverConfig["readinessGate"]
	if !exists || raw == nil {
		return nil, nil
	}
	switch v := raw.(type) {
	case *ReadinessGateConfig:
		if v == nil {
			return nil, nil
		}
		if err := ValidateReadinessGateConfig(v); err != nil {
			return nil, err
		}
		cp := *v
		return &cp, nil
	case ReadinessGateConfig:
		if err := ValidateReadinessGateConfig(&v); err != nil {
			return nil, err
		}
		return &v, nil
	case map[string]any:
		return parseAndValidateReadinessGateObject(v)
	default:
		return nil, fmt.Errorf("readinessGate must be an object")
	}
}

func parseAndValidateReadinessGateObject(obj map[string]any) (*ReadinessGateConfig, error) {
	cfg := &ReadinessGateConfig{}
	if v, ok := obj["enabled"]; ok && v != nil {
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("readinessGate.enabled must be a boolean")
		}
		cfg.Enabled = b
	}
	if v, ok := obj["requiredPlugins"]; ok && v != nil {
		list, err := validateReadinessEntryList("requiredPlugins", v)
		if err != nil {
			return nil, err
		}
		cfg.RequiredPlugins = list
	}
	if v, ok := obj["requireSignals"]; ok && v != nil {
		list, err := validateReadinessEntryList("requireSignals", v)
		if err != nil {
			return nil, err
		}
		cfg.RequireSignals = list
	}
	if v, ok := obj["timeoutSeconds"]; ok && v != nil {
		sec, err := parseReadinessTimeout(v)
		if err != nil {
			return nil, err
		}
		cfg.TimeoutSeconds = sec
	}
	if v, ok := obj["actionOnFailure"]; ok && v != nil {
		action, err := validateReadinessAction(v)
		if err != nil {
			return nil, err
		}
		cfg.ActionOnFailure = action
	}
	if v, ok := obj["blockLoginsUntilReady"]; ok && v != nil {
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("readinessGate.blockLoginsUntilReady must be a boolean")
		}
		cfg.BlockLoginsUntilReady = &b
	}
	if v, ok := obj["unreadyKickMessage"]; ok && v != nil {
		msg, err := validateReadinessKickMessage("unreadyKickMessage", v)
		if err != nil {
			return nil, err
		}
		cfg.UnreadyKickMessage = msg
	}
	if v, ok := obj["failedKickMessage"]; ok && v != nil {
		msg, err := validateReadinessKickMessage("failedKickMessage", v)
		if err != nil {
			return nil, err
		}
		cfg.FailedKickMessage = msg
	}
	return cfg, nil
}

// ValidateReadinessGateConfig validates a typed ReadinessGateConfig struct.
func ValidateReadinessGateConfig(cfg *ReadinessGateConfig) error {
	if cfg == nil {
		return nil
	}
	if _, err := validateReadinessEntryList("requiredPlugins", cfg.RequiredPlugins); err != nil {
		return err
	}
	if _, err := validateReadinessEntryList("requireSignals", cfg.RequireSignals); err != nil {
		return err
	}
	if cfg.TimeoutSeconds != 0 {
		if _, err := checkReadinessTimeoutRange(cfg.TimeoutSeconds); err != nil {
			return err
		}
	}
	if cfg.ActionOnFailure != "" {
		action, err := validateReadinessAction(cfg.ActionOnFailure)
		if err != nil {
			return err
		}
		cfg.ActionOnFailure = action
	}
	if cfg.UnreadyKickMessage != "" {
		if _, err := validateReadinessKickMessage("unreadyKickMessage", cfg.UnreadyKickMessage); err != nil {
			return err
		}
	}
	if cfg.FailedKickMessage != "" {
		if _, err := validateReadinessKickMessage("failedKickMessage", cfg.FailedKickMessage); err != nil {
			return err
		}
	}
	return nil
}

// ParseReadinessGateFromServerConfig parses and validates the optional
// readinessGate block from raw serverConfig JSONB bytes.
func ParseReadinessGateFromServerConfig(serverConfigJSON []byte) *ReadinessGateConfig {
	if len(serverConfigJSON) == 0 {
		return nil
	}
	var parsed map[string]any
	if err := json.Unmarshal(serverConfigJSON, &parsed); err != nil || parsed == nil {
		return nil
	}
	cfg, err := ValidateReadinessGateMap(parsed)
	if err != nil {
		return nil
	}
	return cfg
}

// IsReadinessGateEnabled reports whether serverConfigJSON enables readinessGate.
func IsReadinessGateEnabled(serverConfigJSON []byte) bool {
	cfg := ParseReadinessGateFromServerConfig(serverConfigJSON)
	return cfg != nil && cfg.Enabled
}
