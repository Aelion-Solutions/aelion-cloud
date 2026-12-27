package backups

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanBkStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type bkRow struct{ scan func(...any) error }

func (r bkRow) Scan(dest ...any) error { return r.scan(dest...) }

type bkRows struct {
	items []any
	idx   int
}

func (r *bkRows) Close()                                       {}
func (r *bkRows) Err() error                                   { return nil }
func (r *bkRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *bkRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *bkRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *bkRows) Scan(dest ...any) error { return scanBkStruct(r.items[r.idx-1], dest) }
func (r *bkRows) Values() ([]any, error) { return nil, nil }
func (r *bkRows) RawValues() [][]byte    { return nil }
func (r *bkRows) Conn() *pgx.Conn        { return nil }

type bkStubDB struct {
	roles     []db.Role
	users     []db.ListUsersWithRoleRow
	nodes     []db.Node
	templates []db.Template
	groups    []db.ListServerGroupsRow
	execErr   error
	execCount int
}

func (d *bkStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	d.execCount++
	return pgconn.CommandTag{}, d.execErr
}

func (d *bkStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListRoles"):
		return &bkRows{items: toAny(d.roles)}, nil
	case strings.Contains(sql, "ListUsersWithRole"):
		return &bkRows{items: toAny(d.users)}, nil
	case strings.Contains(sql, "ListNodes"):
		return &bkRows{items: toAny(d.nodes)}, nil
	case strings.Contains(sql, "ListTemplates"):
		return &bkRows{items: toAny(d.templates)}, nil
	case strings.Contains(sql, "ListServerGroups"):
		return &bkRows{items: toAny(d.groups)}, nil
	default:
		return &bkRows{}, nil
	}
}

func (d *bkStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "UpsertSetting") {
		row := db.SystemSetting{ID: "s1", Key: "branding.siteName", Value: "Aelion Cloud", Type: "string", Category: "branding"}
		return bkRow{scan: func(dest ...any) error { return scanBkStruct(row, dest) }}
	}
	return bkRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

func TestPanelBackupExportValidateAndRestore(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	slug := "admin"
	maint := db.PersistedNodeStatusMAINTENANCE
	desc := "desc"

	stub := &bkStubDB{
		roles: []db.Role{
			{ID: "r1", Name: "Custom", Slug: "custom", Permissions: []byte(`["servers.read"]`), Hierarchy: 40},
		},
		users: []db.ListUsersWithRoleRow{
			{ID: "u1", Username: "alice", Email: "alice@example.com", RoleSlug: &slug, IsActive: true, CreatedAt: now},
			{ID: "u2", Username: "bob", Email: "bob@example.com", CreatedAt: now},
		},
		nodes: []db.Node{
			{ID: "n1", Name: "alpha", Hostname: "alpha.example.com", Status: &maint, Tags: []byte(`["eu"]`), CreatedAt: now},
		},
		templates: []db.Template{
			{ID: "t1", Name: "Lobby", ServerSoftware: db.ServerSoftwarePAPER, MinecraftVersion: "1.21.4", Category: db.TemplateCategoryLOBBY, DefaultConfig: []byte(`{"memory":2048}`), DefaultRam: 2048, DefaultDisk: 10240, DefaultCores: 2, CreatedAt: now},
		},
		groups: []db.ListServerGroupsRow{
			{ID: "g1", Name: "Lobbies", Description: &desc, Type: db.ServerTypeLOBBY, TemplateID: "t1", Scaling: []byte(`{"enabled":true}`), ServerConfig: []byte(`{}`), NodeSelector: []byte(`{"tags":["eu"]}`), PlayerDistribution: db.PlayerDistributionStrategyBALANCE, Status: db.GroupStatusACTIVE, CreatedAt: now},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	setSvc := settings.NewService(st, nil)
	roleSvc := roles.NewService(st)
	svc := &PanelService{Q: q, Settings: setSvc, Roles: roleSvc}
	ctx := context.Background()

	// Nil Q guard
	if _, err := (&PanelService{}).ExportFull(ctx, "admin", ""); err == nil {
		t.Fatal("expected error with nil Q")
	}

	// ExportFull
	exported, err := svc.ExportFull(ctx, "admin", "note")
	if err != nil {
		t.Fatalf("ExportFull failed: %v", err)
	}
	if exported["version"] != "2.0" || exported["productVersion"] != aero.PanelVersion {
		t.Fatalf("unexpected export header: %+v", exported)
	}

	// Validate: valid v2.0, legacy v1.0 + version mismatch warning, invalid missing fields
	val := svc.Validate(map[string]any{
		"version": "1.0", "exportedAt": now.Format(time.RFC3339), "productVersion": "0.1.0",
		"settings": map[string]any{"branding.siteName": "Aelion"},
		"roles":    []any{map[string]any{"id": "r1"}},
	})
	if val["valid"] != true || len(val["warnings"].([]string)) != 2 {
		t.Fatalf("Validate v1.0: %+v", val)
	}
	badVal := svc.Validate(map[string]any{})
	if badVal["valid"] != false || len(badVal["errors"].([]string)) != 2 {
		t.Fatalf("Validate empty: %+v", badVal)
	}

	// Restore roles (skips system role), templates (string & map defaultConfig, string disk), groups
	payload := map[string]any{
		"settings": map[string]any{"branding.siteName": "Aelion Cloud"},
		"roles": []any{
			"skip-non-map",
			map[string]any{"id": "r-sys", "isSystem": true},
			map[string]any{"id": "r1", "name": "Dev", "slug": "dev", "description": "d", "color": "#fff", "permissions": []string{"servers.read"}, "hierarchy": float64(30), "isDefault": false},
			map[string]any{"id": "r2", "name": "Ops", "slug": "ops", "permissions": `["nodes.read"]`},
		},
		"templates": []any{
			"skip",
			map[string]any{"id": "t1", "name": "T1", "description": "d", "serverSoftware": "paper", "minecraftVersion": "1.21.4", "category": "lobby", "defaultConfig": map[string]any{"memory": 2048}, "defaultRam": float64(2048), "defaultDisk": "20480", "defaultCores": float64(2)},
			map[string]any{"id": "t2", "name": "T2", "serverSoftware": "PAPER", "category": "survival", "defaultConfig": `{"memory":1024}`, "defaultDisk": float64(10240)},
		},
		"groups": []any{
			"skip",
			map[string]any{"id": "g1", "name": "G1", "description": "d", "type": "LOBBY", "templateId": "t1", "scaling": map[string]any{"enabled": true}, "serverConfig": map[string]any{}, "nodeSelector": map[string]any{"tags": []string{"eu"}}, "playerDistribution": "balance", "status": "active"},
			map[string]any{"id": "g2", "name": "G2", "type": "SERVER_TYPE_GAME", "templateId": "t1", "scaling": `{}`, "serverConfig": `{}`, "nodeSelector": `{}`},
		},
	}

	res, err := svc.Restore(ctx, payload, RestoreOptions{
		RestoreSettings: true, RestoreRoles: true, RestoreTemplates: true, RestoreGroups: true,
	}, "admin")
	if err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	if res["settings"] != 1 || res["roles"] != 2 || res["templates"] != 2 || res["groups"] != 2 {
		t.Fatalf("unexpected restore counts: %+v", res)
	}

	// Restore error propagation
	stub.execErr = errors.New("upsert failed")
	if _, err := svc.Restore(ctx, payload, RestoreOptions{RestoreRoles: true}, "admin"); err == nil {
		t.Fatal("expected error propagating from restoreRoles")
	}
	if _, err := svc.Restore(ctx, payload, RestoreOptions{RestoreTemplates: true}, "admin"); err == nil {
		t.Fatal("expected error propagating from restoreTemplates")
	}
	if _, err := svc.Restore(ctx, payload, RestoreOptions{RestoreGroups: true}, "admin"); err == nil {
		t.Fatal("expected error propagating from restoreGroups")
	}

	// Pure helper edge cases
	if jsonValueOrNil(nil) != nil || jsonValueOrNil([]byte("bad")) != nil {
		t.Fatal("jsonValueOrNil edge cases")
	}
	if jsonRawString(nil) != nil || jsonRawString([]byte("raw")) != "raw" {
		t.Fatal("jsonRawString edge cases")
	}
	for cat, want := range map[string]db.TemplateCategory{
		"lobby": db.TemplateCategoryLOBBY, "survival": db.TemplateCategorySURVIVAL,
		"creative": db.TemplateCategoryCREATIVE, "proxy": db.TemplateCategoryPROXY,
		"custom": db.TemplateCategoryCUSTOM, "other": db.TemplateCategoryGAME,
	} {
		if got := templateCategoryFromBackup(cat); got != want {
			t.Errorf("templateCategoryFromBackup(%q) = %q, want %q", cat, got, want)
		}
	}
	if parseBackupDisk("bad") != 10240 || optionalStrField("", "fallback") != "fallback" || strDefault("", "def") != "def" {
		t.Fatal("backup coercion helpers mismatch")
	}
	if _, err := requiredStrField(map[string]any{"k": nil}, "k"); err == nil {
		t.Fatal("expected requiredStrField to reject nil")
	}
}
