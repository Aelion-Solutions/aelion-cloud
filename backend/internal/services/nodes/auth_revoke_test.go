package nodes

import (
	"context"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestNodeRevokeAndDeleteDisconnectActiveStream(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()

	t.Run("Revoke sends auth_revoked control and closes active daemon stream", func(t *testing.T) {
		stub := &nodeCRUDStubDB{
			nodes: map[string]db.Node{
				"n1": {ID: "n1", Name: "Edge-1", Hostname: "edge1.example.com"},
			},
		}
		q := db.New(stub)
		st := &store.Store{Queries: q}
		reg := sessionregistry.New()

		var gotRevokedReason string
		closed := false
		reg.Register("n1", func(ev *services.ControlEvent) error {
			if ar := ev.GetAuthRevoked(); ar != nil {
				gotRevokedReason = ar.GetReason()
			}
			return nil
		}, func() {
			closed = true
		})

		mgr := NewManager(reg, q, nil, 0)
		cfg := &config.Config{JWT: config.JWT{Secret: "node-revoke-test-secret-32-chars!"}}
		svc := NewService(st, mgr, settings.NewService(st, cfg), secrets.NewManager(), cfg, events.Nop{}, nil)

		res, svcErr := svc.Revoke(ctx, "n1")
		if svcErr != nil {
			t.Fatalf("Revoke failed: %+v", svcErr)
		}
		if res["nodeName"] != "Edge-1" {
			t.Fatalf("unexpected revoke response: %+v", res)
		}
		if !closed {
			t.Fatal("Revoke must close active daemon stream immediately")
		}
		if gotRevokedReason == "" {
			t.Fatal("Revoke must send AuthRevoked control event before closing stream")
		}
	})

	t.Run("Delete sends auth_revoked control and closes active daemon stream", func(t *testing.T) {
		stub := &nodeCRUDStubDB{
			nodes: map[string]db.Node{
				"n2": {ID: "n2", Name: "Edge-2", Hostname: "edge2.example.com"},
			},
			serverCount: 0,
		}
		q := db.New(stub)
		st := &store.Store{Queries: q}
		reg := sessionregistry.New()

		var gotRevokedReason string
		closed := false
		reg.Register("n2", func(ev *services.ControlEvent) error {
			if ar := ev.GetAuthRevoked(); ar != nil {
				gotRevokedReason = ar.GetReason()
			}
			return nil
		}, func() {
			closed = true
		})

		mgr := NewManager(reg, q, nil, 0)
		cfg := &config.Config{JWT: config.JWT{Secret: "node-delete-test-secret-32-chars!"}}
		svc := NewService(st, mgr, settings.NewService(st, cfg), secrets.NewManager(), cfg, events.Nop{}, nil)

		if svcErr := svc.Delete(ctx, "n2"); svcErr != nil {
			t.Fatalf("Delete failed: %+v", svcErr)
		}
		if !closed {
			t.Fatal("Delete must close active daemon stream immediately")
		}
		if gotRevokedReason == "" {
			t.Fatal("Delete must send AuthRevoked control event before closing stream")
		}
	})
}
