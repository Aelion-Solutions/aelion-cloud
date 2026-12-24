package files

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type filesStubDB struct{ childCount int64 }

type filesStubRow struct{ count int64 }

func (r filesStubRow) Scan(dest ...any) error {
	if p, ok := dest[0].(*int64); ok {
		*p = r.count
	}
	return nil
}

func (d *filesStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (d *filesStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (d *filesStubDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return filesStubRow{count: d.childCount}
}

func TestFilesServiceOperations(t *testing.T) {
	applog.InitTest()
	stub := &filesStubDB{}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	svc := NewService(mgr, q)
	ctx := context.Background()

	standalone := db.Server{ID: "srv-1", NodeID: "n1", ManagementType: db.ServerManagementTypeSTANDALONE}
	groupSrv := db.Server{ID: "srv-g", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP}

	// Offline node
	if _, err := svc.List(ctx, standalone, ""); err == nil || err.Code != "FILE_NODE_UNAVAILABLE" {
		t.Fatalf("offline list: %+v", err)
	}

	// Validation & group-managed guards
	if _, err := svc.List(ctx, standalone, "../etc"); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("unsafe list: %+v", err)
	}
	if _, err := svc.Read(ctx, standalone, ""); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("empty read: %+v", err)
	}
	if _, err := svc.Read(ctx, standalone, "../etc"); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("unsafe read: %+v", err)
	}
	if err := svc.Write(ctx, groupSrv, "a.txt", "x", "utf-8"); err == nil || err.Code != "GROUP_MANAGED_SERVER" {
		t.Fatalf("group write: %+v", err)
	}
	if err := svc.Write(ctx, standalone, "", "x", "utf-8"); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("empty write: %+v", err)
	}
	if err := svc.Write(ctx, standalone, "a.txt", "x", "latin1"); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("bad encoding: %+v", err)
	}
	if err := svc.Mkdir(ctx, groupSrv, "dir"); err == nil || err.Code != "GROUP_MANAGED_SERVER" {
		t.Fatalf("group mkdir: %+v", err)
	}
	if err := svc.Mkdir(ctx, standalone, ""); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("empty mkdir: %+v", err)
	}
	if err := svc.Move(ctx, groupSrv, "a", "b"); err == nil || err.Code != "GROUP_MANAGED_SERVER" {
		t.Fatalf("group move: %+v", err)
	}
	if err := svc.Move(ctx, standalone, "", "b"); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("empty move: %+v", err)
	}
	if err := svc.Copy(ctx, groupSrv, "a", "b"); err == nil || err.Code != "GROUP_MANAGED_SERVER" {
		t.Fatalf("group copy: %+v", err)
	}
	if err := svc.Copy(ctx, standalone, "a", "../b"); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("unsafe copy: %+v", err)
	}
	if err := svc.Delete(ctx, groupSrv, "a"); err == nil || err.Code != "GROUP_MANAGED_SERVER" {
		t.Fatalf("group delete: %+v", err)
	}
	if err := svc.Delete(ctx, standalone, ""); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("empty delete: %+v", err)
	}

	// Online-mode blocked behind proxy
	stub.childCount = 1
	if err := svc.Write(ctx, standalone, "server.properties", "online-mode=true\n", "utf-8"); err == nil || err.Code != "ONLINE_MODE_BLOCKED" {
		t.Fatalf("online-mode blocked: %+v", err)
	}
	stub.childCount = 0

	// Connect responding daemon and verify every operation
	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: []byte(`{"ok":true}`)},
			},
		})
		return nil
	}, func() {})

	if data, err := svc.List(ctx, standalone, "plugins"); err != nil || len(data) == 0 {
		t.Fatalf("List: %s %+v", string(data), err)
	}
	if data, err := svc.Read(ctx, standalone, "server.properties"); err != nil || len(data) == 0 {
		t.Fatalf("Read: %s %+v", string(data), err)
	}
	if err := svc.Write(ctx, standalone, "server.properties", "motd=hi\n", "utf-8"); err != nil {
		t.Fatalf("Write: %+v", err)
	}
	if err := svc.Mkdir(ctx, standalone, "plugins/sub"); err != nil {
		t.Fatalf("Mkdir: %+v", err)
	}
	if err := svc.Move(ctx, standalone, "a.txt", "b.txt"); err != nil {
		t.Fatalf("Move: %+v", err)
	}
	if err := svc.Copy(ctx, standalone, "b.txt", "c.txt"); err != nil {
		t.Fatalf("Copy: %+v", err)
	}
	if err := svc.Delete(ctx, standalone, "c.txt"); err != nil {
		t.Fatalf("Delete: %+v", err)
	}

	// Daemon error propagation
	reg.Register("n1", func(ev *services.ControlEvent) error {
		msg := "disk full"
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: false, Error: &msg},
			},
		})
		return nil
	}, func() {})
	if err := svc.Write(ctx, standalone, "a.txt", "x", "utf-8"); err == nil || err.Code != "FILE_WRITE_FAILED" {
		t.Fatalf("daemon error: %+v", err)
	}
}
