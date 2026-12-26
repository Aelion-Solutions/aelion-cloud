package aero

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// TestNotifyStatuses_MatchesTSSet locks the Go notifyStatuses map to TS's
// NOTIFY_STATUSES set (fleet-notify.ts) - an addition/removal here changes
// which server-status transitions the Aero plugin registry receives.
func TestNotifyStatuses_MatchesTSSet(t *testing.T) {
	want := []string{
		"starting", "running", "stopping", "stopped", "restarting", "draining",
		"crashed", "error", "provisioning", "removed",
	}
	if len(notifyStatuses) != len(want) {
		t.Fatalf("notifyStatuses has %d entries, want %d", len(notifyStatuses), len(want))
	}
	for _, status := range want {
		if !notifyStatuses[status] {
			t.Errorf("notifyStatuses missing %q", status)
		}
	}
	for _, unexpected := range []string{"unknown", "", "RUNNING", "queued"} {
		if notifyStatuses[unexpected] {
			t.Errorf("notifyStatuses unexpectedly contains %q", unexpected)
		}
	}
}

// TestStatusEnumToNotifyWire_LowercasesServerStatus ports
// statusEnumToNotifyWire's enum branch: the wire status handed to the Aero
// plugin registry must be the lowercase JSON form.
func TestStatusEnumToNotifyWire_LowercasesServerStatus(t *testing.T) {
	cases := map[types.ServerStatus]string{
		types.ServerStatus_SERVER_STATUS_RUNNING:      "running",
		types.ServerStatus_SERVER_STATUS_STARTING:     "starting",
		types.ServerStatus_SERVER_STATUS_STOPPED:      "stopped",
		types.ServerStatus_SERVER_STATUS_STOPPING:     "stopping",
		types.ServerStatus_SERVER_STATUS_RESTARTING:   "restarting",
		types.ServerStatus_SERVER_STATUS_CRASHED:      "crashed",
		types.ServerStatus_SERVER_STATUS_ERROR:        "error",
		types.ServerStatus_SERVER_STATUS_PROVISIONING: "provisioning",
	}
	for status, want := range cases {
		if got := StatusEnumToNotifyWire(status); got != want {
			t.Errorf("StatusEnumToNotifyWire(%v) = %q, want %q", status, got, want)
		}
		if !notifyStatuses[want] {
			t.Errorf("wire status %q for %v is not in notifyStatuses", want, status)
		}
	}
}

func TestDetachContextDetachesCancelAndBoundsTimeout(t *testing.T) {
	parent, parentCancel := context.WithCancel(context.Background())
	detached, cancel := detachContext(parent)
	defer cancel()

	// Cancelling the request context must NOT cancel the detached dispatch context.
	parentCancel()
	if detached.Err() != nil {
		t.Fatalf("expected detached context alive after parent cancel, got %v", detached.Err())
	}
	deadline, ok := detached.Deadline()
	if !ok {
		t.Fatal("expected bounded deadline on detached context")
	}
	if rem := time.Until(deadline); rem <= 0 || rem > fleetNotifyTimeout+time.Second {
		t.Fatalf("unexpected deadline remaining: %v", rem)
	}

	// Nil context is handled safely.
	nilDetached, nilCancel := detachContext(context.TODO())
	defer nilCancel()
	if _, ok := nilDetached.Deadline(); !ok {
		t.Fatal("expected deadline on detached TODO context")
	}
}

type fleetNotifyStubRows struct {
	items []db.ListRunningProxiesByOwnerRow
	idx   int
}

func (r *fleetNotifyStubRows) Close()                                       {}
func (r *fleetNotifyStubRows) Err() error                                   { return nil }
func (r *fleetNotifyStubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fleetNotifyStubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fleetNotifyStubRows) Values() ([]any, error)                       { return nil, nil }
func (r *fleetNotifyStubRows) RawValues() [][]byte                          { return nil }
func (r *fleetNotifyStubRows) Conn() *pgx.Conn                              { return nil }
func (r *fleetNotifyStubRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *fleetNotifyStubRows) Scan(dest ...any) error {
	item := r.items[r.idx-1]
	*dest[0].(*string) = item.ID
	*dest[1].(*string) = item.NodeID
	*dest[2].(*db.ServerSoftware) = item.Software
	return nil
}

type fleetNotifyStubDB struct {
	proxies []db.ListRunningProxiesByOwnerRow
}

func (d *fleetNotifyStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (d *fleetNotifyStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ListRunningProxiesByOwner") {
		return &fleetNotifyStubRows{items: d.proxies}, nil
	}
	return &fleetNotifyStubRows{}, nil
}

func (d *fleetNotifyStubDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return fnEmptyRow{}
}

type fnEmptyRow struct{}

func (fnEmptyRow) Scan(...any) error { return pgx.ErrNoRows }

func TestPushFleetNotifyBoundsProxyFanoutAndConcurrency(t *testing.T) {
	applog.InitTest()
	proxies := make([]db.ListRunningProxiesByOwnerRow, 12)
	for i := range proxies {
		proxies[i] = db.ListRunningProxiesByOwnerRow{
			ID:       fmt.Sprintf("proxy-%d", i),
			NodeID:   "n1",
			Software: db.ServerSoftwareVELOCITY,
		}
	}
	stub := &fleetNotifyStubDB{proxies: proxies}
	q := db.New(stub)
	reg := sessionregistry.New()

	var active atomic.Int32
	var maxActive atomic.Int32
	var total atomic.Int32
	reg.Register("n1", func(ev *services.ControlEvent) error {
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		go func(cid string) {
			time.Sleep(15 * time.Millisecond)
			active.Add(-1)
			total.Add(1)
			reg.HandleDaemonEvent("n1", &services.DaemonEvent{
				Event: &services.DaemonEvent_ControlResponse{
					ControlResponse: &services.ControlResponse{CorrelationId: cid, Success: true},
				},
			})
		}(ev.GetCorrelationId())
		return nil
	}, func() {})

	mgr := nodes.NewManager(reg, q, nil, 0)
	svc := NewService(q, mgr, nil, nil, nil, nil)
	owner := "u1"

	svc.pushFleetNotifyAsync(context.Background(), servers.FleetNotifyEvent{
		ID:      "srv-1",
		Name:    "Lobby 1",
		Status:  "running",
		OwnerID: &owner,
	})

	if total.Load() != 12 {
		t.Fatalf("expected all 12 proxies notified, got %d", total.Load())
	}
	if peak := maxActive.Load(); peak > maxConcurrentProxyDispatches {
		t.Fatalf("peak concurrent proxy dispatches = %d, want <= %d", peak, maxConcurrentProxyDispatches)
	}

	// Verify PushFleetNotify drops cleanly without blocking when semaphore is saturated.
	for i := 0; i < cap(fleetNotifySem); i++ {
		fleetNotifySem <- struct{}{}
	}
	svc.PushFleetNotify(context.Background(), servers.FleetNotifyEvent{ID: "srv-drop", Status: "running", OwnerID: &owner})
	for i := 0; i < cap(fleetNotifySem); i++ {
		<-fleetNotifySem
	}

	// Nil receiver is a safe no-op.
	var nilSvc *Service
	nilSvc.PushFleetNotify(context.Background(), servers.FleetNotifyEvent{ID: "x", Status: "running"})
}
