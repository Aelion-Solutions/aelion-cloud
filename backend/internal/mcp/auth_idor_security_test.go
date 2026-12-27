package mcp

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type mcpSecStubDB struct {
	serverOwner map[string]string
	groupOwner  map[string]string
}

func (s *mcpSecStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK 1"), nil
}

func (s *mcpSecStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, pgx.ErrNoRows
}

func (s *mcpSecStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "GetUserWithRoleByID"):
		slug := "operator"
		roleID := "r-op"
		row := db.GetUserWithRoleByIDRow{
			ID:          "u-op",
			Username:    "op",
			Email:       "op@example.com",
			RoleID:      &roleID,
			Permissions: []byte(`[]`),
			IsActive:    true,
			RoleSlug:    &slug,
		}
		return mcpSecRow{scan: func(dest ...any) error { return scanMCPSecStruct(row, dest) }}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		slug := "operator"
		return mcpSecRow{scan: func(dest ...any) error {
			*dest[0].(**string) = &slug
			*dest[1].(*[]byte) = []byte(`[]`)
			return nil
		}}
	case strings.Contains(sql, "GetServerByID"):
		id := args[0].(string)
		return mcpSecRow{scan: func(dest ...any) error {
			if _, ok := s.serverOwner[id]; !ok {
				return pgx.ErrNoRows
			}
			return scanMCPSecStruct(db.Server{ID: id, Name: id, NodeID: "n1"}, dest)
		}}
	case strings.Contains(sql, "GetServerAccessContext"):
		srvID := args[1].(string)
		owner, ok := s.serverOwner[srvID]
		if !ok {
			return mcpSecRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return mcpSecRow{scan: func(dest ...any) error {
			return scanMCPSecStruct(db.GetServerAccessContextRow{ServerOwnerID: &owner}, dest)
		}}
	case strings.Contains(sql, "GetGroupAccessContext"):
		grpID := args[1].(string)
		owner, ok := s.groupOwner[grpID]
		if !ok {
			return mcpSecRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return mcpSecRow{scan: func(dest ...any) error {
			return scanMCPSecStruct(db.GetGroupAccessContextRow{OwnerID: &owner}, dest)
		}}
	default:
		return mcpSecRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type mcpSecRow struct{ scan func(...any) error }

func (r mcpSecRow) Scan(dest ...any) error { return r.scan(dest...) }

func scanMCPSecStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

func TestMCPHasPermissionRejectsStaleJWTPermissionsAndTransferIDOR(t *testing.T) {
	ctx := context.Background()
	stub := &mcpSecStubDB{
		serverOwner: map[string]string{
			"srv-a": "u-op",
			"srv-b": "u-victim",
		},
		groupOwner: map[string]string{
			"grp-a": "u-op",
			"grp-b": "u-victim",
		},
	}
	q := db.New(stub)
	st := &store.Store{Queries: q}
	liveRoles := roles.NewStaticService(
		roles.Role{ID: "r-op", Slug: "operator", Permissions: []string{"servers.read", "servers.execute"}},
	)
	accessSvc := servers.NewAccessService(st, liveRoles)
	aeroSvc := aero.NewService(q, nil, nil, nil, nil, nil)

	h := NewHandler(Deps{
		Queries:        q,
		Roles:          liveRoles,
		ServersAccess:  accessSvc,
		Aero:           aeroSvc,
		AllowMutations: true,
	})

	// 1. Stale JWT claim servers.delete must NOT be unioned with live role permissions.
	stalePrincipal := &auth.Principal{
		UserID:      "u-op",
		Username:    "op",
		Role:        "operator",
		RoleID:      "r-op",
		Permissions: []string{"servers.read", "servers.delete"},
		Method:      auth.MethodJWT,
	}
	okDel, err := h.hasPermission(ctx, stalePrincipal, "servers.delete")
	if err != nil {
		t.Fatalf("hasPermission error: %v", err)
	}
	if okDel {
		t.Fatal("MCP hasPermission must ignore stale JWT claims.Permissions")
	}

	// 2. Scoped API key holding a revoked role permission is intersected with live role.
	apiKeyPrincipal := &auth.Principal{
		UserID:      "u-op",
		Username:    "op",
		Role:        "operator",
		RoleID:      "r-op",
		Permissions: []string{"servers.delete"},
		Method:      auth.MethodAPIKey,
	}
	okKeyDel, err := h.hasPermission(ctx, apiKeyPrincipal, "servers.delete")
	if err != nil || okKeyDel {
		t.Fatalf("API key with permission revoked from owner role must be denied; ok=%v err=%v", okKeyDel, err)
	}

	// 3. Cross-tenant transfer_aero_player into unauthorized destination server -> denied.
	resSrv := h.toolTransferAeroPlayer(ctx, stalePrincipal, map[string]any{
		"uuid":           "player-uuid-1",
		"serverId":       "srv-a",
		"targetServerId": "srv-b",
	})
	if !resSrv.IsError {
		t.Fatalf("expected destination server IDOR to be denied, got %+v", resSrv)
	}

	// 4. Cross-tenant transfer_aero_player into unauthorized destination group -> denied.
	resGrp := h.toolTransferAeroPlayer(ctx, stalePrincipal, map[string]any{
		"uuid":          "player-uuid-1",
		"serverId":      "srv-a",
		"targetGroupId": "grp-b",
	})
	if !resGrp.IsError {
		t.Fatalf("expected destination group IDOR to be denied, got %+v", resGrp)
	}
}
