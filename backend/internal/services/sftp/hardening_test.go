package sftp

import (
	"context"
	"errors"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestDisabledUserDeniedSFTPAndSyncAbortsOnTransientAccessError(t *testing.T) {
	ctx := context.Background()
	stub := &sfStubDB{
		creds: map[string]db.UserSftpCredential{
			"u-disabled": {UserID: "u-disabled", PasswordHash: "h1", Enabled: true},
			"u-active":   {UserID: "u-active", PasswordHash: "h2", Enabled: true},
		},
		accts: map[string]db.UserSftpNodeAccount{
			"u-disabled:n1": {ID: "acct-dis", UserID: "u-disabled", NodeID: "n1", Username: "dis_u"},
			"u-active:n1":   {ID: "acct-act", UserID: "u-active", NodeID: "n1", Username: "act_u"},
		},
		nodes: []db.Node{{ID: "n1", Name: "Alpha", Hostname: "alpha.example.com"}},
		eligibleByNode: map[string][]db.ListSftpEligibleServersByNodeIDRow{
			"n1": {{ID: "srv-1", Name: "Lobby 1"}},
		},
		serversByID: map[string]db.Server{"srv-1": {ID: "srv-1", Name: "Lobby 1", NodeID: "n1"}},
		usersByID: map[string]db.User{
			"u-disabled": {ID: "u-disabled", Username: "disabled", IsActive: false},
			"u-active":   {ID: "u-active", Username: "active", IsActive: true},
		},
		userRoleSlug: "admin",
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := nodessvc.NewManager(reg, q, nil, 0)
	nodeSvc := nodessvc.NewService(st, mgr, nil, nil, nil, nil, nil)
	hb := heartbeats.NewCache()
	accessSvc := serverssvc.NewAccessService(st, roles.NewStaticService(roles.Role{ID: "r1", Slug: "admin"}))

	svc := New(st, nodeSvc, hb)
	svc.SetAccess(accessSvc)

	acct, svcErr := svc.GetAccount(ctx, "u-disabled")
	if svcErr != nil || acct.Enabled {
		t.Fatalf("expected disabled user GetAccount Enabled=false, got %+v err=%+v", acct, svcErr)
	}

	// SyncNode prunes inactive user accounts while keeping active users.
	svc.syncNodeOnce(ctx, "n1")
	if _, stillThere := stub.accts["u-disabled:n1"]; stillThere {
		t.Fatal("expected inactive user's SFTP node account to be pruned during syncNodeOnce")
	}
	if _, stillThere := stub.accts["u-active:n1"]; !stillThere {
		t.Fatal("expected active user's SFTP node account to remain after syncNodeOnce")
	}

	// Transient access DB error must abort syncNodeOnce without pruning active user's account.
	stub.errOn = map[string]error{"GetUserRoleAndPermissions": errors.New("transient pg glitch")}
	svc.syncNodeOnce(ctx, "n1")
	if _, stillThere := stub.accts["u-active:n1"]; !stillThere {
		t.Fatal("expected transient DB error to abort sync without deleting active user's SFTP node account")
	}
}
