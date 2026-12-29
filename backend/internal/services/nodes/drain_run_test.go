package nodes

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

// surgingEvacuator creates its replacements in the stub with a given status.
type surgingEvacuator struct {
	fakeDrainEvacuator
	replacementStatus db.ServerStatus
}

func (f *surgingEvacuator) SurgeReplacementForGroupServer(ctx context.Context, srv db.Server) (string, error) {
	if _, err := f.fakeDrainEvacuator.SurgeReplacementForGroupServer(ctx, srv); err != nil {
		return "", err
	}
	id := srv.ID + "-new"
	f.stub.mu.Lock()
	f.stub.servers[id] = db.Server{ID: id, Name: id, NodeID: "n2", Status: f.replacementStatus, ManagementType: db.ServerManagementTypeGROUP}
	f.stub.mu.Unlock()
	return id, nil
}

func (f *surgingEvacuator) count(list *[]string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(*list)
}

func newDrainFixture(t *testing.T, replacementStatus db.ServerStatus, members ...db.Server) (*Service, *surgingEvacuator) {
	t.Helper()
	applog.InitTest()
	stub := &drainStubDB{nodes: map[string]db.Node{"n1": {ID: "n1", Name: "Node-1"}}, servers: map[string]db.Server{}}
	gid := "grp-1"
	for _, m := range members {
		m.NodeID, m.GroupID, m.ManagementType = "n1", &gid, db.ServerManagementTypeGROUP
		stub.servers[m.ID] = m
	}
	q := db.New(stub)
	mgr := NewManager(sessionregistry.New(), q, events.Nop{}, 0)
	svc := NewService(&store.Store{Queries: q}, mgr, nil, nil, &config.Config{}, events.Nop{}, nil)
	svc.drainPoll, svc.drainRetry = 5*time.Millisecond, 5*time.Millisecond
	t.Cleanup(func() { svc.cancelActiveDrain("n1") })
	return svc, &surgingEvacuator{fakeDrainEvacuator: fakeDrainEvacuator{stub: stub}, replacementStatus: replacementStatus}
}

func (d *drainStubDB) setStatus(id string, status db.ServerStatus) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.servers[id]
	s.Status = status
	d.servers[id] = s
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting: %s", what)
}

func drainPhase(t *testing.T, svc *Service) *DrainStatus {
	t.Helper()
	st, err := svc.GetDrainStatus(context.Background(), "n1")
	if err != nil {
		t.Fatalf("GetDrainStatus: %+v", err)
	}
	return st
}

func TestNodeDrainKeepsServerUntilReplacementHasStarted(t *testing.T) {
	svc, evac := newDrainFixture(t, db.ServerStatusSTARTING, db.Server{ID: "a", Name: "a", Status: db.ServerStatusRUNNING})
	if _, err := svc.Drain(context.Background(), "n1", DrainOptions{GraceTimeoutSeconds: 1}, evac); err != nil {
		t.Fatalf("Drain: %+v", err)
	}
	eventually(t, "replacement", func() bool { return evac.count(&evac.surged) == 1 })
	time.Sleep(50 * time.Millisecond)
	if n := evac.count(&evac.deleted); n != 0 {
		t.Fatal("the server was removed before its replacement had started")
	}

	evac.stub.setStatus("a-new", db.ServerStatusRUNNING)
	eventually(t, "removal", func() bool { return evac.count(&evac.deleted) == 1 })
	if evac.count(&evac.evacuated) == 0 {
		t.Fatal("players who joined after the drain began must be asked to leave too")
	}
}

func TestNodeDrainWaitsForFreeNode(t *testing.T) {
	svc, evac := newDrainFixture(t, db.ServerStatusRUNNING, db.Server{ID: "a", Name: "lobby-1", Status: db.ServerStatusRUNNING})
	evac.surgeErr = NoReplacementNode(nil)
	if _, err := svc.Drain(context.Background(), "n1", DrainOptions{GraceTimeoutSeconds: 1}, evac); err != nil {
		t.Fatalf("Drain: %+v", err)
	}
	eventually(t, "blocked phase", func() bool { return drainPhase(t, svc).Phase == DrainPhaseBlocked })
	if msg := drainPhase(t, svc).Error; !strings.Contains(msg, "lobby-1") {
		t.Fatalf("expected the reason to name the server, got %q", msg)
	}
	eventually(t, "more attempts than for a failing start", func() bool { return evac.count(&evac.surged) > nodeDrainMaxAttempts })
	if evac.count(&evac.deleted) != 0 {
		t.Fatal("a running server must stay while it cannot be replaced")
	}

	evac.mu.Lock()
	evac.surgeErr = nil
	evac.mu.Unlock()
	eventually(t, "drained once a node is free", func() bool { return drainPhase(t, svc).Phase == DrainPhaseDrained })
}

func TestNodeDrainGivesUpWhenReplacementsKeepFailing(t *testing.T) {
	svc, evac := newDrainFixture(t, db.ServerStatusCRASHED, db.Server{ID: "a", Name: "a", Status: db.ServerStatusRUNNING})
	if _, err := svc.Drain(context.Background(), "n1", DrainOptions{GraceTimeoutSeconds: 1}, evac); err != nil {
		t.Fatalf("Drain: %+v", err)
	}
	eventually(t, "end of the drain", func() bool {
		svc.drainMu.Lock()
		run := svc.drains["n1"]
		svc.drainMu.Unlock()
		return !run.isRunning()
	})
	if evac.count(&evac.surged) != nodeDrainMaxAttempts {
		t.Fatalf("expected %d attempts, got %v", nodeDrainMaxAttempts, evac.surged)
	}
	if got := strings.Join(evac.deleted, ","); got != "a-new,a-new,a-new" {
		t.Fatalf("expected only the failed replacements to be removed, got %s", got)
	}
	if st := drainPhase(t, svc); st.Phase != DrainPhaseBlocked || !strings.Contains(st.Error, errReplacementLost.Error()) {
		t.Fatalf("expected a blocked drain with a reason, got %+v", st)
	}
}

func TestNodeDrainRemovesServersThatAreNotUp(t *testing.T) {
	svc, evac := newDrainFixture(t, db.ServerStatusSTARTING,
		db.Server{ID: "hung", Name: "hung", Status: db.ServerStatusSTARTING},
		db.Server{ID: "crashed", Name: "crashed", Status: db.ServerStatusCRASHED})
	if _, err := svc.Drain(context.Background(), "n1", DrainOptions{GraceTimeoutSeconds: 1}, evac); err != nil {
		t.Fatalf("Drain: %+v", err)
	}
	eventually(t, "both gone", func() bool { return evac.count(&evac.deleted) == 2 })
}

func TestCancelledNodeDrainRemovesItsReplacement(t *testing.T) {
	svc, evac := newDrainFixture(t, db.ServerStatusSTARTING, db.Server{ID: "a", Name: "a", Status: db.ServerStatusRUNNING})
	if _, err := svc.Drain(context.Background(), "n1", DrainOptions{GraceTimeoutSeconds: 1}, evac); err != nil {
		t.Fatalf("Drain: %+v", err)
	}
	eventually(t, "replacement", func() bool { return evac.count(&evac.surged) == 1 })
	if _, err := svc.StopDrain(context.Background(), "n1"); err != nil {
		t.Fatalf("StopDrain: %+v", err)
	}
	eventually(t, "cleanup", func() bool { return evac.count(&evac.deleted) == 1 })
	if evac.deleted[0] != "a-new" {
		t.Fatalf("expected only the replacement to be removed, got %v", evac.deleted)
	}
}

func TestNoReplacementNodeKeepsTheReason(t *testing.T) {
	err := NoReplacementNode(errors.New("db down"))
	if !errors.Is(err, errNoReplacementNode) || !strings.Contains(err.Error(), "db down") {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestDaemonUpdateStopsWhenGroupServersCannotMove(t *testing.T) {
	svc, evac := newDrainFixture(t, db.ServerStatusRUNNING, db.Server{ID: "a", Name: "a", Status: db.ServerStatusRUNNING, CurrentPlayers: 3})
	evac.surgeErr = NoReplacementNode(nil)
	updates := 0
	svc.manager.registry.Register("n1", func(*servicespb.ControlEvent) error {
		updates++
		return nil
	}, func() {})
	svc.manager.RegisterNode("n1")

	_, svcErr := svc.TriggerDaemonUpdate(context.Background(), "n1", TriggerNodeUpdateInput{DrainFirst: true}, evac)
	if svcErr == nil || svcErr.Code != "DRAIN_INCOMPLETE" {
		t.Fatalf("expected the update to be refused, got %+v", svcErr)
	}
	if updates != 0 || evac.count(&evac.deleted) != 0 {
		t.Fatalf("the node must be left alone, got %d updates and deleted=%v", updates, evac.deleted)
	}
	if st := drainPhase(t, svc); st.IsDraining {
		t.Fatalf("expected the drain to be undone, got %+v", st)
	}
}

func TestStaleDrainRunNoticesThatItWasReplaced(t *testing.T) {
	svc, evac := newDrainFixture(t, db.ServerStatusRUNNING)
	op := nodeDrainOperation{}
	runID := svc.saveDrainOperation(context.Background(), "n1", op)
	run := svc.newNodeDrainRun("n1", runID, op, false, evac)
	if run.isSuperseded() {
		t.Fatal("the run still owns the stored drain")
	}
	svc.saveDrainOperation(context.Background(), "n1", nodeDrainOperation{Cordon: true})
	if !run.isSuperseded() {
		t.Fatal("the run must notice the cordon")
	}
	run.finish()
	if stored, ok := svc.loadDrainOperation(context.Background(), "n1"); !ok || !stored.Cordon {
		t.Fatalf("the old run must not remove the newer entry, got %+v ok=%v", stored, ok)
	}
}

func TestRestartedNodeDrainKeepsReplacementOfServerBeingRemoved(t *testing.T) {
	svc, _ := newDrainFixture(t, db.ServerStatusRUNNING)
	run := svc.newNodeDrainRun("n1", "run-1", nodeDrainOperation{Replacements: map[string]string{"a": "a-new"}}, false, nil)
	if !run.beginRemoval("a") {
		t.Fatal("expected the removal to begin")
	}
	if got := svc.replaceActiveDrain("n1"); got["a"] != "a-new" {
		t.Fatalf("the next run would create a second replacement, got %v", got)
	}
	if got := run.dispose(true); len(got) != 0 {
		t.Fatalf("a cancel must leave the replacement alone, got %v", got)
	}
}
