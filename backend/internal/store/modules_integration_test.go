//go:build integration

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil"
)

func TestModuleLists(t *testing.T) {
	testutil.SkipIfUnavailable(t)
	ctx := context.Background()
	dbURL, drop := testutil.CreateIsolatedDatabase(t, testutil.DatabaseAdminURL())
	defer drop()
	st, err := store.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	q := st.Queries
	for _, sql := range []string{
		`INSERT INTO nodes (id, name, hostname, tags) VALUES ('n1', 'n1', 'n1', '[]')`,
		`INSERT INTO templates (id, name, server_software, minecraft_version, category) VALUES ('t1', 't1', 'PAPER', '1.21.4', 'LOBBY')`,
		`INSERT INTO server_groups (id, name, type, template_id) VALUES ('g1', 'g1', 'LOBBY', 't1')`,
		`INSERT INTO servers (id, name, group_id, node_id, software, version, management_type, port, memory, max_players)
		 SELECT 's' || i, 's' || i, 'g1', 'n1', 'PAPER', '1.21.4', 'GROUP', 25565 + i, 1024, 20 FROM generate_series(1, 4) i`,
	} {
		if _, err := st.Pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	row, err := q.GetServerModuleSources(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if row.Modules != nil || row.ModuleState != nil || row.ModuleOverrides != nil || row.TemplateModules != nil {
		t.Fatalf("existing rows must have no list: %+v", row)
	}

	before, err := q.GetTemplateByID(ctx, "t1")
	if err != nil {
		t.Fatal(err)
	}
	after, err := q.SetTemplateModules(ctx, db.SetTemplateModulesParams{ID: "t1", Modules: []byte(`[{"id": "signs"}]`)})
	if err != nil || after.Revision != before.Revision+1 {
		t.Fatalf("revision = %d, want %d (%v)", after.Revision, before.Revision+1, err)
	}
	if _, err := q.SetServerGroupModuleOverrides(ctx, db.SetServerGroupModuleOverridesParams{ID: "g1", ModuleOverrides: []byte(`{"add": [], "remove": ["signs"]}`)}); err != nil {
		t.Fatal(err)
	}
	group := "g1"
	rows, err := q.ListGroupModuleSources(ctx, &group)
	if err != nil || len(rows) != 4 {
		t.Fatalf("rows = %d, %v", len(rows), err)
	}
	if r := rows[0]; string(r.TemplateModules) != `[{"id": "signs"}]` || r.ModuleOverrides == nil || *r.TemplateID != "t1" {
		t.Fatalf("row = %+v", r)
	}

	// A server that leaves its group keeps the list it had there. What a failed
	// first sync stored says nothing about the list.
	// t2 is what the group switched to while its servers still run on t1.
	if _, err := st.Pool.Exec(ctx, `INSERT INTO templates (id, name, modules) VALUES ('t2', 't2', '[]')`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool.Exec(ctx, `UPDATE server_groups SET template_id = 't2'`); err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct{ template, overrides, state, want string }{
		{`[{"id": "signs", "version": "1.2.0", "required": true}]`, `null`, `{"error": "x", "modules": []}`, `[{"id": "signs", "version": "1.2.0", "required": true}]`},
		{`[{"id": "signs"}, {"id": "npcs"}, {"id": "nick"}]`, `{"add": [{"id": "nick", "required": true}], "remove": ["signs"]}`, `null`, `[{"id": "npcs"}, {"id": "nick", "required": true}]`},
		{`[{"id": "signs"}]`, `{"add": [], "remove": ["signs"]}`, `null`, `[]`},
		{`null`, `null`, `null`, ``},
		{`null`, `{"add": [{"id": "nick", "required": false}], "remove": []}`, `{"syncedAt": "x", "modules": [{"id": "signs", "file": "x.jar"}, {"id": "nick", "required": false}]}`, `[{"id": "signs", "required": false}, {"id": "nick", "required": false}]`},
		{`null`, `{"add": [{"id": "nick"}], "remove": []}`, `{"error": "x", "modules": null}`, ``},
	} {
		for _, all := range []bool{false, true} {
			nullable := func(s string) []byte {
				if s == "null" {
					return nil
				}
				return []byte(s)
			}
			for _, step := range []struct {
				sql string
				arg any
			}{
				{`UPDATE templates SET modules = $1 WHERE id = 't1'`, nullable(tc.template)},
				{`UPDATE server_groups SET module_overrides = $1`, nullable(tc.overrides)},
				{`UPDATE servers SET group_id = 'g1', management_type = 'GROUP', template_id = 't1', modules = NULL, module_state = $1`, nullable(tc.state)},
			} {
				if _, err := st.Pool.Exec(ctx, step.sql, step.arg); err != nil {
					t.Fatal(err)
				}
			}
			if all {
				_, err = q.ReleaseServersFromGroup(ctx, &group)
			} else {
				_, err = q.ReleaseServerFromGroup(ctx, "s1")
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := q.GetServerModuleSources(ctx, "s1")
			if err != nil || !sameJSON(t, got.Modules, tc.want) || got.GroupID != nil {
				t.Errorf("case %d (all %v): modules = %s, want %s (%v)", i, all, got.Modules, tc.want, err)
			}
		}
	}
}

func sameJSON(t *testing.T, got []byte, want string) bool {
	t.Helper()
	if len(got) == 0 || want == "" {
		return len(got) == 0 && want == ""
	}
	var a, b any
	if err := errors.Join(json.Unmarshal(got, &a), json.Unmarshal([]byte(want), &b)); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(a, b)
}
