package servers

import (
	"context"
	"testing"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type proxySyncCall struct {
	proxyID      string
	childDeleted bool
}

type recordingTopologySyncer struct {
	NopTopologySyncer
	stub    *svcFlowStubDB
	childID string
	calls   chan proxySyncCall
}

func (r *recordingTopologySyncer) SyncProxyBackends(_ context.Context, proxyID string) {
	deleted := false
	for _, id := range r.stub.deletedIDs {
		deleted = deleted || id == r.childID
	}
	r.calls <- proxySyncCall{proxyID: proxyID, childDeleted: deleted}
}

func TestDeleteSyncsLinkedProxies(t *testing.T) {
	applog.InitTest()
	stub := &svcFlowStubDB{
		servers: map[string]db.Server{
			"round": {ID: "round", Name: "Round-1", Status: db.ServerStatusSTOPPED},
			"other": {ID: "other", Name: "Other-1", Status: db.ServerStatusSTOPPED},
		},
		proxyLinks: []db.ListParentsOfServerRow{
			{ID: "r1", ParentID: "proxy-a", ChildID: "round"},
			{ID: "r2", ParentID: "proxy-b", ChildID: "round"},
		},
		failDelete: true,
	}
	q := db.New(stub)
	svc := NewService(&store.Store{Queries: q}, nodes.NewManager(sessionregistry.New(), q, nil, 0), nil, nil, nil, events.NopPublisher{})
	syncer := &recordingTopologySyncer{stub: stub, childID: "round", calls: make(chan proxySyncCall, 4)}
	svc.SetTopologySyncer(syncer)

	if err := svc.Delete(context.Background(), "round", true); err == nil {
		t.Fatal("expected the failed delete to return an error")
	}
	stub.failDelete = false
	if err := svc.Delete(context.Background(), "other", true); err != nil {
		t.Fatalf("Delete unlinked server: %+v", err)
	}
	if err := svc.Delete(context.Background(), "round", true); err != nil {
		t.Fatalf("Delete linked server: %+v", err)
	}

	synced := map[string]bool{}
	for range 2 {
		select {
		case call := <-syncer.calls:
			if !call.childDeleted {
				t.Fatalf("%s was synced before the server was deleted", call.proxyID)
			}
			synced[call.proxyID] = true
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for proxy syncs, got %v", synced)
		}
	}
	if !synced["proxy-a"] || !synced["proxy-b"] {
		t.Fatalf("synced proxies = %v, want proxy-a and proxy-b", synced)
	}
	select {
	case call := <-syncer.calls:
		t.Fatalf("unexpected extra sync: %+v", call)
	case <-time.After(50 * time.Millisecond):
	}
}
