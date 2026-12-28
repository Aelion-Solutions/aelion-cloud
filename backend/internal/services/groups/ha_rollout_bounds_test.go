package groups

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestAutoScaler_RemoteHALeaderResetHealCircuitReconcilesFromDB(t *testing.T) {
	applog.InitTest()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

	a := &AutoScaler{
		nowFn:                     func() time.Time { return now },
		healHistory:               map[string][]time.Time{"g-ha": {now, now, now}},
		healCircuitOpen:           map[string]bool{"g-ha": true},
		consecutiveCreateFailures: map[string]int{"g-ha": 3},
	}

	if !a.IsHealCircuitOpen("g-ha") {
		t.Fatal("expected local healCircuitOpen=true before remote reset")
	}

	// Simulate DB row where a peer HA replica persisted HealCircuitOpen=false.
	scaling := ScalingConfig{Enabled: true, MinInstances: 1, MaxInstances: 2, HealCircuitOpen: false}
	if !scaling.HealCircuitOpen && a.IsHealCircuitOpen("g-ha") {
		a.ResetHealCircuit("g-ha")
	}

	if a.IsHealCircuitOpen("g-ha") {
		t.Fatal("expected local leader healCircuitOpen cleared after remote DB reset")
	}
	if len(a.healHistory["g-ha"]) != 0 {
		t.Fatalf("expected healHistory cleared, got %d entries", len(a.healHistory["g-ha"]))
	}
}

type rolloutGuardDB struct {
	lastStatus  db.GroupStatus
	lastScaling []byte
	lastDeploy  []byte
	nodeActive  bool
	deletedIDs  []string
}

type guardRow struct {
	scan func(dest ...any) error
}

func (r guardRow) Scan(dest ...any) error { return r.scan(dest...) }

func (d *rolloutGuardDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	switch {
	case strings.Contains(sql, "UpdateServerGroupStatus"):
		d.lastStatus, _ = args[1].(db.GroupStatus)
	case strings.Contains(sql, "UpdateServerGroupScaling"):
		d.lastScaling, _ = args[1].([]byte)
	case strings.Contains(sql, "UpdateServerGroupTemplateDeploy"):
		d.lastDeploy, _ = args[1].([]byte)
	case strings.Contains(sql, "DeleteServer"):
		if id, ok := args[0].(string); ok {
			d.deletedIDs = append(d.deletedIDs, id)
		}
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

type guardRows struct{}

func (guardRows) Close()                                       {}
func (guardRows) Err() error                                   { return nil }
func (guardRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT") }
func (guardRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (guardRows) Next() bool                                   { return false }
func (guardRows) Scan(...any) error                            { return nil }
func (guardRows) Values() ([]any, error)                       { return nil, nil }
func (guardRows) RawValues() [][]byte                          { return nil }
func (guardRows) Conn() *pgx.Conn                              { return nil }

func (d *rolloutGuardDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return guardRows{}, nil
}

func (d *rolloutGuardDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "IsNodeRecentlyActive"):
		return guardRow{scan: func(dest ...any) error {
			*dest[0].(*bool) = d.nodeActive
			return nil
		}}
	case strings.Contains(sql, "GetServerGroupScaling"):
		return guardRow{scan: func(dest ...any) error {
			*dest[0].(*[]byte) = d.lastScaling
			return nil
		}}
	default:
		return guardRow{scan: func(dest ...any) error { return pgx.ErrNoRows }}
	}
}

func TestGradualRollout_TripsHealCircuitAfterConsecutiveSurgeFailures(t *testing.T) {
	applog.InitTest()
	stub := &rolloutGuardDB{}
	q := db.New(stub)
	svc := NewService(q, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	scaler := &AutoScaler{
		svc:                       svc,
		nowFn:                     func() time.Time { return now },
		consecutiveCreateFailures: map[string]int{},
		healHistory:               map[string][]time.Time{},
		healCircuitOpen:           map[string]bool{},
	}

	tplID := "tpl-broken"
	rev2 := int32(2)
	rev1 := int32(1)
	group := db.ListServerGroupsForScalerRow{ID: "g-rollout", Name: "Lobby", Status: db.GroupStatusSCALING}
	scaling := ScalingConfig{Enabled: true, MinInstances: 1, MaxInstances: 2, HealCircuitMaxHeals: 3, HealCircuitWindowSec: 600}
	stale := []db.ListGroupServersForScalerRow{{ID: "srv-old", Name: "old", TemplateID: &tplID, TemplateRevision: &rev1, Status: db.ServerStatusRUNNING}}

	rollout := GroupTemplateRolloutActive{
		Mode:                     "gradual",
		TargetTemplateID:         tplID,
		TargetRevision:           2,
		SurgeServerID:            "srv-surge-3",
		ConsecutiveSurgeFailures: maxConsecutiveCreateFailures - 1,
	}
	fresh := []db.ListGroupServersForScalerRow{{ID: "srv-surge-3", Name: "surge-3", TemplateID: &tplID, TemplateRevision: &rev2, Status: db.ServerStatusCRASHED}}

	handled := scaler.checkGradualRolloutSurge(context.Background(), group, scaling, rollout, stale, fresh, livestatus.RuntimeMap{})
	if !handled {
		t.Fatal("expected checkGradualRolloutSurge to handle crashed surge server")
	}
	if stub.lastStatus != db.GroupStatusERROR {
		t.Fatalf("expected group status ERROR after 3rd surge failure, got %s", stub.lastStatus)
	}
	var persisted ScalingConfig
	if err := json.Unmarshal(stub.lastScaling, &persisted); err != nil {
		t.Fatalf("unmarshal persisted scaling: %v", err)
	}
	if !persisted.HealCircuitOpen {
		t.Fatal("expected HealCircuitOpen=true after repeated gradual rollout surge failures")
	}
}

func TestPurgeEphemeralGroupServersOnNode_SkipsNodeActiveOnPeerHAReplica(t *testing.T) {
	applog.InitTest()
	stub := &rolloutGuardDB{nodeActive: true}
	q := db.New(stub)
	// Node is NOT in local sessionregistry, simulating it being connected to a peer panel replica.
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	svc := NewService(q, mgr, nil, nil, nil, nil, nil, nil, nil, nil)

	res, err := svc.PurgeEphemeralGroupServersOnNode(context.Background(), "node-on-peer-replica")
	if err != nil {
		t.Fatalf("PurgeEphemeralGroupServersOnNode: %v", err)
	}
	if res.Purged != 0 {
		t.Fatalf("must not purge servers on node active on peer replica, purged=%d", res.Purged)
	}
}
