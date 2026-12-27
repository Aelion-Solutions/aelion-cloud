package backups

import (
	"context"
	"errors"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestRestorePreservesUppercaseEnumsAndRejectsMissingRequiredFields(t *testing.T) {
	groups := []any{
		map[string]any{
			"id":                 "grp-proxy-1",
			"name":               "Edge Proxy",
			"type":               "PROXY",
			"templateId":         "tpl-1",
			"playerDistribution": "LOWEST_PING",
			"status":             "ACTIVE",
			"serverConfig":       map[string]any{"jvmArgs": []string{"-XX:+UseG1GC"}},
		},
		map[string]any{
			"id":                 "grp-lobby-1",
			"name":               "Main Lobby",
			"type":               "LOBBY",
			"templateId":         "tpl-2",
			"playerDistribution": "ROUND_ROBIN",
			"status":             "SCALING",
		},
	}

	prepared, err := prepareRestoreGroups(groups)
	if err != nil {
		t.Fatalf("prepareRestoreGroups valid failed: %v", err)
	}
	if len(prepared) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(prepared))
	}
	if prepared[0].Type != db.ServerTypePROXY || prepared[0].PlayerDistribution != db.PlayerDistributionStrategyLOWESTPING || prepared[0].Status != db.GroupStatusACTIVE {
		t.Fatalf("group 0 enums corrupted: %+v", prepared[0])
	}
	if prepared[1].Type != db.ServerTypeLOBBY || prepared[1].PlayerDistribution != db.PlayerDistributionStrategyROUNDROBIN || prepared[1].Status != db.GroupStatusSCALING {
		t.Fatalf("group 1 enums corrupted: %+v", prepared[1])
	}

	// Missing required fields must return ErrInvalidBackup (never "<nil>").
	_, err = prepareRestoreGroups([]any{map[string]any{"name": "No ID", "templateId": "tpl-1"}})
	if !errors.Is(err, ErrInvalidBackup) {
		t.Fatalf("expected ErrInvalidBackup for missing id, got %v", err)
	}
}

func TestBackupValidateAndRestoreRejectUnsafeServerConfigAndRedactSnakeCaseSecrets(t *testing.T) {
	redacted := redactNestedSecrets(map[string]any{
		"secret_access_key": "s3-secret",
		"api_key":           "k-secret",
		"private_key":       "pem-secret",
		"aero_panel_token":  "tok-secret",
		"smtp_password":     "mail-secret",
		"safe_field":        "ok",
	}).(map[string]any)
	for _, secretKey := range []string{"secret_access_key", "api_key", "private_key", "aero_panel_token", "smtp_password"} {
		if _, exists := redacted[secretKey]; exists {
			t.Errorf("expected snake_case secret %q to be redacted", secretKey)
		}
	}
	if redacted["safe_field"] != "ok" {
		t.Errorf("expected safe_field preserved")
	}

	// Preserving customSources tokens on unchanged origin, dropping on changed origin.
	existing := []any{
		map[string]any{"id": "src-1", "provider": "forgejo", "baseUrl": "https://git.example.com", "token": "secret-tok"},
		map[string]any{"id": "src-2", "provider": "forgejo", "baseUrl": "https://git.example.com", "token": "secret-tok-2"},
	}
	incoming := []any{
		map[string]any{"id": "src-1", "provider": "forgejo", "baseUrl": "https://git.example.com"},
		map[string]any{"id": "src-2", "provider": "forgejo", "baseUrl": "https://evil.example.com"},
	}
	merged := mergePreservedCustomSourceTokens(existing, incoming).([]any)
	if merged[0].(map[string]any)["token"] != "secret-tok" {
		t.Fatalf("expected token preserved for unchanged origin")
	}
	if _, hasTok := merged[1].(map[string]any)["token"]; hasTok {
		t.Fatalf("expected token NOT preserved when origin changed")
	}

	svc := &PanelService{}
	malicious := map[string]any{
		"version":    "2.0",
		"exportedAt": "2026-01-01T00:00:00Z",
		"groups": []any{
			map[string]any{
				"id":         "g-evil",
				"name":       "Evil",
				"templateId": "tpl-1",
				"serverConfig": map[string]any{
					"jvmArgs":     []string{"-javaagent:/tmp/evil.jar"},
					"environment": map[string]string{"LD_PRELOAD": "/tmp/x.so"},
				},
			},
		},
	}

	val := svc.Validate(malicious)
	if val["valid"] != false {
		t.Fatalf("expected Validate to reject unsafe serverConfig, got %+v", val)
	}
	if _, err := svc.Restore(context.Background(), malicious, RestoreOptions{RestoreGroups: true}, "admin"); !errors.Is(err, ErrInvalidBackup) {
		t.Fatalf("expected Restore to reject unsafe serverConfig with ErrInvalidBackup, got %v", err)
	}
}
