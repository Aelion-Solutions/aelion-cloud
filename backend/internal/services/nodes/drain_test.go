package nodes

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type drainStubRow struct{ scan func(...any) error }

func (r drainStubRow) Scan(dest ...any) error { return r.scan(dest...) }

type drainStubRows struct {
	items []any
	idx   int
}

func (r *drainStubRows) Close()                                       {}
func (r *drainStubRows) Err() error                                   { return nil }
func (r *drainStubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *drainStubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *drainStubRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *drainStubRows) Scan(dest ...any) error {
	rv := reflect.ValueOf(r.items[r.idx-1])
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}
func (r *drainStubRows) Values() ([]any, error) { return nil, nil }
func (r *drainStubRows) RawValues() [][]byte    { return nil }
func (r *drainStubRows) Conn() *pgx.Conn        { return nil }

type drainStubDB struct {
	drain   *db.DrainOperation
	mu      sync.Mutex
	nodes   map[string]db.Node
	servers map[string]db.Server
}

func (d *drainStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "UpsertDrainOperation"):
		d.drain = &db.DrainOperation{TargetType: args[0].(string), TargetID: args[1].(string), Options: args[2].([]byte), RunID: args[3].(string)}
	case strings.Contains(sql, "DeleteDrainOperation"):
		d.drain = nil
	case strings.Contains(sql, "FinishDrainOperation"):
		if d.drain != nil && d.drain.RunID == args[2].(string) {
			d.drain = nil
		}
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *drainStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if strings.Contains(sql, "ListServers") {
		items := make([]any, 0, len(d.servers))
		onNode := func(s db.Server) bool {
			for _, arg := range args {
				if id, ok := arg.(*string); ok && id != nil {
					return s.NodeID == *id
				}
			}
			return true
		}
		for _, s := range d.servers {
			if onNode(s) {
				items = append(items, s)
			}
		}
		return &drainStubRows{items: items}, nil
	}
	return &drainStubRows{}, nil
}

func (d *drainStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	scanVal := func(v any) pgx.Row {
		return drainStubRow{scan: func(dest ...any) error {
			rv := reflect.ValueOf(v)
			for i := 0; i < rv.NumField() && i < len(dest); i++ {
				reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
			}
			return nil
		}}
	}
	switch {
	case strings.Contains(sql, "GetNodeByID"):
		id := args[0].(string)
		n, ok := d.nodes[id]
		if !ok {
			return drainStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return scanVal(n)
	case strings.Contains(sql, "UpdateNodeDrain"):
		id := args[0].(string)
		n, ok := d.nodes[id]
		if !ok {
			return drainStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		n.Status = args[1].(*db.PersistedNodeStatus)
		n.IsDraining = args[2].(bool)
		n.DrainStartedAt = args[3].(*time.Time)
		n.DrainReason = args[4].(*string)
		d.nodes[id] = n
		return scanVal(n)
	case strings.Contains(sql, "GetDrainOperation") && d.drain != nil:
		return scanVal(*d.drain)
	case strings.Contains(sql, "GetServerByID"):
		id := args[0].(string)
		s, ok := d.servers[id]
		if !ok {
			return drainStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return scanVal(s)
	default:
		return drainStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type fakeDrainEvacuator struct {
	mu        sync.Mutex
	stub      *drainStubDB
	notified  int
	surged    []string
	evacuated []string
	deleted   []string
	stopped   []string
	surgeErr  error
	stopErr   error
}

func (f *fakeDrainEvacuator) NotifyNodeServersDraining(_ context.Context, _ string, _ []db.Server) {
	f.mu.Lock()
	f.notified++
	f.mu.Unlock()
}

func (f *fakeDrainEvacuator) SurgeReplacementForGroupServer(_ context.Context, srv db.Server) (string, error) {
	f.mu.Lock()
	f.surged = append(f.surged, srv.ID)
	err := f.surgeErr
	f.mu.Unlock()
	return "", err
}

func (f *fakeDrainEvacuator) EvacuatePlayers(_ context.Context, srv db.Server) int {
	f.mu.Lock()
	f.evacuated = append(f.evacuated, srv.ID)
	f.mu.Unlock()
	// Simulate players draining cleanly after transfer.
	f.stub.mu.Lock()
	online := int(f.stub.servers[srv.ID].CurrentPlayers)
	if s, ok := f.stub.servers[srv.ID]; ok {
		s.CurrentPlayers = 0
		f.stub.servers[srv.ID] = s
	}
	f.stub.mu.Unlock()
	return online
}

func (f *fakeDrainEvacuator) DeleteEvacuatedGroupServer(_ context.Context, srv db.Server) error {
	f.mu.Lock()
	f.deleted = append(f.deleted, srv.ID)
	f.mu.Unlock()
	f.stub.mu.Lock()
	delete(f.stub.servers, srv.ID)
	f.stub.mu.Unlock()
	return nil
}

func (f *fakeDrainEvacuator) StopStandaloneServer(_ context.Context, srv db.Server) error {
	f.mu.Lock()
	f.stopped = append(f.stopped, srv.ID)
	err := f.stopErr
	f.mu.Unlock()
	if err == nil {
		f.stub.mu.Lock()
		if s, ok := f.stub.servers[srv.ID]; ok {
			s.Status = db.ServerStatusSTOPPED
			f.stub.servers[srv.ID] = s
		}
		f.stub.mu.Unlock()
	}
	return err
}

func TestR4NodeCordonDrainEvacuationAndStatus(t *testing.T) {
	applog.InitTest()
	gid := "grp-1"
	stub := &drainStubDB{
		nodes: map[string]db.Node{
			"n1": {ID: "n1", Name: "Node-1"},
		},
		servers: map[string]db.Server{
			"srv-grp": {
				ID: "srv-grp", Name: "lobby-1", NodeID: "n1", GroupID: &gid,
				ManagementType: db.ServerManagementTypeGROUP,
				Status:         db.ServerStatusRUNNING, CurrentPlayers: 4,
			},
			"srv-solo": {
				ID: "srv-solo", Name: "survival-main", NodeID: "n1",
				ManagementType: db.ServerManagementTypeSTANDALONE,
				Status:         db.ServerStatusRUNNING, CurrentPlayers: 2,
			},
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	mgr := NewManager(sessionregistry.New(), q, events.Nop{}, 0)
	svc := NewService(st, mgr, nil, nil, &config.Config{}, events.Nop{}, nil)
	ctx := context.Background()

	// 1. Initially idle.
	stIdle, svcErr := svc.GetDrainStatus(ctx, "n1")
	if svcErr != nil || stIdle.Phase != DrainPhaseIdle || stIdle.RemainingServers != 2 || stIdle.RemainingPlayers != 6 {
		t.Fatalf("expected idle status, got %+v err=%+v", stIdle, svcErr)
	}
	if _, err := svc.GetDrainStatus(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", err)
	}

	// 2. Cordon sets is_draining=true without evacuating servers.
	cordonRes, svcErr := svc.Cordon(ctx, "n1", "kernel maintenance")
	if svcErr != nil || !cordonRes.IsDraining {
		t.Fatalf("Cordon failed: %+v err=%+v", cordonRes, svcErr)
	}
	stCordoned, svcErr := svc.GetDrainStatus(ctx, "n1")
	if svcErr != nil || stCordoned.Phase != DrainPhaseCordoned || stCordoned.RemainingServers != 2 {
		t.Fatalf("expected cordoned phase with 2 servers, got %+v err=%+v", stCordoned, svcErr)
	}

	// 3. Full Drain (StopStandalone=false): surges & evacuates GROUP server, deletes it, preserves STANDALONE and reports blocked!
	evac := &fakeDrainEvacuator{stub: stub}
	stBlocked, svcErr := svc.Drain(ctx, "n1", DrainOptions{
		Reason:              "OS upgrade",
		StopStandalone:      false,
		GraceTimeoutSeconds: 5,
		Sync:                true,
	}, evac)
	if svcErr != nil {
		t.Fatalf("Drain failed: %+v", svcErr)
	}
	if evac.notified < 1 || len(evac.surged) != 1 || evac.surged[0] != "srv-grp" || len(evac.deleted) != 1 || evac.deleted[0] != "srv-grp" {
		t.Fatalf("unexpected evacuation calls: notified=%d surged=%v deleted=%v", evac.notified, evac.surged, evac.deleted)
	}
	if len(evac.stopped) != 0 {
		t.Fatalf("standalone must not be stopped when StopStandalone=false, got %v", evac.stopped)
	}
	if stBlocked.Phase != DrainPhaseBlocked || stBlocked.RemainingServers != 1 || len(stBlocked.BlockingStandalone) != 1 || stBlocked.BlockingStandalone[0].ID != "srv-solo" {
		t.Fatalf("expected blocked status reporting srv-solo, got %+v", stBlocked)
	}

	// 4. Full Drain with StopStandalone=true: stops standalone server gracefully without deleting it!
	evac2 := &fakeDrainEvacuator{stub: stub, surgeErr: errors.New("unused")}
	stAfterStop, svcErr := svc.Drain(ctx, "n1", DrainOptions{
		Reason:              "OS upgrade",
		StopStandalone:      true,
		GraceTimeoutSeconds: 5,
		Sync:                true,
	}, evac2)
	if svcErr != nil {
		t.Fatalf("Drain stopStandalone failed: %+v", svcErr)
	}
	if len(evac2.stopped) != 1 || evac2.stopped[0] != "srv-solo" {
		t.Fatalf("expected srv-solo stopped, got %v", evac2.stopped)
	}
	if _, stillThere := stub.servers["srv-solo"]; !stillThere {
		t.Fatal("standalone server MUST NEVER be deleted by node drain")
	}
	if stAfterStop.Phase != DrainPhaseDrained || stAfterStop.RemainingServers != 0 || stAfterStop.StoppedServers != 1 || len(stAfterStop.BlockingStandalone) != 0 {
		t.Fatalf("expected a drained node with one stopped standalone server, got %+v", stAfterStop)
	}

	// 5. Once no servers remain, phase becomes drained; StopDrain returns to idle.
	delete(stub.servers, "srv-solo")
	stDrained, svcErr := svc.GetDrainStatus(ctx, "n1")
	if svcErr != nil || stDrained.Phase != DrainPhaseDrained || stDrained.RemainingServers != 0 {
		t.Fatalf("expected drained phase, got %+v err=%+v", stDrained, svcErr)
	}
	if _, err := svc.StopDrain(ctx, "n1"); err != nil {
		t.Fatalf("StopDrain: %+v", err)
	}
	stFinal, _ := svc.GetDrainStatus(ctx, "n1")
	if stFinal.Phase != DrainPhaseIdle || stFinal.IsDraining {
		t.Fatalf("expected idle after StopDrain, got %+v", stFinal)
	}
}

func TestDrainStatusRestrictHidesServersAndErrorDetails(t *testing.T) {
	st := &DrainStatus{
		RemainingServers:   2,
		BlockingStandalone: []BlockingStandaloneServer{{ID: "own"}, {ID: "other"}},
		Error:              "open /var/lib/aelion/servers/other/velocity.toml: permission denied",
	}
	st.Restrict(func(id string) bool { return id == "own" })
	if len(st.BlockingStandalone) != 1 || st.BlockingStandalone[0].ID != "own" || st.RemainingServers != 2 {
		t.Fatalf("unexpected status: %+v", st)
	}
	if st.Error == "" || strings.Contains(st.Error, "other") {
		t.Fatalf("error should be kept without details, got %q", st.Error)
	}

	st = &DrainStatus{}
	st.Restrict(func(string) bool { return false })
	if st.Error != "" || st.BlockingStandalone == nil {
		t.Fatalf("unexpected empty status: %+v", st)
	}
}
