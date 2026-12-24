package settings

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type stubRow struct {
	scan func(dest ...any) error
}

func (r stubRow) Scan(dest ...any) error { return r.scan(dest...) }

type stubRows struct {
	items []db.SystemSetting
	idx   int
}

func (r *stubRows) Close()                                       {}
func (r *stubRows) Err() error                                   { return nil }
func (r *stubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *stubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *stubRows) Next() bool {
	if r.idx >= len(r.items) {
		return false
	}
	r.idx++
	return true
}
func (r *stubRows) Scan(dest ...any) error {
	item := r.items[r.idx-1]
	*(dest[0].(*string)) = item.ID
	*(dest[1].(*string)) = item.Key
	*(dest[2].(*string)) = item.Value
	*(dest[3].(*string)) = item.Type
	*(dest[4].(*string)) = item.Category
	*(dest[5].(*time.Time)) = item.CreatedAt
	*(dest[6].(*time.Time)) = item.UpdatedAt
	return nil
}
func (r *stubRows) Values() ([]any, error) { return nil, nil }
func (r *stubRows) RawValues() [][]byte    { return nil }
func (r *stubRows) Conn() *pgx.Conn        { return nil }

type stubDB struct {
	settings map[string]db.SystemSetting
	history  []struct {
		key      string
		oldValue *string
		newValue string
	}
}

func (s *stubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "INSERT INTO setting_history") {
		var oldPtr *string
		if p, ok := args[3].(*string); ok {
			oldPtr = p
		}
		s.history = append(s.history, struct {
			key      string
			oldValue *string
			newValue string
		}{
			key:      args[1].(string),
			oldValue: oldPtr,
			newValue: args[4].(string),
		})
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (s *stubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	var items []db.SystemSetting
	for _, st := range s.settings {
		if strings.Contains(sql, "WHERE category = $1") && st.Category != args[0].(string) {
			continue
		}
		items = append(items, st)
	}
	return &stubRows{items: items}, nil
}

func (s *stubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "INSERT INTO system_settings") {
		row := db.SystemSetting{
			ID:       args[0].(string),
			Key:      args[1].(string),
			Value:    args[2].(string),
			Type:     args[3].(string),
			Category: args[4].(string),
		}
		s.settings[row.Key] = row
		return stubRow{scan: func(dest ...any) error {
			*(dest[0].(*string)) = row.ID
			*(dest[1].(*string)) = row.Key
			*(dest[2].(*string)) = row.Value
			*(dest[3].(*string)) = row.Type
			*(dest[4].(*string)) = row.Category
			return nil
		}}
	}
	key := args[0].(string)
	row, ok := s.settings[key]
	if !ok {
		return stubRow{scan: func(_ ...any) error { return pgx.ErrNoRows }}
	}
	return stubRow{scan: func(dest ...any) error {
		*(dest[0].(*string)) = row.ID
		*(dest[1].(*string)) = row.Key
		*(dest[2].(*string)) = row.Value
		*(dest[3].(*string)) = row.Type
		*(dest[4].(*string)) = row.Category
		return nil
	}}
}

func TestRedactSettingValue(t *testing.T) {
	if got := redactSettingValue("other.key", "plain"); got != "plain" {
		t.Fatalf("unexpected non-custom key result: %v", got)
	}
	if got := redactSettingValue("plugins.customSources", "not-a-slice"); got != "not-a-slice" {
		t.Fatalf("unexpected non-slice result: %v", got)
	}

	input := []any{
		"raw-item",
		map[string]any{"id": "p1", "token": "ghp_secret", "enabled": true},
		map[string]any{"id": "p2", "token": "   ", "enabled": false},
	}
	got := redactSettingValue("plugins.customSources", input).([]any)
	if len(got) != 3 || got[0] != "raw-item" {
		t.Fatalf("unexpected redacted output: %#v", got)
	}
	first := got[1].(map[string]any)
	if _, hasToken := first["token"]; hasToken {
		t.Fatalf("token must be stripped: %#v", first)
	}
	if first["tokenConfigured"] != true {
		t.Fatalf("expected tokenConfigured=true: %#v", first)
	}
	second := got[2].(map[string]any)
	if _, hasToken := second["token"]; hasToken {
		t.Fatalf("blank token must be stripped: %#v", second)
	}
	if _, hasCfg := second["tokenConfigured"]; hasCfg {
		t.Fatalf("blank token must not set tokenConfigured: %#v", second)
	}
}

func TestByCategoryAllAndSetRedactsCustomSources(t *testing.T) {
	applog.InitTest()
	fake := &stubDB{
		settings: map[string]db.SystemSetting{
			"plugins.customSources": {
				ID:       "s1",
				Key:      "plugins.customSources",
				Value:    `[{"id":"priv","token":"secret123","enabled":true}]`,
				Type:     "json",
				Category: "aero",
			},
		},
	}
	svc := NewService(&store.Store{Queries: db.New(fake)}, nil)
	ctx := context.Background()

	byCat, err := svc.ByCategory(ctx, "aero")
	if err != nil {
		t.Fatalf("ByCategory: %v", err)
	}
	items := byCat["plugins.customSources"].([]any)
	entry := items[0].(map[string]any)
	if _, hasTok := entry["token"]; hasTok || entry["tokenConfigured"] != true {
		t.Fatalf("ByCategory did not redact token: %#v", entry)
	}

	all, err := svc.All(ctx)
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	allItems := all["plugins.customSources"].([]any)
	if _, hasTok := allItems[0].(map[string]any)["token"]; hasTok {
		t.Fatalf("All did not redact token: %#v", allItems[0])
	}

	// Updating plugins.customSources must record [redacted] in setting history.
	err = svc.Set(ctx, "plugins.customSources", []map[string]any{{"id": "priv", "token": "newsecret"}}, "user-1")
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	if len(fake.history) != 1 {
		t.Fatalf("expected 1 history entry, got %d", len(fake.history))
	}
	h := fake.history[0]
	if h.newValue != "[redacted]" || h.oldValue == nil || *h.oldValue != "[redacted]" {
		t.Fatalf("expected redacted history, got old=%v new=%q", h.oldValue, h.newValue)
	}
}
