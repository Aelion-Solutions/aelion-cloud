package settings

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanSettingStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type settingRow struct{ scan func(...any) error }

func (r settingRow) Scan(dest ...any) error { return r.scan(dest...) }

type settingRows struct {
	items []any
	idx   int
}

func (r *settingRows) Close()                                       {}
func (r *settingRows) Err() error                                   { return nil }
func (r *settingRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *settingRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *settingRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *settingRows) Scan(dest ...any) error {
	return scanSettingStruct(r.items[r.idx-1], dest)
}
func (r *settingRows) Values() ([]any, error) { return nil, nil }
func (r *settingRows) RawValues() [][]byte    { return nil }
func (r *settingRows) Conn() *pgx.Conn        { return nil }

type settingsStubDB struct {
	byKey       map[string]db.SystemSetting
	history     []db.ListSettingHistoryWithUserRow
	historyLog  []db.InsertSettingHistoryParams
	failListCat bool
	failHistory bool
	failGet     bool
	failUpsert  bool
}

func (d *settingsStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "InsertSettingHistory") {
		p := db.InsertSettingHistoryParams{
			ID:       args[0].(string),
			Key:      args[1].(string),
			Category: args[2].(string),
			NewValue: args[4].(string),
		}
		if args[3] != nil {
			p.OldValue = args[3].(*string)
		}
		if args[5] != nil {
			p.ChangedBy = args[5].(*string)
		}
		d.historyLog = append(d.historyLog, p)
	}
	return pgconn.CommandTag{}, nil
}

func (d *settingsStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	switch {
	case strings.Contains(sql, "ListSettingsByCategory"):
		if d.failListCat {
			return nil, errors.New("db error")
		}
		cat := args[0].(string)
		var items []any
		for _, s := range d.byKey {
			if s.Category == cat {
				items = append(items, s)
			}
		}
		return &settingRows{items: items}, nil
	case strings.Contains(sql, "ListSettings"):
		var items []any
		for _, s := range d.byKey {
			items = append(items, s)
		}
		return &settingRows{items: items}, nil
	case strings.Contains(sql, "ListSettingHistoryWithUser"):
		if d.failHistory {
			return nil, errors.New("history error")
		}
		items := make([]any, len(d.history))
		for i, h := range d.history {
			items[i] = h
		}
		return &settingRows{items: items}, nil
	default:
		return &settingRows{}, nil
	}
}

func (d *settingsStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "GetSetting"):
		if d.failGet {
			return settingRow{scan: func(...any) error { return errors.New("get error") }}
		}
		key := args[0].(string)
		row, ok := d.byKey[key]
		if !ok {
			return settingRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return settingRow{scan: func(dest ...any) error { return scanSettingStruct(row, dest) }}
	case strings.Contains(sql, "UpsertSetting"):
		if d.failUpsert {
			return settingRow{scan: func(...any) error { return errors.New("upsert error") }}
		}
		row := db.SystemSetting{
			ID:        args[0].(string),
			Key:       args[1].(string),
			Value:     args[2].(string),
			Type:      args[3].(string),
			Category:  args[4].(string),
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		d.byKey[row.Key] = row
		return settingRow{scan: func(dest ...any) error { return scanSettingStruct(row, dest) }}
	default:
		return settingRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestParseValueAndRedactSettingValue(t *testing.T) {
	if got := parseValue("42", "number"); got != 42 {
		t.Fatalf("int parse = %v", got)
	}
	if got := parseValue("42.7", "number"); got != 42 {
		t.Fatalf("float parse = %v", got)
	}
	if got := parseValue("not-a-num", "number"); got != nil {
		t.Fatalf("bad number = %v", got)
	}
	if got := parseValue("true", "boolean"); got != true {
		t.Fatalf("bool true = %v", got)
	}
	if got := parseValue("false", "boolean"); got != false {
		t.Fatalf("bool false = %v", got)
	}
	if got := parseValue(`{"a":1}`, "json"); reflect.ValueOf(got).Kind() != reflect.Map {
		t.Fatalf("json parse = %T", got)
	}
	if got := parseValue("{invalid", "json"); reflect.ValueOf(got).Kind() != reflect.Map {
		t.Fatalf("bad json fallback = %T", got)
	}
	if got := parseValue("hello", "string"); got != "hello" {
		t.Fatalf("string parse = %v", got)
	}

	// redactSettingValue
	if redactSettingValue("other.key", "secret") != "secret" {
		t.Fatal("non-customSources should not be touched")
	}
	if redactSettingValue("plugins.customSources", "not-slice") != "not-slice" {
		t.Fatal("non-slice customSources should pass through")
	}
	redacted := redactSettingValue("plugins.customSources", []any{
		map[string]any{"name": "p1", "token": "ghp_secret"},
		map[string]any{"name": "p2", "token": "   "},
		"raw-item",
	}).([]any)
	m0 := redacted[0].(map[string]any)
	if _, hasTok := m0["token"]; hasTok || m0["tokenConfigured"] != true {
		t.Fatalf("expected redacted tokenConfigured=true: %+v", m0)
	}
	m1 := redacted[1].(map[string]any)
	if _, hasTok := m1["token"]; hasTok {
		t.Fatalf("blank token should still be stripped: %+v", m1)
	}
	if redacted[2] != "raw-item" {
		t.Fatalf("non-map element mismatch: %v", redacted[2])
	}
}

func TestSettingsServiceFullLifecycle(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	user := "admin"
	oldVal := "false"
	stub := &settingsStubDB{
		byKey: map[string]db.SystemSetting{
			// Legacy role permissions with groups.* to exercise migrateRolePermissions
			"roles.developerPermissions": {
				ID: "s-dev", Key: "roles.developerPermissions",
				Value:    `["groups.read","groups.write","groups.read"]`,
				Type:     "json",
				Category: "roles",
			},
		},
		history: []db.ListSettingHistoryWithUserRow{
			{ID: "h1", Key: "ui.compactMode", Category: "ui", OldValue: &oldVal, NewValue: "true", ChangedBy: &user, ChangedByUsername: &user, CreatedAt: now},
		},
	}

	svc := NewService(&store.Store{Queries: db.New(stub)}, &config.Config{})
	ctx := context.Background()

	// Initialize populates defaults and migrates legacy groups.* permissions
	if err := svc.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	devPerms := stub.byKey["roles.developerPermissions"].Value
	if strings.Contains(devPerms, `"groups.read"`) || !strings.Contains(devPerms, `"server_groups.read"`) || !strings.Contains(devPerms, `"api_keys.read"`) {
		t.Fatalf("expected migrated developer permissions, got %s", devPerms)
	}
	// Idempotent second Initialize
	if err := svc.Initialize(ctx); err != nil {
		t.Fatalf("second Initialize: %v", err)
	}

	// Typed getters (stored + fallback + unknown)
	if svc.GetString(ctx, "branding.siteName", "fb") != ProductNameShort {
		t.Fatal("GetString stored mismatch")
	}
	if svc.GetString(ctx, "unknown.key", "fb") != "fb" {
		t.Fatal("GetString fallback mismatch")
	}
	if svc.GetNumber(ctx, "servers.defaultMemory", 999) != 2048 {
		t.Fatal("GetNumber stored mismatch")
	}
	if svc.GetNumber(ctx, "unknown.num", 999) != 999 {
		t.Fatal("GetNumber fallback mismatch")
	}
	if svc.GetBool(ctx, "ui.showServerPreviews", false) != true {
		t.Fatal("GetBool stored mismatch")
	}
	if svc.GetBool(ctx, "unknown.bool", true) != true {
		t.Fatal("GetBool fallback mismatch")
	}

	// Set across all supported value types + customSources redaction + unchanged skip
	if err := svc.SetMany(ctx, map[string]any{
		"ui.compactMode":        true,
		"ui.consoleLineLimit":   float64(2500),
		"custom.floatVal":       float64(1.5),
		"servers.defaultMemory": 4096,
		"branding.siteName":     "Aelion Test",
		"plugins.customSources": []map[string]any{{"name": "priv", "token": "tok-123"}},
	}, "u-admin"); err != nil {
		t.Fatalf("SetMany: %v", err)
	}
	// Setting same value again must not add another history row
	histBefore := len(stub.historyLog)
	if err := svc.Set(ctx, "branding.siteName", "Aelion Test", "u-admin"); err != nil {
		t.Fatalf("Set unchanged: %v", err)
	}
	if len(stub.historyLog) != histBefore {
		t.Fatal("expected unchanged Set not to log history")
	}
	// Verify plugins.customSources history was redacted
	foundRedacted := false
	for _, h := range stub.historyLog {
		if h.Key == "plugins.customSources" && h.NewValue == "[redacted]" {
			foundRedacted = true
		}
	}
	if !foundRedacted {
		t.Fatalf("expected redacted history for plugins.customSources: %+v", stub.historyLog)
	}

	// All & ByCategory redact customSources token
	all, err := svc.All(ctx)
	if err != nil || all["branding.siteName"] != "Aelion Test" {
		t.Fatalf("All: %+v err=%v", all, err)
	}
	aeroCat, err := svc.ByCategory(ctx, "aero")
	if err != nil {
		t.Fatalf("ByCategory aero: %v", err)
	}
	if _, ok := aeroCat["plugins.customSources"]; !ok {
		t.Fatalf("expected customSources in aero category: %+v", aeroCat)
	}

	// History happy path & error fallback
	hist, err := svc.History(ctx, "ui.compactMode", "ui", 0)
	if err != nil || len(hist) != 1 || hist[0].ID != "h1" {
		t.Fatalf("History: %+v err=%v", hist, err)
	}
	stub.failHistory = true
	if hist, err := svc.History(ctx, "", "", 10); err != nil || len(hist) != 0 {
		t.Fatalf("History error fallback: %+v err=%v", hist, err)
	}
	stub.failHistory = false

	// Public projection (happy path + fallback on DB error)
	pub := svc.Public(ctx)
	if pub["branding"].(map[string]any)["siteName"] != "Aelion Test" {
		t.Fatalf("Public branding: %+v", pub["branding"])
	}
	if pub["ui"].(map[string]any)["compactMode"] != true {
		t.Fatalf("Public ui: %+v", pub["ui"])
	}
	stub.failListCat = true
	fb := svc.Public(ctx)
	if fb["branding"].(map[string]any)["siteName"] != ProductNameShort {
		t.Fatalf("Public fallback: %+v", fb["branding"])
	}
	stub.failListCat = false

	// DB error on Get falls back to default for known key and nil for unknown key
	stub.failGet = true
	if svc.Get(ctx, "branding.siteName") != ProductNameShort {
		t.Fatal("expected default fallback on Get DB error")
	}
	if svc.Get(ctx, "completely.unknown") != nil {
		t.Fatal("expected nil on unknown Get DB error")
	}
	stub.failGet = false
}
