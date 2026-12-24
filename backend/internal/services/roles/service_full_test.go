package roles

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func scanRoleStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type roleRow struct{ scan func(...any) error }

func (r roleRow) Scan(dest ...any) error { return r.scan(dest...) }

type roleRows struct {
	items []any
	idx   int
}

func (r *roleRows) Close()                                       {}
func (r *roleRows) Err() error                                   { return nil }
func (r *roleRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *roleRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *roleRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *roleRows) Scan(dest ...any) error { return scanRoleStruct(r.items[r.idx-1], dest) }
func (r *roleRows) Values() ([]any, error) { return nil, nil }
func (r *roleRows) RawValues() [][]byte    { return nil }
func (r *roleRows) Conn() *pgx.Conn        { return nil }

type roleStubDB struct {
	rolesByID   map[string]db.Role
	rolesBySlug map[string]db.Role
	userCounts  []db.CountUsersByRoleRow
	userPerms   map[string]db.GetUserRoleAndPermissionsRow
	roleUsers   []db.ListUsersByRoleIDRow
	categories  []db.PermissionCategory
	permissions []db.Permission
	assignedCnt int64
	execErr     error
}

func (d *roleStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	if d.execErr != nil {
		return pgconn.CommandTag{}, d.execErr
	}
	return pgconn.NewCommandTag("UPDATE 2"), nil
}

func (d *roleStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListRoles"):
		items := make([]any, 0, len(d.rolesByID))
		for _, r := range d.rolesByID {
			items = append(items, r)
		}
		return &roleRows{items: items}, nil
	case strings.Contains(sql, "CountUsersByRole"):
		return &roleRows{items: toAny(d.userCounts)}, nil
	case strings.Contains(sql, "ListUsersByRoleID"):
		return &roleRows{items: toAny(d.roleUsers)}, nil
	case strings.Contains(sql, "ListPermissionCategories"):
		return &roleRows{items: toAny(d.categories)}, nil
	case strings.Contains(sql, "ListPermissionsBy"):
		return &roleRows{items: toAny(d.permissions)}, nil
	default:
		return &roleRows{}, nil
	}
}

func (d *roleStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		switch v := args[0].(type) {
		case string:
			strArg = v
		case *string:
			if v != nil {
				strArg = *v
			}
		}
	}
	switch {
	case strings.Contains(sql, "GetRoleBySlug"):
		r, ok := d.rolesBySlug[strArg]
		if !ok {
			return roleRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roleRow{scan: func(dest ...any) error { return scanRoleStruct(r, dest) }}
	case strings.Contains(sql, "GetRoleByID"):
		r, ok := d.rolesByID[strArg]
		if !ok {
			return roleRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roleRow{scan: func(dest ...any) error { return scanRoleStruct(r, dest) }}
	case strings.Contains(sql, "CreateRole"):
		r := db.Role{
			ID: args[0].(string), Name: args[1].(string), Slug: args[2].(string),
			Description: args[3].(*string), Color: args[4].(string), Permissions: args[5].([]byte),
			Hierarchy: args[6].(int32), IsSystem: args[7].(bool), IsDefault: args[8].(bool),
		}
		d.rolesByID[r.ID] = r
		d.rolesBySlug[r.Slug] = r
		return roleRow{scan: func(dest ...any) error { return scanRoleStruct(r, dest) }}
	case strings.Contains(sql, "UpdateRole"):
		var id string
		for _, a := range args {
			if s, ok := a.(string); ok {
				if _, exists := d.rolesByID[s]; exists {
					id = s
					break
				}
			}
		}
		r := d.rolesByID[id]
		return roleRow{scan: func(dest ...any) error { return scanRoleStruct(r, dest) }}
	case strings.Contains(sql, "CountUsersWithRoleID"):
		return roleRow{scan: func(dest ...any) error { *dest[0].(*int64) = d.assignedCnt; return nil }}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		u, ok := d.userPerms[strArg]
		if !ok {
			return roleRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return roleRow{scan: func(dest ...any) error { return scanRoleStruct(u, dest) }}
	default:
		return roleRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestRolesAndPermissionsService(t *testing.T) {
	applog.InitTest()
	adminID := "r-admin"
	devID := "r-dev"
	viewerID := "r-viewer"
	adminSlug := "admin"
	devSlug := "developer"

	stub := &roleStubDB{
		rolesByID: map[string]db.Role{
			adminID:  {ID: adminID, Name: "Admin", Slug: "admin", Permissions: []byte(`["*"]`), Hierarchy: 1000, IsSystem: true},
			devID:    {ID: devID, Name: "Dev", Slug: "developer", Permissions: []byte(`["servers.*"]`), Hierarchy: 300, IsSystem: true},
			viewerID: {ID: viewerID, Name: "Viewer", Slug: "viewer", Permissions: []byte(`["servers.read"]`), Hierarchy: 100, IsSystem: true, IsDefault: true},
		},
		rolesBySlug: map[string]db.Role{},
		userCounts: []db.CountUsersByRoleRow{
			{RoleID: &adminID, UserCount: 1},
		},
		userPerms: map[string]db.GetUserRoleAndPermissionsRow{
			"u-admin":  {RoleSlug: &adminSlug, Permissions: []byte(`[]`)},
			"u-dev":    {RoleSlug: &devSlug, Permissions: []byte(`["logs.read"]`)},
			"u-custom": {RoleSlug: nil, Permissions: []byte(`["nodes.read"]`)},
		},
		roleUsers: []db.ListUsersByRoleIDRow{
			{ID: "u-admin", Username: "alice", Email: "alice@example.com", CreatedAt: time.Now().UTC()},
		},
		categories: []db.PermissionCategory{
			{Slug: "servers", Name: "Servers", Description: "Manage servers", SortOrder: 10},
			{Slug: "empty", Name: "Empty", Description: "None", SortOrder: 20},
		},
		permissions: []db.Permission{
			{Key: "servers.read", Resource: "servers", Action: "read", Label: "Read", Category: "servers"},
			{Key: "servers.write", Resource: "servers", Action: "write", Label: "Write", Category: "servers"},
			{Key: "orphan.x", Resource: "orphan", Action: "x", Label: "X", Category: "orphan"},
		},
	}
	for _, r := range stub.rolesByID {
		stub.rolesBySlug[r.Slug] = r
	}

	svc := NewService(&store.Store{Queries: db.New(stub)})
	ctx := context.Background()

	// SeedPermissions + catalog + legacy available permissions
	if err := svc.SeedPermissions(ctx); err != nil {
		t.Fatalf("SeedPermissions: %v", err)
	}
	cats, err := svc.PermissionCategoriesWithPermissions(ctx)
	if err != nil || len(cats) != 2 || len(cats[0].Permissions) != 2 || len(cats[1].Permissions) != 0 {
		t.Fatalf("PermissionCategoriesWithPermissions: %+v err=%v", cats, err)
	}
	// Cached hit
	if cats2, err := svc.PermissionCategoriesWithPermissions(ctx); err != nil || len(cats2) != 2 {
		t.Fatalf("cached categories failed: %+v err=%v", cats2, err)
	}
	avail, err := svc.AvailablePermissions(ctx)
	if err != nil || len(avail) != 2 || avail[1].Description != "orphan" {
		t.Fatalf("AvailablePermissions: %+v err=%v", avail, err)
	}

	// Initialize creates missing operator role & updates non-admin system roles
	if err := svc.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	// Queries: All, BySlug, ByID, Default, PermissionsBySlug, PermissionsByID, EffectivePermissions
	all, err := svc.All(ctx)
	if err != nil || len(all) < 3 || all[0].Slug != "admin" {
		t.Fatalf("All sorted desc: %+v err=%v", all, err)
	}
	if r, err := svc.ByID(ctx, adminID); err != nil || r == nil || r.Slug != "admin" {
		t.Fatalf("ByID: %+v err=%v", r, err)
	}
	if r, err := svc.ByID(ctx, "missing"); err != nil || r != nil {
		t.Fatalf("ByID missing: %+v err=%v", r, err)
	}
	if def, err := svc.Default(ctx); err != nil || def == nil || def.Slug != "viewer" {
		t.Fatalf("Default: %+v err=%v", def, err)
	}
	if p, err := svc.PermissionsBySlug(ctx, "viewer"); err != nil || len(p) != 1 {
		t.Fatalf("PermissionsBySlug: %+v err=%v", p, err)
	}
	if p, err := svc.PermissionsBySlug(ctx, "none"); err != nil || len(p) != 0 {
		t.Fatalf("PermissionsBySlug missing: %+v err=%v", p, err)
	}
	if p, err := svc.PermissionsByID(ctx, viewerID); err != nil || len(p) != 1 {
		t.Fatalf("PermissionsByID: %+v err=%v", p, err)
	}
	if eff, err := svc.EffectivePermissions(ctx, viewerID, []string{"servers.read", "nodes.read"}); err != nil || len(eff) != 2 {
		t.Fatalf("EffectivePermissions by ID dedup: %+v err=%v", eff, err)
	}

	// HasPermission: wildcard *, resource.*, exact match, missing user, denied
	for _, tc := range []struct {
		uid, perm string
		want      bool
	}{
		{"u-admin", "anything.here", true},
		{"u-dev", "servers.console", true},
		{"u-dev", "logs.read", true},
		{"u-dev", "users.delete", false},
		{"u-custom", "nodes.read", true},
		{"u-missing", "servers.read", false},
	} {
		if ok, err := svc.HasPermission(ctx, tc.uid, tc.perm); err != nil || ok != tc.want {
			t.Errorf("HasPermission(%s, %s) = (%v, %v), want %v", tc.uid, tc.perm, ok, err, tc.want)
		}
	}

	// Create: reserved slug, duplicate slug, happy path with auto-slug & default
	if _, err := svc.Create(ctx, CreateInput{Name: "Admin"}); err == nil {
		t.Fatal("reserved slug should fail")
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "QA Team", Slug: "developer"}); err == nil {
		t.Fatal("reserved explicit slug should fail")
	}
	h := int32(75)
	created, err := svc.Create(ctx, CreateInput{
		Name: "QA Team!", Description: "Testing", Permissions: []string{"servers.read"}, Hierarchy: &h, IsDefault: true,
	})
	if err != nil || created.Slug != "qa-team" {
		t.Fatalf("Create custom role: %+v err=%v", created, err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "QA Team", Slug: "qa-team"}); err == nil {
		t.Fatal("duplicate slug should fail")
	}

	// Update: missing, admin restricted, custom with IsDefault
	if _, err := svc.Update(ctx, "missing", UpdateInput{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update missing = %v", err)
	}
	newColor := "#123456"
	isDef := true
	if _, err := svc.Update(ctx, adminID, UpdateInput{Color: &newColor, Permissions: []string{"bad"}}); err != nil {
		t.Fatalf("Update admin: %v", err)
	}
	if _, err := svc.Update(ctx, created.ID, UpdateInput{Color: &newColor, Permissions: []string{"nodes.read"}, IsDefault: &isDef}); err != nil {
		t.Fatalf("Update custom: %v", err)
	}

	// Users, AssignUsers, RemoveUsers
	users, err := svc.Users(ctx, adminID)
	if err != nil || len(users) != 1 {
		t.Fatalf("Users: %+v err=%v", users, err)
	}
	if _, err := svc.Users(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Users missing = %v", err)
	}
	if cnt, name, err := svc.AssignUsers(ctx, created.ID, []string{"u1", "u2"}); err != nil || cnt != 2 || name != "QA Team!" {
		t.Fatalf("AssignUsers: cnt=%d name=%q err=%v", cnt, name, err)
	}
	if cnt, name, err := svc.RemoveUsers(ctx, created.ID, []string{"u1"}); err != nil || cnt != 2 || name != "QA Team!" {
		t.Fatalf("RemoveUsers: cnt=%d name=%q err=%v", cnt, name, err)
	}

	// Delete: missing, system role, in-use role, then success
	if err := svc.Delete(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete missing = %v", err)
	}
	if err := svc.Delete(ctx, adminID); err == nil {
		t.Fatal("Delete system role should fail")
	}
	stub.assignedCnt = 2
	if err := svc.Delete(ctx, created.ID); err == nil {
		t.Fatal("Delete assigned role should fail")
	}
	stub.assignedCnt = 0
	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete custom role: %v", err)
	}
}
