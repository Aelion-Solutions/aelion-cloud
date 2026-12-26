package topology

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestSyncProxyBackends_SingleRPCSkipsWriteFileWhenDiskSynced(t *testing.T) {
	applog.InitTest()
	now := time.Now().UTC()
	stub := &topoStubDB{
		serversByID: map[string]db.Server{
			"proxy-vel": {ID: "proxy-vel", Name: "Velocity", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING},
		},
		children: []db.ListChildrenOfProxyRow{
			{
				ID: "rel-1", ParentID: "proxy-vel", ChildID: "child-1", Role: db.ProxyRelationRoleLOBBY,
				CreatedAt: now, ParentName: "Velocity", ChildName: "Lobby 1", ChildStatus: db.ServerStatusRUNNING,
				ChildPort: 25566, ChildHostname: "127.0.0.1", ChildMaxPlayers: 20, ChildCurrentPlayers: 0,
			},
		},
	}

	q := db.New(stub)
	reg := sessionregistry.New()
	var readCalls, writeCalls, updateCalls atomic.Int32

	reg.Register("n1", func(ev *services.ControlEvent) error {
		switch ev.GetEvent().(type) {
		case *services.ControlEvent_ReadFile:
			readCalls.Add(1)
		case *services.ControlEvent_WriteFile:
			writeCalls.Add(1)
		case *services.ControlEvent_UpdateProxyBackends:
			updateCalls.Add(1)
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{
					CorrelationId: ev.GetCorrelationId(),
					Success:       true,
					PayloadJson:   []byte(`{"count":1,"diskSynced":true,"aeroApplied":true}`),
				},
			},
		})
		return nil
	}, func() {})

	mgr := nodes.NewManager(reg, q, nil, 0)
	svc := NewService(q, mgr, nil)

	res, svcErr := svc.syncProxyBackends(context.Background(), "proxy-vel")
	if svcErr != nil {
		t.Fatalf("syncProxyBackends failed: %+v", svcErr)
	}
	if res.Count != 1 || res.ActiveCount != 1 || res.AeroApplied == nil || !*res.AeroApplied {
		t.Fatalf("unexpected sync result: %+v", res)
	}
	if updateCalls.Load() != 1 {
		t.Fatalf("expected 1 UpdateProxyBackends RPC, got %d", updateCalls.Load())
	}
	if readCalls.Load() != 0 || writeCalls.Load() != 0 {
		t.Fatalf("expected 0 ReadFile/WriteFile RPCs when diskSynced=true, got read=%d write=%d", readCalls.Load(), writeCalls.Load())
	}
}
