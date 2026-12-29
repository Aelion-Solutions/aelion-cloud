package schedules

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	groupssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestCronParserAndNextRun(t *testing.T) {
	base := time.Date(2026, 6, 1, 10, 15, 30, 0, time.UTC)

	tests := []struct {
		name string
		expr string
		tz   string
		from time.Time
		want time.Time
	}{
		{
			name: "every 15 minutes",
			expr: "*/15 * * * *",
			tz:   "UTC",
			from: base,
			want: time.Date(2026, 6, 1, 10, 30, 0, 0, time.UTC),
		},
		{
			name: "daily 4am UTC",
			expr: "0 4 * * *",
			tz:   "",
			from: base,
			want: time.Date(2026, 6, 2, 4, 0, 0, 0, time.UTC),
		},
		{
			name: "macro @hourly",
			expr: "@hourly",
			tz:   "UTC",
			from: base,
			want: time.Date(2026, 6, 1, 11, 0, 0, 0, time.UTC),
		},
		{
			name: "macro @daily",
			expr: "@daily",
			tz:   "UTC",
			from: base,
			want: time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "named weekday and month",
			expr: "30 8 * JUN TUE",
			tz:   "UTC",
			from: base, // Mon June 1 2026
			want: time.Date(2026, 6, 2, 8, 30, 0, 0, time.UTC),
		},
		{
			name: "sunday as 7",
			expr: "0 12 * * 7",
			tz:   "UTC",
			from: base, // Mon June 1 2026 -> Sun June 7 2026
			want: time.Date(2026, 6, 7, 12, 0, 0, 0, time.UTC),
		},
		{
			name: "vixie DOM or DOW match",
			expr: "0 0 15 * WED",
			tz:   "UTC",
			from: base, // Mon June 1 2026 -> Wed June 3 matches DOW before June 15
			want: time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC),
		},
		{
			name: "stepped range",
			expr: "5-25/10 10 * * *",
			tz:   "UTC",
			from: base, // 10:15:30 -> next is 10:25
			want: time.Date(2026, 6, 1, 10, 25, 0, 0, time.UTC),
		},
		{
			name: "leap day feb 29",
			expr: "0 0 29 2 *",
			tz:   "UTC",
			from: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
			want: time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ComputeNextRun(tc.expr, tc.tz, tc.from)
			if err != nil {
				t.Fatalf("ComputeNextRun(%q, %q): %v", tc.expr, tc.tz, err)
			}
			if !got.Equal(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}

	// Timezone conversion check (America/New_York is UTC-4 in June).
	if loc, err := time.LoadLocation("America/New_York"); err == nil {
		got, err := ComputeNextRun("0 8 * * *", "America/New_York", time.Date(2026, 6, 1, 11, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("ComputeNextRun NY: %v", err)
		}
		want := time.Date(2026, 6, 1, 8, 0, 0, 0, loc).UTC()
		if !got.Equal(want) {
			t.Fatalf("NY got %v, want %v", got, want)
		}
	}

	// Invalid expressions & timezone.
	for _, bad := range []string{"", "* * *", "60 * * * *", "* 24 * * *", "* * 32 * *", "* * * 13 *", "* * * * 8", "*/0 * * * *", "5-2 * * * *", "1,,2 * * * *"} {
		if _, err := ParseCron(bad); err == nil {
			t.Errorf("expected error for invalid cron %q", bad)
		}
	}
	if _, _, err := LoadLocation("Mars/Olympus_Mons"); err == nil {
		t.Error("expected error for invalid timezone")
	}
}

// mockSchedDB implements db.DBTX in memory.
type mockSchedDB struct {
	mu      sync.Mutex
	tasks   map[string]db.ScheduledTask
	runs    []db.ScheduledTaskRun
	servers []db.Server
	tagSrvs map[string][]db.Server
	tagGrps map[string][]string
	groups  []db.ListServerGroupsRow
}

func newMockSchedDB() *mockSchedDB {
	return &mockSchedDB{
		tasks:   make(map[string]db.ScheduledTask),
		tagSrvs: make(map[string][]db.Server),
		tagGrps: make(map[string][]string),
	}
}

func qName(sql string) string {
	line := sql
	if i := strings.IndexByte(sql, '\n'); i >= 0 {
		line = sql[:i]
	}
	line = strings.TrimSpace(strings.TrimPrefix(line, "-- name: "))
	if i := strings.IndexByte(line, ' '); i >= 0 {
		return line[:i]
	}
	return line
}

type sRow struct{ fn func(...any) error }

func (r sRow) Scan(dest ...any) error { return r.fn(dest...) }

type sRows struct {
	idx   int
	items []func(...any) error
}

func (r *sRows) Close()                                       {}
func (r *sRows) Err() error                                   { return nil }
func (r *sRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *sRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *sRows) Values() ([]any, error)                       { return nil, nil }
func (r *sRows) RawValues() [][]byte                          { return nil }
func (r *sRows) Conn() *pgx.Conn                              { return nil }
func (r *sRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *sRows) Scan(dest ...any) error { return r.items[r.idx-1](dest...) }

func scanTask(t db.ScheduledTask) func(...any) error {
	return func(dest ...any) error {
		*(dest[0].(*string)) = t.ID
		*(dest[1].(*string)) = t.Name
		*(dest[2].(*string)) = t.CronExpr
		*(dest[3].(*string)) = t.Timezone
		*(dest[4].(*string)) = t.TargetType
		*(dest[5].(**string)) = t.TargetID
		*(dest[6].(*string)) = t.Action
		*(dest[7].(*[]byte)) = t.PayloadJson
		*(dest[8].(*bool)) = t.Enabled
		*(dest[9].(**time.Time)) = t.NextRunAt
		*(dest[10].(**time.Time)) = t.LastRunAt
		*(dest[11].(**string)) = t.LastStatus
		*(dest[12].(**string)) = t.LastError
		*(dest[13].(*time.Time)) = t.CreatedAt
		*(dest[14].(*time.Time)) = t.UpdatedAt
		return nil
	}
}

func scanRun(r db.ScheduledTaskRun) func(...any) error {
	return func(dest ...any) error {
		*(dest[0].(*string)) = r.ID
		*(dest[1].(*string)) = r.TaskID
		*(dest[2].(*time.Time)) = r.StartedAt
		*(dest[3].(**time.Time)) = r.FinishedAt
		*(dest[4].(*string)) = r.Status
		*(dest[5].(*int32)) = r.TargetsTotal
		*(dest[6].(*int32)) = r.TargetsSucceeded
		*(dest[7].(*int32)) = r.TargetsFailed
		*(dest[8].(**string)) = r.Output
		*(dest[9].(**string)) = r.Error
		*(dest[10].(*string)) = r.TriggeredBy
		return nil
	}
}

func scanServer(srv db.Server) func(...any) error {
	return func(dest ...any) error {
		rv := reflect.ValueOf(srv)
		for i := 0; i < rv.NumField() && i < len(dest); i++ {
			dv := reflect.ValueOf(dest[i]).Elem()
			fv := rv.Field(i)
			if fv.Type().AssignableTo(dv.Type()) {
				dv.Set(fv)
			}
		}
		return nil
	}
}

func (m *mockSchedDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch qName(sql) {
	case "DeleteScheduledTask":
		id := args[0].(string)
		if _, ok := m.tasks[id]; ok {
			delete(m.tasks, id)
			return pgconn.NewCommandTag("DELETE 1"), nil
		}
		return pgconn.NewCommandTag("DELETE 0"), nil
	case "AdvanceScheduledTaskNextRun":
		id := args[0].(string)
		if t, ok := m.tasks[id]; ok {
			t.NextRunAt = args[1].(*time.Time)
			t.LastRunAt = args[2].(*time.Time)
			m.tasks[id] = t
		}
	case "UpdateScheduledTaskResult":
		id := args[0].(string)
		if t, ok := m.tasks[id]; ok {
			t.LastRunAt = args[1].(*time.Time)
			t.LastStatus = args[2].(*string)
			t.LastError = args[3].(*string)
			m.tasks[id] = t
		}
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (m *mockSchedDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch qName(sql) {
	case "GetScheduledTaskByID":
		t, ok := m.tasks[args[0].(string)]
		if !ok {
			return sRow{fn: func(...any) error { return pgx.ErrNoRows }}
		}
		return sRow{fn: scanTask(t)}
	case "InsertScheduledTask":
		now := time.Now().UTC()
		t := db.ScheduledTask{
			ID:          args[0].(string),
			Name:        args[1].(string),
			CronExpr:    args[2].(string),
			Timezone:    args[3].(string),
			TargetType:  args[4].(string),
			TargetID:    args[5].(*string),
			Action:      args[6].(string),
			PayloadJson: args[7].([]byte),
			Enabled:     args[8].(bool),
			NextRunAt:   args[9].(*time.Time),
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		m.tasks[t.ID] = t
		return sRow{fn: scanTask(t)}
	case "UpdateScheduledTask":
		id := args[0].(string)
		prev, ok := m.tasks[id]
		if !ok {
			return sRow{fn: func(...any) error { return pgx.ErrNoRows }}
		}
		t := db.ScheduledTask{
			ID:          id,
			Name:        args[1].(string),
			CronExpr:    args[2].(string),
			Timezone:    args[3].(string),
			TargetType:  args[4].(string),
			TargetID:    args[5].(*string),
			Action:      args[6].(string),
			PayloadJson: args[7].([]byte),
			Enabled:     args[8].(bool),
			NextRunAt:   args[9].(*time.Time),
			CreatedAt:   prev.CreatedAt,
			UpdatedAt:   time.Now().UTC(),
		}
		m.tasks[id] = t
		return sRow{fn: scanTask(t)}
	case "InsertScheduledTaskRun":
		r := db.ScheduledTaskRun{
			ID:           args[0].(string),
			TaskID:       args[1].(string),
			StartedAt:    args[2].(time.Time),
			Status:       args[3].(string),
			TargetsTotal: args[4].(int32),
			TriggeredBy:  args[5].(string),
		}
		m.runs = append([]db.ScheduledTaskRun{r}, m.runs...)
		return sRow{fn: scanRun(r)}
	case "CompleteScheduledTaskRun":
		id := args[0].(string)
		for i := range m.runs {
			if m.runs[i].ID == id {
				m.runs[i].FinishedAt = args[1].(*time.Time)
				m.runs[i].Status = args[2].(string)
				m.runs[i].TargetsTotal = args[3].(int32)
				m.runs[i].TargetsSucceeded = args[4].(int32)
				m.runs[i].TargetsFailed = args[5].(int32)
				m.runs[i].Output = args[6].(*string)
				m.runs[i].Error = args[7].(*string)
				return sRow{fn: scanRun(m.runs[i])}
			}
		}
		return sRow{fn: func(...any) error { return pgx.ErrNoRows }}
	case "GetServerByID":
		id := args[0].(string)
		for _, srv := range m.servers {
			if srv.ID == id {
				return sRow{fn: scanServer(srv)}
			}
		}
		return sRow{fn: func(...any) error { return pgx.ErrNoRows }}
	}
	return sRow{fn: func(...any) error { return pgx.ErrNoRows }}
}

func (m *mockSchedDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch qName(sql) {
	case "ListScheduledTasks":
		items := make([]func(...any) error, 0, len(m.tasks))
		for _, t := range m.tasks {
			items = append(items, scanTask(t))
		}
		return &sRows{items: items}, nil
	case "ClaimDueScheduledTasks":
		now := args[0].(*time.Time)
		items := make([]func(...any) error, 0)
		for _, t := range m.tasks {
			if t.Enabled && t.NextRunAt != nil && !t.NextRunAt.After(*now) {
				items = append(items, scanTask(t))
			}
		}
		return &sRows{items: items}, nil
	case "ListScheduledTaskRuns":
		taskID := args[0].(string)
		limit := int(args[1].(int32))
		items := make([]func(...any) error, 0)
		for _, r := range m.runs {
			if r.TaskID == taskID {
				items = append(items, scanRun(r))
				if len(items) >= limit {
					break
				}
			}
		}
		return &sRows{items: items}, nil
	case "ListServers":
		var groupFilter *string
		if len(args) > 0 {
			groupFilter, _ = args[0].(*string)
		}
		items := make([]func(...any) error, 0)
		for _, srv := range m.servers {
			if groupFilter != nil && (srv.GroupID == nil || *srv.GroupID != *groupFilter) {
				continue
			}
			items = append(items, scanServer(srv))
		}
		return &sRows{items: items}, nil
	case "ListServersByTagID":
		srvs := m.tagSrvs[args[0].(string)]
		items := make([]func(...any) error, 0, len(srvs))
		for _, srv := range srvs {
			items = append(items, scanServer(srv))
		}
		return &sRows{items: items}, nil
	case "ListGroupIDsByTagID":
		ids := m.tagGrps[args[0].(string)]
		items := make([]func(...any) error, 0, len(ids))
		for _, id := range ids {
			v := id
			items = append(items, func(dest ...any) error {
				*(dest[0].(*string)) = v
				return nil
			})
		}
		return &sRows{items: items}, nil
	case "ListServerGroups":
		items := make([]func(...any) error, 0, len(m.groups))
		for _, g := range m.groups {
			grp := g
			items = append(items, func(dest ...any) error {
				*(dest[0].(*string)) = grp.ID
				*(dest[1].(*string)) = grp.Name
				return nil
			})
		}
		return &sRows{items: items}, nil
	}
	return &sRows{}, nil
}

type fakeNodeCtrl struct {
	mu       sync.Mutex
	cmds     []string
	failCmd  bool
	snapRes  *nodes.Result
	snapHits int
}

func (f *fakeNodeCtrl) IsNodeConnected(string) bool { return true }
func (f *fakeNodeCtrl) SendConsoleCommand(_ context.Context, _, serverID, command string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failCmd {
		return false
	}
	f.cmds = append(f.cmds, serverID+":"+command)
	return true
}
func (f *fakeNodeCtrl) RequestNodeControl(_ context.Context, _ string, _ controls.Builder, _ time.Duration, _ bool) *nodes.Result {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snapHits++
	return f.snapRes
}

type fakeLifecycle struct {
	restarted []string
	fail      bool
}

func (f *fakeLifecycle) PerformAction(_ context.Context, srv db.Server, _ servers.LifecycleAction) (string, types.ServerStatus, *common.ServiceError) {
	if f.fail {
		return "", types.ServerStatus_SERVER_STATUS_UNSPECIFIED, common.Err("daemon failed", "ACTION_FAILED")
	}
	f.restarted = append(f.restarted, srv.ID)
	return "ok", types.ServerStatus_SERVER_STATUS_RESTARTING, nil
}

type fakeRollouter struct {
	gradual []string
	full    []string
	err     *common.ServiceError
}

func (f *fakeRollouter) StartGradualRollout(_ context.Context, gid string) (groupssvc.RolloutStartResult, *common.ServiceError) {
	f.gradual = append(f.gradual, gid)
	return groupssvc.RolloutStartResult{}, f.err
}
func (f *fakeRollouter) StartFullRollout(_ context.Context, gid, _ string) (groupssvc.RolloutStartResult, *common.ServiceError) {
	f.full = append(f.full, gid)
	return groupssvc.RolloutStartResult{}, f.err
}

type fakeAero struct {
	transferred int
	noOwnGroup  bool
	lists       int
	targets     []string
	stayed      bool
	moved       map[string]bool
}

func (f *fakeAero) ListAeroPlayers(_ context.Context, serverID string) ([]aerosvc.AeroPlayerEntry, *common.ServiceError) {
	f.lists++
	if f.moved[serverID] {
		return nil, nil
	}
	return []aerosvc.AeroPlayerEntry{{UUID: "uuid-1", Name: "Steve"}}, nil
}
func (f *fakeAero) TransferAeroPlayer(_ context.Context, in aerosvc.AeroTransferPlayerInput) (aerosvc.TransferAeroPlayerResult, *common.ServiceError) {
	f.targets = append(f.targets, in.GroupID)
	if !in.LeaveServer {
		f.stayed = true
	}
	if f.noOwnGroup && in.GroupID != "grp_lobby" {
		return aerosvc.TransferAeroPlayerResult{}, common.Err("no joinable member", "NO_CAPACITY")
	}
	f.transferred++
	if f.moved == nil {
		f.moved = map[string]bool{}
	}
	f.moved[in.ServerID] = true
	return aerosvc.TransferAeroPlayerResult{}, nil
}
func (f *fakeAero) FindJoinableLobbyGroupForOwner(context.Context, string, string) (*aerosvc.LobbyTarget, error) {
	return &aerosvc.LobbyTarget{GroupID: "grp_lobby"}, nil
}
func (f *fakeAero) PushFleetNotify(context.Context, servers.FleetNotifyEvent) {}

type fakePlugins struct {
	checked []string
	err     *common.ServiceError
}

func (f *fakePlugins) PrefetchPackage(_ context.Context, pkgID string, _ func(int, string)) ([]plugins.PrefetchResultRow, *common.ServiceError) {
	f.checked = append(f.checked, pkgID)
	if f.err != nil {
		return nil, f.err
	}
	return []plugins.PrefetchResultRow{{Software: "PAPER", Success: true}}, nil
}

type fakeAlerts struct {
	mu     sync.Mutex
	events []notifications.Event
}

func (f *fakeAlerts) Emit(_ context.Context, ev notifications.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, ev)
}

func TestSchedulesCRUDAndAllActions(t *testing.T) {
	applog.InitTest()
	mdb := newMockSchedDB()
	gid := "grp_1"
	owner := "usr_1"
	srv1 := db.Server{ID: "srv_1", Name: "lobby-1", NodeID: "node_1", GroupID: &gid, OwnerID: &owner, CurrentPlayers: 3}
	mdb.servers = []db.Server{srv1}
	mdb.tagSrvs["tag_1"] = []db.Server{srv1}
	mdb.tagGrps["tag_1"] = []string{gid}
	mdb.groups = []db.ListServerGroupsRow{{ID: gid, Name: "Lobby"}}

	nodeCtrl := &fakeNodeCtrl{snapRes: &nodes.Result{Success: true, Data: json.RawMessage(`{"id":"snap_1","size":1024}`)}}
	lc := &fakeLifecycle{}
	roll := &fakeRollouter{}
	aero := &fakeAero{}
	plugs := &fakePlugins{}
	alerts := &fakeAlerts{}

	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	svc := NewService(Deps{
		Queries:   db.New(mdb),
		Nodes:     nodeCtrl,
		Lifecycle: lc,
		Groups:    roll,
		Aero:      aero,
		Plugins:   plugs,
		Alerts:    alerts,
		Now:       func() time.Time { return now },
		Sleep:     func(context.Context, time.Duration) error { return nil },
	})
	ctx := context.Background()

	// Validation checks.
	if _, err := svc.Create(ctx, CreateInput{Name: "", CronExpr: "* * * * *", TargetType: "fleet", Action: "plugin_update_check"}); err == nil {
		t.Fatal("expected name error")
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "x", CronExpr: "* * * * *", TargetType: "server", Action: "console_command", Payload: map[string]any{"command": "save-all"}}); err == nil {
		t.Fatal("expected missing targetId error")
	}
	srvID := "srv_1"
	if _, err := svc.Create(ctx, CreateInput{Name: "x", CronExpr: "* * * * *", TargetType: "server", TargetID: &srvID, Action: "template_rollout"}); err == nil {
		t.Fatal("expected template_rollout on server error")
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "x", CronExpr: "* * * * *", TargetType: "server", TargetID: &srvID, Action: "console_command"}); err == nil {
		t.Fatal("expected missing command error")
	}

	// 1. graceful_restart with countdown + evacuation
	t1, svcErr := svc.Create(ctx, CreateInput{
		Name:       "Daily Lobby Restart",
		CronExpr:   "0 4 * * *",
		Timezone:   "UTC",
		TargetType: "server",
		TargetID:   &srvID,
		Action:     "graceful_restart",
		Payload:    map[string]any{"countdownSeconds": 10, "evacuatePlayers": true},
	})
	if svcErr != nil || t1.NextRunAt == nil {
		t.Fatalf("Create graceful_restart = (%+v, %+v)", t1, svcErr)
	}
	r1, svcErr := svc.RunNow(ctx, t1.ID, "manual:admin")
	if svcErr != nil || r1.Status != "succeeded" || len(lc.restarted) != 1 || aero.transferred != 1 {
		t.Fatalf("graceful_restart run = (%+v, %+v) restarted=%v transferred=%d", r1, svcErr, lc.restarted, aero.transferred)
	}

	// 2. console_command on tag
	tagID := "tag_1"
	t2, svcErr := svc.Create(ctx, CreateInput{
		Name:       "Save All",
		CronExpr:   "*/30 * * * *",
		TargetType: "tag",
		TargetID:   &tagID,
		Action:     "console_command",
		Payload:    map[string]any{"command": "save-all"},
	})
	if svcErr != nil {
		t.Fatalf("Create console_command: %+v", svcErr)
	}
	r2, svcErr := svc.RunNow(ctx, t2.ID, "manual")
	if svcErr != nil || r2.Status != "succeeded" {
		t.Fatalf("console_command run = (%+v, %+v)", r2, svcErr)
	}

	// 3. snapshot on group
	t3, svcErr := svc.Create(ctx, CreateInput{
		Name:       "Group Snapshot",
		CronExpr:   "@daily",
		TargetType: "group",
		TargetID:   &gid,
		Action:     "snapshot",
	})
	if svcErr != nil {
		t.Fatalf("Create snapshot: %+v", svcErr)
	}
	r3, svcErr := svc.RunNow(ctx, t3.ID, "manual")
	if svcErr != nil || r3.Status != "succeeded" || nodeCtrl.snapHits != 1 {
		t.Fatalf("snapshot run = (%+v, %+v) hits=%d", r3, svcErr, nodeCtrl.snapHits)
	}

	// 4. template_rollout on fleet
	t4, svcErr := svc.Create(ctx, CreateInput{
		Name:       "Fleet Rollout",
		CronExpr:   "@weekly",
		TargetType: "fleet",
		Action:     "template_rollout",
		Payload:    map[string]any{"mode": "gradual"},
	})
	if svcErr != nil {
		t.Fatalf("Create template_rollout: %+v", svcErr)
	}
	r4, svcErr := svc.RunNow(ctx, t4.ID, "manual")
	if svcErr != nil || r4.Status != "succeeded" || len(roll.gradual) != 1 {
		t.Fatalf("template_rollout run = (%+v, %+v) gradual=%v", r4, svcErr, roll.gradual)
	}

	// 5. plugin_update_check + failure alert verification
	plugs.err = common.Err("github rate limited", "RATE_LIMITED")
	t5, svcErr := svc.Create(ctx, CreateInput{
		Name:       "Plugin Check",
		CronExpr:   "@hourly",
		TargetType: "fleet",
		Action:     "plugin_update_check",
		Payload:    map[string]any{"packageIds": []any{"aero"}},
	})
	if svcErr != nil {
		t.Fatalf("Create plugin_update_check: %+v", svcErr)
	}
	r5, svcErr := svc.RunNow(ctx, t5.ID, "manual")
	if svcErr != nil || r5.Status != "failed" || r5.TargetsFailed != 1 {
		t.Fatalf("plugin_update_check run = (%+v, %+v)", r5, svcErr)
	}
	if len(alerts.events) != 1 || alerts.events[0].Type != notifications.EventScheduleFailed {
		t.Fatalf("expected schedule.failed alert, got %+v", alerts.events)
	}

	// Tick claims due tasks and advances next_run_at.
	plugs.err = nil
	past := now.Add(-time.Minute)
	mdb.mu.Lock()
	task5 := mdb.tasks[t5.ID]
	task5.NextRunAt = &past
	mdb.tasks[t5.ID] = task5
	mdb.mu.Unlock()

	svc.Tick(ctx)
	runs, svcErr := svc.ListRuns(ctx, t5.ID, 25)
	if svcErr != nil || len(runs) != 2 {
		t.Fatalf("ListRuns = (%d, %+v)", len(runs), svcErr)
	}
	if !mdb.tasks[t5.ID].NextRunAt.After(now) {
		t.Fatalf("expected next_run_at advanced past %v, got %v", now, mdb.tasks[t5.ID].NextRunAt)
	}

	// Update + Delete
	newName := "Plugin Check Renamed"
	disabled := false
	updated, svcErr := svc.Update(ctx, t5.ID, UpdateInput{Name: &newName, Enabled: &disabled})
	if svcErr != nil || updated.Name != newName || updated.Enabled || updated.NextRunAt != nil {
		t.Fatalf("Update = (%+v, %+v)", updated, svcErr)
	}
	all, err := svc.List(ctx)
	if err != nil || len(all) != 5 {
		t.Fatalf("List = (%d, %v)", len(all), err)
	}
	if err := svc.Delete(ctx, t5.ID); err != nil {
		t.Fatalf("Delete: %+v", err)
	}
	if _, err := svc.Get(ctx, t5.ID); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND after delete, got %+v", err)
	}

	// Silence unused error import guard check.
	_ = errors.New
}

type fakeTx struct {
	pgx.Tx
	mdb        *mockSchedDB
	committed  bool
	rolledBack bool
}

func (t *fakeTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return t.mdb.Exec(ctx, sql, args...)
}
func (t *fakeTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return t.mdb.Query(ctx, sql, args...)
}
func (t *fakeTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return t.mdb.QueryRow(ctx, sql, args...)
}
func (t *fakeTx) Commit(context.Context) error   { t.committed = true; return nil }
func (t *fakeTx) Rollback(context.Context) error { t.rolledBack = true; return nil }

type fakePool struct {
	mdb  *mockSchedDB
	tx   *fakeTx
	fail bool
}

func (p *fakePool) Begin(context.Context) (pgx.Tx, error) {
	if p.fail {
		return nil, errors.New("tx begin failed")
	}
	p.tx = &fakeTx{mdb: p.mdb}
	return p.tx, nil
}

func TestSchedulesTxClaimingAndFailurePaths(t *testing.T) {
	applog.InitTest()
	mdb := newMockSchedDB()
	gid := "grp_1"
	srv1 := db.Server{ID: "srv_1", Name: "s1", NodeID: "n1", GroupID: &gid, CurrentPlayers: 2}
	mdb.servers = []db.Server{srv1}
	mdb.tagGrps["tag_1"] = []string{gid}
	mdb.groups = []db.ListServerGroupsRow{{ID: gid, Name: "G1"}}

	pool := &fakePool{mdb: mdb}
	nodeCtrl := &fakeNodeCtrl{failCmd: true, snapRes: &nodes.Result{Success: false, Error: "disk full"}}
	lc := &fakeLifecycle{fail: true}
	roll := &fakeRollouter{err: common.Err("already up to date", "NO_DRIFT")}
	alerts := &fakeAlerts{}
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)

	svc := NewService(Deps{
		Queries:   db.New(mdb),
		Pool:      pool,
		Nodes:     nodeCtrl,
		Lifecycle: lc,
		Groups:    roll,
		Alerts:    alerts,
		Now:       func() time.Time { return now },
		Sleep:     func(context.Context, time.Duration) error { return nil },
	})
	ctx := context.Background()

	// Create due task and verify FOR UPDATE SKIP LOCKED transaction commits.
	tFull, svcErr := svc.Create(ctx, CreateInput{
		Name: "Tag Rollout", CronExpr: "@hourly", TargetType: "tag", TargetID: ptr("tag_1"),
		Action: "template_rollout", Payload: map[string]any{"mode": "full"},
	})
	if svcErr != nil {
		t.Fatalf("Create tag rollout: %+v", svcErr)
	}
	past := now.Add(-time.Minute)
	taskRow := mdb.tasks[tFull.ID]
	taskRow.NextRunAt = &past
	mdb.tasks[tFull.ID] = taskRow

	svc.Tick(ctx)
	if pool.tx == nil || !pool.tx.committed {
		t.Fatal("expected claim transaction to commit")
	}
	if len(roll.full) != 1 {
		t.Fatalf("expected full rollout called, got %v", roll.full)
	}

	// Failure paths: console_command fail, snapshot fail, graceful_restart fail, rollout error.
	tCmd, _ := svc.Create(ctx, CreateInput{
		Name: "Cmd Fail", CronExpr: "@daily", TargetType: "fleet", Action: "console_command",
		Payload: map[string]any{"command": "say hi"},
	})
	if run, _ := svc.RunNow(ctx, tCmd.ID, "manual"); run.Status != "failed" {
		t.Fatalf("expected failed console command, got %+v", run)
	}

	tSnap, _ := svc.Create(ctx, CreateInput{
		Name: "Snap Fail", CronExpr: "@daily", TargetType: "server", TargetID: ptr("srv_1"), Action: "snapshot",
	})
	if run, _ := svc.RunNow(ctx, tSnap.ID, "manual"); run.Status != "failed" {
		t.Fatalf("expected failed snapshot, got %+v", run)
	}

	tRestart, _ := svc.Create(ctx, CreateInput{
		Name: "Restart Fail", CronExpr: "@daily", TargetType: "server", TargetID: ptr("srv_1"), Action: "graceful_restart",
	})
	if run, _ := svc.RunNow(ctx, tRestart.ID, "manual"); run.Status != "failed" {
		t.Fatalf("expected failed restart, got %+v", run)
	}

	// Update validation errors + NOT_FOUND.
	if _, err := svc.Update(ctx, "missing", UpdateInput{}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", err)
	}
	if _, err := svc.Update(ctx, tRestart.ID, UpdateInput{Name: ptr("")}); err == nil {
		t.Fatal("expected name error")
	}
	if _, err := svc.Update(ctx, tRestart.ID, UpdateInput{Timezone: ptr("Invalid/Zone")}); err == nil {
		t.Fatal("expected timezone error")
	}
	if _, err := svc.Update(ctx, tRestart.ID, UpdateInput{TargetType: ptr("bogus")}); err == nil {
		t.Fatal("expected targetType error")
	}
	if _, err := svc.Update(ctx, tRestart.ID, UpdateInput{Action: ptr("bogus")}); err == nil {
		t.Fatal("expected action error")
	}
	if _, err := svc.Update(ctx, tRestart.ID, UpdateInput{Action: ptr("template_rollout")}); err == nil {
		t.Fatal("expected template_rollout on server error")
	}
	if _, err := svc.Update(ctx, tRestart.ID, UpdateInput{HasTarget: true, TargetID: nil}); err == nil {
		t.Fatal("expected missing targetId error")
	}
	if _, err := svc.Update(ctx, tRestart.ID, UpdateInput{CronExpr: ptr("bad cron")}); err == nil {
		t.Fatal("expected invalid cron error")
	}
	if _, err := svc.ListRuns(ctx, "missing", 10); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND on ListRuns, got %+v", err)
	}
	if _, err := svc.RunNow(ctx, "missing", "manual"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND on RunNow, got %+v", err)
	}
	if err := svc.Delete(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND on Delete, got %+v", err)
	}

	// Pool Begin error handled gracefully in Tick.
	pool.fail = true
	svc.Tick(ctx)

	// StartLoop cancels cleanly.
	lCtx, cancel := context.WithCancel(ctx)
	cancel()
	svc.StartLoop(lCtx)

	// Cover helper & fallback edge cases for >=90% coverage.
	if err := contextSleep(ctx, 0); err != nil {
		t.Fatalf("contextSleep(0): %v", err)
	}
	if err := contextSleep(ctx, time.Millisecond); err != nil {
		t.Fatalf("contextSleep(1ms): %v", err)
	}
	cCtx, cCancel := context.WithCancel(ctx)
	cCancel()
	if err := contextSleep(cCtx, time.Second); err == nil {
		t.Fatal("expected cancelled contextSleep error")
	}
	if got := sanitizeLogField("a\rb\nc"); got != "abc" {
		t.Fatalf("sanitizeLogField = %q", got)
	}
	if v, ok := asInt(int32(5)); !ok || v != 5 {
		t.Fatalf("asInt(int32) = (%d,%v)", v, ok)
	}
	if v, ok := asInt(int64(6)); !ok || v != 6 {
		t.Fatalf("asInt(int64) = (%d,%v)", v, ok)
	}
	if v, ok := asInt(float64(7)); !ok || v != 7 {
		t.Fatalf("asInt(float64) = (%d,%v)", v, ok)
	}
	if _, ok := asInt("nope"); ok {
		t.Fatal("asInt(string) should fail")
	}
	if !boolOrDefault(map[string]any{"x": true}, "x", false) || boolOrDefault(nil, "x", false) {
		t.Fatal("boolOrDefault unexpected")
	}

	// Get happy path + ListRuns clamping.
	if got, err := svc.Get(ctx, tRestart.ID); err != nil || got.ID != tRestart.ID {
		t.Fatalf("Get = (%+v, %+v)", got, err)
	}
	if _, err := svc.ListRuns(ctx, tRestart.ID, 0); err != nil {
		t.Fatalf("ListRuns(0): %+v", err)
	}
	if _, err := svc.ListRuns(ctx, tRestart.ID, 999); err != nil {
		t.Fatalf("ListRuns(999): %+v", err)
	}

	// Nil-dependency & unsupported action/target branches.
	svcBare := NewService(Deps{Queries: db.New(mdb), Alerts: alerts})
	if res := svcBare.executeTask(ctx, db.ScheduledTask{ID: "x", Name: "x", TargetType: "fleet", Action: "unknown_action"}, "manual"); res.Status != "failed" {
		t.Fatalf("expected failed unknown_action, got %+v", res)
	}
	if res := svcBare.executeTask(ctx, db.ScheduledTask{ID: "x", Name: "x", TargetType: "fleet", Action: "console_command", PayloadJson: []byte(`{"command":"say 1"}`)}, "manual"); res.Status != "failed" {
		t.Fatalf("expected failed nil nodes console_command, got %+v", res)
	}
	if res := svcBare.executeTask(ctx, db.ScheduledTask{ID: "x", Name: "x", TargetType: "fleet", Action: "snapshot"}, "manual"); res.Status != "failed" {
		t.Fatalf("expected failed nil nodes snapshot, got %+v", res)
	}
	if res := svcBare.executeTask(ctx, db.ScheduledTask{ID: "x", Name: "x", TargetType: "fleet", Action: "template_rollout"}, "manual"); res.Status != "failed" {
		t.Fatalf("expected failed nil groups rollout, got %+v", res)
	}
	if res := svcBare.executeTask(ctx, db.ScheduledTask{ID: "x", Name: "x", TargetType: "fleet", Action: "plugin_update_check"}, "manual"); res.Status != "failed" {
		t.Fatalf("expected failed nil plugins check, got %+v", res)
	}
	if res := svcBare.executeTask(ctx, db.ScheduledTask{ID: "x", Name: "x", TargetType: "fleet", Action: "graceful_restart"}, "manual"); res.Status != "failed" {
		t.Fatalf("expected failed nil lifecycle restart, got %+v", res)
	}

	// Offsite snapshot upload failure emits backup.offsite_failed alert.
	srvOffsite := db.Server{
		ID: "srv_off", Name: "off-1", NodeID: "n1",
		SnapshotOffsiteEnabled: true, SnapshotOffsiteTarget: ptr("s3"),
		SnapshotOffsiteConfig: []byte(`{"bucket":"b","endpoint":"https://s3.example.com"}`),
	}
	svcOff := NewService(Deps{
		Queries:         db.New(mdb),
		OffsiteUploader: servers.FailClosedOffsiteUploader{},
		Alerts:          alerts,
		Aero:            &fakeAero{},
	})
	svcOff.recordSnapshotMetadata(ctx, srvOffsite, json.RawMessage(`{"id":"snap_fail","size":123,"path":"/tmp/a.tar.gz","serverName":"off-1","compressed":true}`))
	// Lobby evacuation fallback when server has no GroupID.
	ownerID := "usr_1"
	svcOff.evacuateServerPlayers(ctx, db.Server{ID: "srv_solo", OwnerID: &ownerID}, "", false)
	// The own group comes first, the lobby takes over when no other member can.
	ownGroup := "grp_game"
	for _, tc := range []struct {
		noOwnGroup bool
		explicit   string
		lobbyFirst bool
		want       []string
	}{
		{false, "", false, []string{"grp_game"}},
		{true, "", false, []string{"grp_game", "grp_lobby"}},
		{true, "grp_other", false, []string{"grp_other"}},
		{false, "", true, []string{"grp_lobby"}},
	} {
		fake := &fakeAero{noOwnGroup: tc.noOwnGroup}
		svcOff.aero = fake
		svcOff.evacuateServerPlayers(ctx, db.Server{ID: "srv_game", GroupID: &ownGroup, OwnerID: &ownerID}, tc.explicit, tc.lobbyFirst)
		if fake.transferred > 0 && fake.lists < 2 {
			t.Fatal("the restart must wait until the players have left")
		}
		if !slices.Equal(fake.targets, tc.want) || fake.stayed {
			t.Fatalf("evacuation of a group server: targets=%v stayed=%v, want %v", fake.targets, fake.stayed, tc.want)
		}
	}

	// Cron parser & Next edge cases.
	var nilCron *CronSchedule
	if _, err := nilCron.Next(now, time.UTC); err == nil {
		t.Fatal("expected error for nil CronSchedule.Next")
	}
	// Impossible date (Feb 31) hits 5-year limit cleanly.
	feb31, err := ParseCron("0 0 31 2 *")
	if err != nil {
		t.Fatalf("ParseCron feb31: %v", err)
	}
	if _, err := feb31.Next(now, nil); err == nil {
		t.Fatal("expected error for Feb 31 schedule")
	}
	for _, bad := range []string{"1/2/3 * * * *", "1-2-3 * * * *", "abc * * * *", "1-abc * * * *", "*/abc * * * *"} {
		if _, err := ParseCron(bad); err == nil {
			t.Errorf("expected parse error for %q", bad)
		}
	}

	// Action payload validation edge cases.
	if err := validateActionPayload(ActionTemplateRollout, map[string]any{"mode": "invalid"}); err == nil {
		t.Fatal("expected invalid rollout mode error")
	}
	if err := validateActionPayload(ActionGracefulRestart, map[string]any{"countdownSeconds": -1}); err == nil {
		t.Fatal("expected negative countdownSeconds error")
	}

	// Target resolution error cases.
	if _, err := svc.resolveTargetServers(ctx, "server", nil); err == nil {
		t.Fatal("expected missing server target error")
	}
	if _, err := svc.resolveTargetServers(ctx, "group", nil); err == nil {
		t.Fatal("expected missing group target error")
	}
	if _, err := svc.resolveTargetServers(ctx, "tag", nil); err == nil {
		t.Fatal("expected missing tag target error")
	}
	if _, err := svc.resolveTargetServers(ctx, "bogus", nil); err == nil {
		t.Fatal("expected unsupported target error")
	}
	if _, err := svc.resolveTargetGroupIDs(ctx, "group", nil); err == nil {
		t.Fatal("expected missing group target error")
	}
	if _, err := svc.resolveTargetGroupIDs(ctx, "tag", nil); err == nil {
		t.Fatal("expected missing tag target error")
	}
	if _, err := svc.resolveTargetGroupIDs(ctx, "server", ptr("s1")); err == nil {
		t.Fatal("expected server target error for groups")
	}
	if ids, err := svc.resolveTargetGroupIDs(ctx, "group", ptr("g1")); err != nil || len(ids) != 1 {
		t.Fatalf("resolveTargetGroupIDs(group) = (%v, %v)", ids, err)
	}

	// Empty targets & additional execution branches.
	emptyDB := newMockSchedDB()
	svcEmpty := NewService(Deps{
		Queries:   db.New(emptyDB),
		Nodes:     &fakeNodeCtrl{snapRes: nil},
		Lifecycle: &fakeLifecycle{},
		Groups:    &fakeRollouter{err: common.Err("rollout boom", "ROLLOUT_IN_PROGRESS")},
		Plugins:   &fakePlugins{},
		Now:       func() time.Time { return now },
		Sleep:     func(context.Context, time.Duration) error { return context.Canceled },
	})
	if res := svcEmpty.runGracefulRestart(ctx, db.ScheduledTask{TargetType: "fleet"}, nil); res.total != 0 {
		t.Fatalf("expected 0 targets restart, got %+v", res)
	}
	if res := svcEmpty.runConsoleCommand(ctx, db.ScheduledTask{TargetType: "fleet"}, map[string]any{"command": "save-all"}); res.total != 0 {
		t.Fatalf("expected 0 targets cmd, got %+v", res)
	}
	if res := svcEmpty.runConsoleCommand(ctx, db.ScheduledTask{TargetType: "fleet"}, map[string]any{}); res.failed != 1 {
		t.Fatalf("expected missing cmd failure, got %+v", res)
	}
	if res := svcEmpty.runSnapshot(ctx, db.ScheduledTask{TargetType: "fleet"}, nil); res.total != 0 {
		t.Fatalf("expected 0 targets snapshot, got %+v", res)
	}
	if res := svcEmpty.runTemplateRollout(ctx, db.ScheduledTask{TargetType: "fleet"}, nil); res.total != 0 {
		t.Fatalf("expected 0 targets rollout, got %+v", res)
	}
	// Default plugin_update_check checks aero + signs.
	if res := svcEmpty.runPluginUpdateCheck(ctx, nil); res.succeeded != 2 {
		t.Fatalf("expected 2 default plugins checked, got %+v", res)
	}
	// Rollout non-NO_DRIFT error + snapshot nil result + cancelled countdown.
	emptyDB.servers = []db.Server{srv1}
	emptyDB.groups = []db.ListServerGroupsRow{{ID: gid, Name: "G1"}}
	if res := svcEmpty.runTemplateRollout(ctx, db.ScheduledTask{TargetType: "fleet"}, nil); res.failed != 1 {
		t.Fatalf("expected failed rollout, got %+v", res)
	}
	if res := svcEmpty.runSnapshot(ctx, db.ScheduledTask{TargetType: "fleet"}, nil); res.failed != 1 {
		t.Fatalf("expected failed nil-res snapshot, got %+v", res)
	}
	if res := svcEmpty.runGracefulRestart(ctx, db.ScheduledTask{TargetType: "fleet"}, map[string]any{"countdownSeconds": 5}); res.failed != 1 {
		t.Fatalf("expected cancelled countdown failure, got %+v", res)
	}
}

func ptr(s string) *string { return &s }
