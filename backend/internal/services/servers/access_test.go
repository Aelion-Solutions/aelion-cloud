// Ports backend/tests coverage for server-access.ts / group-access.ts: level
// ordering, parsing, and effective-level resolution (the pure pieces of
// AccessService that don't require a database).
package servers

import (
	"context"
	"testing"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestMeetsLevel(t *testing.T) {
	cases := []struct {
		actual, required types.ServerAccessLevel
		want             bool
	}{
		{AccessOwner, AccessViewer, true},
		{AccessOwner, AccessOperator, true},
		{AccessOwner, AccessOwner, true},
		{AccessOperator, AccessOwner, false},
		{AccessViewer, AccessOperator, false},
		{AccessViewer, AccessViewer, true},
		{types.ServerAccessLevel_SERVER_ACCESS_LEVEL_UNSPECIFIED, AccessViewer, false},
	}
	for _, c := range cases {
		if got := MeetsLevel(c.actual, c.required); got != c.want {
			t.Errorf("MeetsLevel(%v, %v) = %v, want %v", c.actual, c.required, got, c.want)
		}
	}
}

func TestParseAccessLevel(t *testing.T) {
	cases := []struct {
		in   string
		want types.ServerAccessLevel
	}{
		{"viewer", AccessViewer},
		{"operator", AccessOperator},
		{"owner", AccessOwner},
		{"VIEWER", AccessViewer},
		{"OPERATOR", AccessOperator},
		{"OWNER", AccessOwner},
		// Unknown values fall through wire parsing then DB parsing, which
		// both collapse to VIEWER (matches serverAccessLevelFromDb's ?? fallback).
		{"garbage", AccessViewer},
	}
	for _, c := range cases {
		if got := ParseAccessLevel(c.in); got != c.want {
			t.Errorf("ParseAccessLevel(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestMaxAccessLevel(t *testing.T) {
	if got := maxAccessLevel(AccessViewer, AccessOperator, AccessViewer); got != AccessOperator {
		t.Errorf("maxAccessLevel = %v, want %v", got, AccessOperator)
	}
	if got := maxAccessLevel(); got != AccessViewer {
		t.Errorf("maxAccessLevel() with no args = %v, want %v (default floor)", got, AccessViewer)
	}
}

func strp(s string) *string { return &s }

func TestResolveEffectiveLevel(t *testing.T) {
	operator := db.ServerAccessLevelOPERATOR
	owner := db.ServerAccessLevelOWNER

	cases := []struct {
		name string
		row  db.GetServerAccessContextRow
		want types.ServerAccessLevel
	}{
		{
			name: "no grants at all falls back to viewer",
			row:  db.GetServerAccessContextRow{},
			want: AccessViewer,
		},
		{
			name: "direct server owner wins",
			row:  db.GetServerAccessContextRow{ServerOwnerID: strp("user-1")},
			want: AccessOwner,
		},
		{
			name: "server member level is honored",
			row:  db.GetServerAccessContextRow{ServerMemberLevel: &operator},
			want: AccessOperator,
		},
		{
			name: "group owner grants OWNER even without direct server ownership",
			row:  db.GetServerAccessContextRow{GroupOwnerID: strp("user-1")},
			want: AccessOwner,
		},
		{
			name: "group member level is honored",
			row:  db.GetServerAccessContextRow{GroupMemberLevel: &operator},
			want: AccessOperator,
		},
		{
			name: "highest of multiple grants wins (server member OPERATOR vs group owner OWNER)",
			row:  db.GetServerAccessContextRow{ServerMemberLevel: &operator, GroupOwnerID: strp("user-1")},
			want: AccessOwner,
		},
		{
			name: "server member OWNER row still resolves to OWNER",
			row:  db.GetServerAccessContextRow{ServerMemberLevel: &owner},
			want: AccessOwner,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := resolveEffectiveLevel("user-1", c.row)
			if got != c.want {
				t.Errorf("resolveEffectiveLevel() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestResyncSftpHook(t *testing.T) {
	var got string
	s := &AccessService{sftpResync: func(_ context.Context, nodeID string) { got = nodeID }}
	s.resyncSftp(context.Background(), "")
	if got != "" {
		t.Fatalf("empty node should skip, got %q", got)
	}
	s.resyncSftp(context.Background(), "node-9")
	if got != "node-9" {
		t.Fatalf("got %q", got)
	}
}

func TestHasServerGrantRejectsForeignOwners(t *testing.T) {
	viewer := db.ServerAccessLevelVIEWER
	cases := []struct {
		name string
		row  db.GetServerAccessContextRow
		want bool
	}{
		{"empty row", db.GetServerAccessContextRow{}, false},
		{"other server owner must NOT grant access", db.GetServerAccessContextRow{ServerOwnerID: strp("tenant-b")}, false},
		{"other group owner must NOT grant access", db.GetServerAccessContextRow{GroupOwnerID: strp("tenant-b")}, false},
		{"other server and group owner must NOT grant access", db.GetServerAccessContextRow{ServerOwnerID: strp("tenant-b"), GroupOwnerID: strp("tenant-c")}, false},
		{"matching server owner grants access", db.GetServerAccessContextRow{ServerOwnerID: strp("tenant-a")}, true},
		{"matching group owner grants access", db.GetServerAccessContextRow{GroupOwnerID: strp("tenant-a")}, true},
		{"direct server member grants access", db.GetServerAccessContextRow{ServerOwnerID: strp("tenant-b"), ServerMemberLevel: &viewer}, true},
		{"group member grants access", db.GetServerAccessContextRow{GroupOwnerID: strp("tenant-b"), GroupMemberLevel: &viewer}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasServerGrant("tenant-a", tc.row); got != tc.want {
				t.Fatalf("hasServerGrant(tenant-a, %+v) = %v, want %v", tc.row, got, tc.want)
			}
		})
	}
}

func TestCanAccessServerAndEffectiveLevelRejectForeignOwner(t *testing.T) {
	viewerSlug := "viewer"
	tenantA := "tenant-a"
	tenantB := "tenant-b"
	viewer := db.ServerAccessLevelVIEWER
	stub := &bigSrvDB{
		userPerms: map[string]db.GetUserRoleAndPermissionsRow{
			tenantA: {RoleSlug: &viewerSlug, Permissions: []byte(`["servers.read"]`)},
		},
		serverAccess: map[string]db.GetServerAccessContextRow{
			tenantA + ":srv-b":      {ServerOwnerID: &tenantB},
			tenantA + ":srv-b-grp":  {GroupOwnerID: &tenantB},
			tenantA + ":srv-a":      {ServerOwnerID: &tenantA},
			tenantA + ":srv-shared": {ServerOwnerID: &tenantB, ServerMemberLevel: &viewer},
		},
	}
	st := &store.Store{Queries: db.New(stub)}
	roleSvc := roles.NewStaticService(roles.Role{ID: "r-v", Slug: "viewer", Permissions: []string{"servers.read"}})
	acc := NewAccessService(st, roleSvc)
	ctx := context.Background()

	// Cross-tenant owned server and group-owned server MUST be denied even for AccessViewer!
	for _, sid := range []string{"srv-b", "srv-b-grp"} {
		if ok, err := acc.CanAccessServer(ctx, tenantA, sid, AccessViewer); err != nil || ok {
			t.Fatalf("CanAccessServer(%s, %s, Viewer) = (%v, %v), want (false, nil)", tenantA, sid, ok, err)
		}
		if _, ok, err := acc.EffectiveLevel(ctx, tenantA, sid); err != nil || ok {
			t.Fatalf("EffectiveLevel(%s, %s) = (_, %v, %v), want ok=false", tenantA, sid, ok, err)
		}
	}

	// Own server and explicitly shared server MUST be allowed.
	if ok, err := acc.CanAccessServer(ctx, tenantA, "srv-a", AccessOwner); err != nil || !ok {
		t.Fatalf("owner access failed: ok=%v err=%v", ok, err)
	}
	if ok, err := acc.CanAccessServer(ctx, tenantA, "srv-shared", AccessViewer); err != nil || !ok {
		t.Fatalf("shared viewer access failed: ok=%v err=%v", ok, err)
	}
	if ok, err := acc.CanAccessServer(ctx, tenantA, "srv-shared", AccessOperator); err != nil || ok {
		t.Fatalf("shared viewer must not meet operator: ok=%v err=%v", ok, err)
	}
}
