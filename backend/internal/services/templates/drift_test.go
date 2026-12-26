package templates

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type driftStubRow struct {
	val any
	err error
}

func (r driftStubRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	rv := reflect.ValueOf(r.val)
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type driftStubRows struct {
	items []any
	idx   int
}

func (r *driftStubRows) Close()                                       {}
func (r *driftStubRows) Err() error                                   { return nil }
func (r *driftStubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *driftStubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *driftStubRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *driftStubRows) Scan(dest ...any) error {
	rv := reflect.ValueOf(r.items[r.idx-1])
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}
func (r *driftStubRows) Values() ([]any, error) { return nil, nil }
func (r *driftStubRows) RawValues() [][]byte    { return nil }
func (r *driftStubRows) Conn() *pgx.Conn        { return nil }

type driftStubDB struct {
	templates      map[string]db.Template
	groups         []db.ListServerGroupsRow
	serversByGroup map[string][]db.ListGroupServersForScalerRow
}

func (d *driftStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *driftStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	switch {
	case strings.Contains(sql, "ListServerGroups"):
		out := make([]any, 0, len(d.groups))
		for _, g := range d.groups {
			out = append(out, g)
		}
		return &driftStubRows{items: out}, nil
	case strings.Contains(sql, "ListGroupServersForScaler"):
		var gid string
		if len(args) > 0 {
			if ptr, ok := args[0].(*string); ok && ptr != nil {
				gid = *ptr
			}
		}
		rows := d.serversByGroup[gid]
		out := make([]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, row)
		}
		return &driftStubRows{items: out}, nil
	default:
		return &driftStubRows{}, nil
	}
}

func (d *driftStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "GetTemplateByID") {
		id, _ := args[0].(string)
		tpl, ok := d.templates[id]
		if !ok {
			return driftStubRow{err: pgx.ErrNoRows}
		}
		return driftStubRow{val: tpl}
	}
	return driftStubRow{err: pgx.ErrNoRows}
}

func TestGetDriftAggregatesGroupsRolloutsAndStaleServers(t *testing.T) {
	tplID := "tpl-1"
	otherTplID := "tpl-other"
	rev3 := int32(3)
	rev5 := int32(5)

	deployUpToDate, _ := json.Marshal(map[string]any{"templateId": tplID, "revision": 5})
	deployStale, _ := json.Marshal(map[string]any{"templateId": tplID, "revision": 3})
	deployRolling, _ := json.Marshal(map[string]any{
		"templateId": tplID,
		"revision":   3,
		"rollout":    map[string]any{"mode": "gradual", "targetTemplateId": tplID, "targetRevision": 5},
	})

	stub := &driftStubDB{
		templates: map[string]db.Template{
			tplID: {ID: tplID, Name: "Lobby Template", Revision: 5},
		},
		groups: []db.ListServerGroupsRow{
			{ID: "grp-fresh", Name: "lobby-fresh", TemplateID: tplID, TemplateDeploy: deployUpToDate},
			{ID: "grp-stale", Name: "lobby-stale", TemplateID: tplID, TemplateDeploy: deployStale},
			{ID: "grp-rolling", Name: "lobby-rolling", TemplateID: tplID, TemplateDeploy: deployRolling},
			{ID: "grp-unrelated", Name: "other", TemplateID: otherTplID, TemplateDeploy: deployStale},
		},
		serversByGroup: map[string][]db.ListGroupServersForScalerRow{
			"grp-fresh": {
				{ID: "s1", Name: "lobby-fresh-1", Status: db.ServerStatusRUNNING, TemplateID: &tplID, TemplateRevision: &rev5},
			},
			"grp-stale": {
				{ID: "s2", Name: "lobby-stale-1", Status: db.ServerStatusRUNNING, TemplateID: &tplID, TemplateRevision: &rev3},
				{ID: "s3", Name: "lobby-stale-2", Status: db.ServerStatusSTOPPED, TemplateID: &tplID, TemplateRevision: &rev5},
			},
			"grp-rolling": {
				{ID: "s4", Name: "lobby-rolling-1", Status: db.ServerStatusRUNNING, TemplateID: &tplID, TemplateRevision: &rev3},
			},
		},
	}

	svc := NewService(db.New(stub), nil, t.TempDir())

	_, notFoundErr := svc.GetDrift(context.Background(), "missing")
	require.NotNil(t, notFoundErr)
	assert.Equal(t, "NOT_FOUND", notFoundErr.Code)

	report, svcErr := svc.GetDrift(context.Background(), tplID)
	require.Nil(t, svcErr)
	assert.Equal(t, tplID, report.TemplateID)
	assert.Equal(t, "Lobby Template", report.TemplateName)
	assert.Equal(t, 5, report.LatestRevision)
	assert.Equal(t, 3, report.TotalGroups)
	assert.Equal(t, 2, report.StaleGroups)
	assert.Equal(t, 2, report.StaleServers)
	require.Len(t, report.Groups, 3)

	assert.False(t, report.Groups[0].IsStale)
	assert.Equal(t, 0, report.Groups[0].StaleServerCount)

	assert.True(t, report.Groups[1].IsStale)
	assert.False(t, report.Groups[1].RolloutActive)
	assert.Equal(t, 2, report.Groups[1].TotalServers)
	assert.Equal(t, 1, report.Groups[1].StaleServerCount)
	assert.True(t, report.Groups[1].Servers[0].IsStale)
	assert.Equal(t, "running", report.Groups[1].Servers[0].Status)
	assert.False(t, report.Groups[1].Servers[1].IsStale)

	assert.True(t, report.Groups[2].IsStale)
	assert.True(t, report.Groups[2].RolloutActive)
}
