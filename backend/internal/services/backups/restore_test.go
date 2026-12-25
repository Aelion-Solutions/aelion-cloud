package backups

import (
	"context"
	"errors"
	"testing"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestRestoreRolesSecurityValidationAndCacheInvalidation(t *testing.T) {
	applog.InitTest()
	stub := &bkStubDB{
		roles: []db.Role{
			{ID: "r1", Name: "Initial", Slug: "initial", Permissions: []byte(`["servers.read"]`), Hierarchy: 50},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	roleSvc := roles.NewService(st)
	svc := &PanelService{Q: q, Settings: settings.NewService(st, nil), Roles: roleSvc}
	ctx := context.Background()

	// Warm role cache before restore.
	before, err := roleSvc.All(ctx)
	if err != nil || len(before) != 1 {
		t.Fatalf("warm cache failed: %+v err=%v", before, err)
	}

	invalidCases := map[string]map[string]any{
		"wildcard permission injection": {
			"id": "r-inj", "name": "Injected Admin", "slug": "injected-admin",
			"permissions": []any{"*"}, "hierarchy": float64(50),
		},
		"wildcard permission string json": {
			"id": "r-inj2", "name": "Injected", "slug": "injected2",
			"permissions": `["*"]`, "hierarchy": float64(50),
		},
		"reserved admin slug": {
			"id": "r-res", "name": "Fake Admin", "slug": "admin",
			"permissions": []any{"servers.read"}, "hierarchy": float64(50),
		},
		"reserved viewer slug": {
			"id": "r-res2", "name": "Fake Viewer", "slug": "viewer",
			"permissions": []any{"servers.read"}, "hierarchy": float64(50),
		},
		"hierarchy >= 1000": {
			"id": "r-hi", "name": "TooHigh", "slug": "toohigh",
			"permissions": []any{"servers.read"}, "hierarchy": float64(1000),
		},
		"hierarchy < 1": {
			"id": "r-lo", "name": "TooLow", "slug": "toolow",
			"permissions": []any{"servers.read"}, "hierarchy": float64(0),
		},
		"non-integer hierarchy": {
			"id": "r-frac", "name": "Frac", "slug": "frac",
			"permissions": []any{"servers.read"}, "hierarchy": float64(50.5),
		},
		"empty name": {
			"id": "r-nn", "name": "   ", "slug": "noname",
			"permissions": []any{"servers.read"}, "hierarchy": float64(50),
		},
		"empty id": {
			"id": "", "name": "NoID", "slug": "noid",
			"permissions": []any{"servers.read"}, "hierarchy": float64(50),
		},
		"invalid slug chars": {
			"id": "r-slug", "name": "BadSlug", "slug": "Bad_Slug!",
			"permissions": []any{"servers.read"}, "hierarchy": float64(50),
		},
		"legacy non-dotted permission": {
			"id": "r-leg", "name": "Legacy", "slug": "legacy",
			"permissions": []any{"read"}, "hierarchy": float64(50),
		},
		"non-string permission element": {
			"id": "r-num", "name": "NumPerm", "slug": "numperm",
			"permissions": []any{123}, "hierarchy": float64(50),
		},
		"malformed permissions json string": {
			"id": "r-badjson", "name": "BadJSON", "slug": "badjson",
			"permissions": "{not-an-array}", "hierarchy": float64(50),
		},
		"non-array permissions object": {
			"id": "r-obj", "name": "ObjPerm", "slug": "objperm",
			"permissions": map[string]any{"a": true}, "hierarchy": float64(50),
		},
	}

	for name, badRole := range invalidCases {
		_, err := svc.Restore(ctx, map[string]any{
			"roles": []any{badRole},
		}, RestoreOptions{RestoreRoles: true}, "admin")
		if !errors.Is(err, ErrInvalidBackup) {
			t.Fatalf("case %q: expected ErrInvalidBackup, got %v", name, err)
		}
	}

	// Valid restore succeeds and invalidates cached roles so next All() reloads DB.
	stub.roles = append(stub.roles, db.Role{
		ID: "r2", Name: "Support", Slug: "support", Permissions: []byte(`["servers.read"]`), Hierarchy: 150,
	})
	res, err := svc.Restore(ctx, map[string]any{
		"roles": []any{
			map[string]any{
				"id": "r2", "name": "Support", "slug": "support",
				"permissions": []any{"servers.read", "servers.read", "nodes.read"},
				"hierarchy":   float64(150),
			},
		},
	}, RestoreOptions{RestoreRoles: true}, "admin")
	if err != nil {
		t.Fatalf("valid role restore failed: %v", err)
	}
	if res["roles"] != 1 {
		t.Fatalf("expected 1 restored role, got %d", res["roles"])
	}
	after, err := roleSvc.All(ctx)
	if err != nil || len(after) != 2 {
		t.Fatalf("expected role cache invalidated and reloaded to 2 roles, got %d (err=%v)", len(after), err)
	}
}

func TestBackupExportRedactsSecretsAndRestoreSkipsRedactedPlaceholders(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()

	// Verify helper redaction directly on settings, templates, and group serverConfig.
	redactedSettings := redactBackupSettings(map[string]any{
		"branding.siteName": "Aelion Cloud",
		"mail.host":         "smtp.example.com",
		"mail.password":     "super-secret-smtp-pass",
		"custom.apiKey":     "should-be-stripped",
		"plugins.customSources": []any{
			map[string]any{
				"id":         "src-1",
				"githubRepo": "org/repo",
				"token":      "ghp_inline_secret",
			},
		},
	})
	if _, leaked := redactedSettings["mail.password"]; leaked {
		t.Fatal("mail.password must be stripped from backup export")
	}
	if _, leaked := redactedSettings["custom.apiKey"]; leaked {
		t.Fatal("custom.apiKey must be stripped from backup export")
	}
	sources := redactedSettings["plugins.customSources"].([]any)
	if _, leaked := sources[0].(map[string]any)["token"]; leaked {
		t.Fatal("inline plugin source token must be stripped from backup export")
	}
	if redactedSettings["branding.siteName"] != "Aelion Cloud" {
		t.Fatalf("non-secret setting lost: %+v", redactedSettings)
	}

	// Verify nested offsite S3 & aero secrets are stripped from exported group serverConfig and template defaultConfig.
	stub := &bkStubDB{
		templates: []db.Template{
			{
				ID: "t1", Name: "Lobby", ServerSoftware: db.ServerSoftwarePAPER,
				MinecraftVersion: "1.21.4", Category: db.TemplateCategoryLOBBY,
				DefaultConfig: []byte(`{"memory":2048,"offsiteConfig":{"bucket":"b","secretAccessKey":"s3-secret","accessKeyId":"s3-key"}}`),
				CreatedAt:     now,
			},
		},
		groups: []db.ListServerGroupsRow{
			{
				ID: "g1", Name: "Lobbies", Type: db.ServerTypeLOBBY, TemplateID: "t1",
				ServerConfig: []byte(`{"memory":2048,"aeroPanelToken":"tok-panel","offsite":{"secretAccessKey":"s3-secret","endpoint":"https://s3.example.com"}}`),
				CreatedAt:    now,
			},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	svc := &PanelService{Q: q, Settings: settings.NewService(st, nil), Roles: roles.NewService(st)}

	exported, err := svc.ExportFull(context.Background(), "admin", "u1")
	if err != nil {
		t.Fatalf("ExportFull failed: %v", err)
	}
	tpls := exported["templates"].([]map[string]any)
	tplCfg := tpls[0]["defaultConfig"].(map[string]any)
	offsiteCfg := tplCfg["offsiteConfig"].(map[string]any)
	if _, leaked := offsiteCfg["secretAccessKey"]; leaked {
		t.Fatal("template offsite secretAccessKey leaked in backup export")
	}
	if _, leaked := offsiteCfg["accessKeyId"]; leaked {
		t.Fatal("template offsite accessKeyId leaked in backup export")
	}
	if offsiteCfg["bucket"] != "b" {
		t.Fatalf("expected non-secret bucket preserved, got %+v", offsiteCfg)
	}

	grps := exported["groups"].([]map[string]any)
	grpCfg := grps[0]["serverConfig"].(map[string]any)
	if _, leaked := grpCfg["aeroPanelToken"]; leaked {
		t.Fatal("group aeroPanelToken leaked in backup export")
	}
	grpOffsite := grpCfg["offsite"].(map[string]any)
	if _, leaked := grpOffsite["secretAccessKey"]; leaked {
		t.Fatal("group offsite secretAccessKey leaked in backup export")
	}

	// Sanitize restore settings skips [redacted] and blank sensitive credentials.
	sanitized := sanitizeRestoreSettings(map[string]any{
		"branding.siteName": "Restored Name",
		"mail.password":     "",
		"custom.token":      "[redacted]",
	})
	if len(sanitized) != 1 || sanitized["branding.siteName"] != "Restored Name" {
		t.Fatalf("unexpected sanitized restore settings: %+v", sanitized)
	}
}
