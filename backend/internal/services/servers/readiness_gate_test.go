package servers

import (
	"strings"
	"testing"
)

func TestValidateReadinessGateMap_ValidAndNormalized(t *testing.T) {
	raw := map[string]any{
		"memory": 2048,
		"readinessGate": map[string]any{
			"enabled":               true,
			"requiredPlugins":       []any{"PluginA", "Plugin_B.v2"},
			"requireSignals":        []any{"ready-signal", "core:loaded"},
			"timeoutSeconds":        float64(90),
			"actionOnFailure":       "SHUTDOWN",
			"blockLoginsUntilReady": true,
			"unreadyKickMessage":    "Server is starting...\nPlease wait.",
			"failedKickMessage":     "Server failed startup checks.",
		},
	}

	cfg, err := ValidateReadinessGateMap(raw)
	if err != nil {
		t.Fatalf("expected valid readinessGate, got err: %v", err)
	}
	if cfg == nil || !cfg.Enabled {
		t.Fatalf("expected enabled config, got %+v", cfg)
	}
	if cfg.TimeoutSeconds != 90 || cfg.EffectiveTimeoutSeconds() != 90 {
		t.Fatalf("unexpected timeoutSeconds: %d", cfg.TimeoutSeconds)
	}
	if cfg.ActionOnFailure != ReadinessActionShutdown {
		t.Fatalf("actionOnFailure = %q, want %q", cfg.ActionOnFailure, ReadinessActionShutdown)
	}
	if cfg.BlockLoginsUntilReady == nil || !*cfg.BlockLoginsUntilReady {
		t.Fatalf("expected blockLoginsUntilReady=true, got %v", cfg.BlockLoginsUntilReady)
	}
	if len(cfg.RequiredPlugins) != 2 || cfg.RequiredPlugins[0] != "PluginA" {
		t.Fatalf("unexpected requiredPlugins: %#v", cfg.RequiredPlugins)
	}
	if len(cfg.RequireSignals) != 2 || cfg.RequireSignals[1] != "core:loaded" {
		t.Fatalf("unexpected requireSignals: %#v", cfg.RequireSignals)
	}

	// Nil / absent readinessGate returns (nil, nil).
	if got, err := ValidateReadinessGateMap(nil); got != nil || err != nil {
		t.Fatalf("nil map: got=%+v err=%v", got, err)
	}
	if got, err := ValidateReadinessGateMap(map[string]any{"memory": 1024}); got != nil || err != nil {
		t.Fatalf("missing readinessGate: got=%+v err=%v", got, err)
	}
	if got, err := ValidateReadinessGateMap(map[string]any{"readinessGate": nil}); got != nil || err != nil {
		t.Fatalf("null readinessGate: got=%+v err=%v", got, err)
	}

	// Typed struct passed inside map is also accepted.
	typed := &ReadinessGateConfig{Enabled: true, ActionOnFailure: "BLOCK", TimeoutSeconds: 30}
	gotTyped, err := ValidateReadinessGateMap(map[string]any{"readinessGate": typed})
	if err != nil || gotTyped == nil || gotTyped.ActionOnFailure != ReadinessActionBlock {
		t.Fatalf("typed ptr readinessGate: got=%+v err=%v", gotTyped, err)
	}
	gotVal, err := ValidateReadinessGateMap(map[string]any{"readinessGate": ReadinessGateConfig{Enabled: true, TimeoutSeconds: 45}})
	if err != nil || gotVal == nil || gotVal.TimeoutSeconds != 45 {
		t.Fatalf("typed value readinessGate: got=%+v err=%v", gotVal, err)
	}
	if gotNilPtr, err := ValidateReadinessGateMap(map[string]any{"readinessGate": (*ReadinessGateConfig)(nil)}); gotNilPtr != nil || err != nil {
		t.Fatalf("typed nil ptr: got=%+v err=%v", gotNilPtr, err)
	}
}

func TestValidateReadinessGateMap_RejectsInvalidInputs(t *testing.T) {
	tooMany := make([]any, ReadinessGateMaxEntries+1)
	for i := range tooMany {
		tooMany[i] = "Plugin"
	}

	cases := []struct {
		name string
		raw  map[string]any
		want string
	}{
		{
			name: "non-object readinessGate",
			raw:  map[string]any{"readinessGate": "invalid"},
			want: "must be an object",
		},
		{
			name: "non-bool enabled",
			raw:  map[string]any{"readinessGate": map[string]any{"enabled": "yes"}},
			want: "enabled must be a boolean",
		},
		{
			name: "timeout below minimum",
			raw:  map[string]any{"readinessGate": map[string]any{"timeoutSeconds": float64(4)}},
			want: "between 5 and 600",
		},
		{
			name: "timeout above maximum",
			raw:  map[string]any{"readinessGate": map[string]any{"timeoutSeconds": float64(601)}},
			want: "between 5 and 600",
		},
		{
			name: "timeout fractional float",
			raw:  map[string]any{"readinessGate": map[string]any{"timeoutSeconds": 30.5}},
			want: "must be an integer",
		},
		{
			name: "timeout wrong type",
			raw:  map[string]any{"readinessGate": map[string]any{"timeoutSeconds": "60"}},
			want: "must be an integer",
		},
		{
			name: "invalid actionOnFailure",
			raw:  map[string]any{"readinessGate": map[string]any{"actionOnFailure": "reboot"}},
			want: "actionOnFailure",
		},
		{
			name: "non-string actionOnFailure",
			raw:  map[string]any{"readinessGate": map[string]any{"actionOnFailure": 123}},
			want: "actionOnFailure",
		},
		{
			name: "too many requiredPlugins",
			raw:  map[string]any{"readinessGate": map[string]any{"requiredPlugins": tooMany}},
			want: "cannot exceed 64",
		},
		{
			name: "requiredPlugins non-array",
			raw:  map[string]any{"readinessGate": map[string]any{"requiredPlugins": "PluginA"}},
			want: "must be an array",
		},
		{
			name: "requiredPlugins non-string item",
			raw:  map[string]any{"readinessGate": map[string]any{"requiredPlugins": []any{42}}},
			want: "must be strings",
		},
		{
			name: "requiredPlugins empty item",
			raw:  map[string]any{"readinessGate": map[string]any{"requiredPlugins": []any{"   "}}},
			want: "cannot be empty",
		},
		{
			name: "requiredPlugins oversized entry",
			raw:  map[string]any{"readinessGate": map[string]any{"requiredPlugins": []any{strings.Repeat("a", ReadinessGateMaxEntryLen+1)}}},
			want: "exceeds 128",
		},
		{
			name: "requiredPlugins unsafe chars",
			raw:  map[string]any{"readinessGate": map[string]any{"requiredPlugins": []any{"Plugin;rm -rf /"}}},
			want: "disallowed characters",
		},
		{
			name: "requireSignals unsafe chars",
			raw:  map[string]any{"readinessGate": map[string]any{"requireSignals": []any{"bad signal"}}},
			want: "disallowed characters",
		},
		{
			name: "non-bool blockLoginsUntilReady",
			raw:  map[string]any{"readinessGate": map[string]any{"blockLoginsUntilReady": "true"}},
			want: "must be a boolean",
		},
		{
			name: "unreadyKickMessage too long",
			raw:  map[string]any{"readinessGate": map[string]any{"unreadyKickMessage": strings.Repeat("x", ReadinessGateMaxKickMessageLen+1)}},
			want: "cannot exceed 512",
		},
		{
			name: "unreadyKickMessage control char",
			raw:  map[string]any{"readinessGate": map[string]any{"unreadyKickMessage": "bad\x00msg"}},
			want: "control characters",
		},
		{
			name: "failedKickMessage non-string",
			raw:  map[string]any{"readinessGate": map[string]any{"failedKickMessage": 99}},
			want: "must be a string",
		},
		{
			name: "failedKickMessage too long",
			raw:  map[string]any{"readinessGate": map[string]any{"failedKickMessage": strings.Repeat("y", ReadinessGateMaxKickMessageLen+1)}},
			want: "cannot exceed 512",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateReadinessGateMap(tc.raw)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestReadinessGateHelpersAndStateNormalization(t *testing.T) {
	if (&ReadinessGateConfig{}).EffectiveTimeoutSeconds() != ReadinessGateDefaultTimeoutSec {
		t.Fatal("expected default timeout")
	}
	if (&ReadinessGateConfig{TimeoutSeconds: 999}).EffectiveTimeoutSeconds() != ReadinessGateMaxTimeoutSec {
		t.Fatal("expected clamped max timeout")
	}

	// ParseReadinessGateFromServerConfig & IsReadinessGateEnabled
	if IsReadinessGateEnabled(nil) || IsReadinessGateEnabled([]byte(`{invalid`)) {
		t.Fatal("expected false for nil/invalid JSON")
	}
	if IsReadinessGateEnabled([]byte(`{"readinessGate":{"enabled":false}}`)) {
		t.Fatal("expected false when enabled=false")
	}
	if IsReadinessGateEnabled([]byte(`{"readinessGate":{"enabled":true,"actionOnFailure":"bogus"}}`)) {
		t.Fatal("expected false when readinessGate fails validation")
	}
	validJSON := []byte(`{"readinessGate":{"enabled":true,"requiredPlugins":["PluginA"],"timeoutSeconds":45,"actionOnFailure":"shutdown"}}`)
	if !IsReadinessGateEnabled(validJSON) {
		t.Fatal("expected true for valid enabled readinessGate")
	}
	parsed := ParseReadinessGateFromServerConfig(validJSON)
	if parsed == nil || parsed.TimeoutSeconds != 45 || parsed.ActionOnFailure != ReadinessActionShutdown {
		t.Fatalf("unexpected parsed readinessGate: %+v", parsed)
	}

	// NormalizeReadinessState allowlist
	for _, tc := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"disabled", ReadinessStateDisabled, true},
		{"  PENDING ", ReadinessStatePending, true},
		{"Ready", ReadinessStateReady, true},
		{"FAILED", ReadinessStateFailed, true},
		{"", "", false},
		{"UNKNOWN", "", false},
	} {
		got, ok := NormalizeReadinessState(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeReadinessState(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	// ValidateReadinessGateConfig direct error branches
	if err := ValidateReadinessGateConfig(nil); err != nil {
		t.Fatalf("nil struct should pass: %v", err)
	}
	if err := ValidateReadinessGateConfig(&ReadinessGateConfig{TimeoutSeconds: 2}); err == nil {
		t.Fatal("expected timeout error")
	}
	if err := ValidateReadinessGateConfig(&ReadinessGateConfig{ActionOnFailure: "crash"}); err == nil {
		t.Fatal("expected action error")
	}
	if err := ValidateReadinessGateConfig(&ReadinessGateConfig{RequiredPlugins: []string{"bad plugin"}}); err == nil {
		t.Fatal("expected plugin error")
	}
	if err := ValidateReadinessGateConfig(&ReadinessGateConfig{RequireSignals: []string{"bad signal"}}); err == nil {
		t.Fatal("expected signal error")
	}
	if err := ValidateReadinessGateConfig(&ReadinessGateConfig{UnreadyKickMessage: "bad\x01"}); err == nil {
		t.Fatal("expected unready kick error")
	}
	if err := ValidateReadinessGateConfig(&ReadinessGateConfig{FailedKickMessage: "bad\x7f"}); err == nil {
		t.Fatal("expected failed kick error")
	}
	// int32 / int64 timeout parsing
	if sec, err := parseReadinessTimeout(int32(30)); err != nil || sec != 30 {
		t.Fatalf("int32 timeout: %d %v", sec, err)
	}
	if sec, err := parseReadinessTimeout(int64(45)); err != nil || sec != 45 {
		t.Fatalf("int64 timeout: %d %v", sec, err)
	}
}
