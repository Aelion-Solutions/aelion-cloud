package users

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type crudStubDB struct {
	users        map[string]db.User
	listWithR    []db.ListUsersWithRoleRow
	firstUserID  string
	emailUsed    bool
	userExists   bool
	nameUsed     bool
	listOwnedErr bool
}

func (d *crudStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "UpdateUserEmail") && len(args) >= 2 {
		if u, ok := d.users[args[0].(string)]; ok {
			u.Email = args[1].(string)
			d.users[u.ID] = u
		}
	}
	if strings.Contains(sql, "UpdateUserPasswordHash") && len(args) >= 2 {
		if u, ok := d.users[args[0].(string)]; ok {
			u.PasswordHash = args[1].(string)
			d.users[u.ID] = u
		}
	}
	if strings.Contains(sql, "DeleteUser") && len(args) >= 1 {
		delete(d.users, args[0].(string))
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *crudStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ListServersByOwnerForAero") && d.listOwnedErr {
		return nil, errors.New("list owned servers failed")
	}
	if strings.Contains(sql, "ListUsersWithRole") {
		items := make([]any, len(d.listWithR))
		for i, r := range d.listWithR {
			items[i] = r
		}
		return &uRows{items: items}, nil
	}
	return &uRows{}, nil
}

func (d *crudStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetUserByID"):
		u, ok := d.users[strArg]
		if !ok {
			return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return uRow{scan: func(dest ...any) error { return scanUserStruct(u, dest) }}
	case strings.Contains(sql, "EmailInUseByOther"):
		return uRow{scan: func(dest ...any) error { *dest[0].(*bool) = d.emailUsed; return nil }}
	case strings.Contains(sql, "UsernameInUseByOther"):
		return uRow{scan: func(dest ...any) error { *dest[0].(*bool) = d.nameUsed; return nil }}
	case strings.Contains(sql, "UsernameOrEmailExists"):
		return uRow{scan: func(dest ...any) error { *dest[0].(*bool) = d.userExists; return nil }}
	case strings.Contains(sql, "GetFirstUserID"):
		if d.firstUserID == "" {
			return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return uRow{scan: func(dest ...any) error { *dest[0].(*string) = d.firstUserID; return nil }}
	case strings.Contains(sql, "CreateUser"):
		u := db.User{
			ID: args[0].(string), Username: args[1].(string), Email: args[2].(string),
			PasswordHash: args[3].(string), FirstName: args[4].(*string), LastName: args[5].(*string),
			RoleID: args[6].(*string), Permissions: args[7].([]byte), IsActive: args[8].(bool),
			CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		d.users[u.ID] = u
		return uRow{scan: func(dest ...any) error { return scanUserStruct(u, dest) }}
	case strings.Contains(sql, "UpdateUser"):
		var id string
		for _, a := range args {
			if s, ok := a.(string); ok {
				if _, exists := d.users[s]; exists {
					id = s
					break
				}
			}
		}
		u := d.users[id]
		return uRow{scan: func(dest ...any) error { return scanUserStruct(u, dest) }}
	default:
		return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestUsersCRUDAndPasswordManagement(t *testing.T) {
	applog.InitTest()
	pwHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	adminRole := "r-admin"
	viewerRole := "r-viewer"
	now := time.Now().UTC()

	stub := &crudStubDB{
		firstUserID: "u-root",
		users: map[string]db.User{
			"u-root": {ID: "u-root", Username: "root", Email: "root@example.com", PasswordHash: string(pwHash), RoleID: &adminRole, IsActive: true, CreatedAt: now, UpdatedAt: now},
		},
		listWithR: []db.ListUsersWithRoleRow{
			{ID: "u-root", Username: "root", Email: "root@example.com", RoleID: &adminRole, IsActive: true, CreatedAt: now, UpdatedAt: now},
		},
	}

	st := &store.Store{Queries: db.New(stub)}
	roleSvc := roles.NewStaticService(
		roles.Role{ID: adminRole, Slug: "admin", Name: "Admin", Hierarchy: 1000},
		roles.Role{ID: viewerRole, Slug: "viewer", Name: "Viewer", Hierarchy: 100, IsDefault: true},
	)
	cfg := &config.Config{}
	cfg.JWT.Secret = "secret"
	cfg.Security.BcryptRounds = bcrypt.MinCost
	svc := NewService(st, nil, cfg, roleSvc, settings.NewService(st, cfg), nil)
	ctx := context.Background()

	// UpdateInput.FieldNames
	fn := "A"
	ln := "B"
	active := true
	fields := UpdateInput{
		Username: "u", Email: "e@e.com", Password: "p",
		FirstName: &fn, HasFirstName: true, LastName: &ln, HasLastName: true,
		RoleID: "r1", Role: "admin", Permissions: []string{"x"}, IsActive: &active,
	}.FieldNames()
	if len(fields) != 9 {
		t.Fatalf("FieldNames len = %d, want 9", len(fields))
	}

	// CurrentUser, FindByID, FindAll
	if u, err := svc.CurrentUser(ctx, "u-root"); err != nil || u.Username != "root" {
		t.Fatalf("CurrentUser: %+v err=%+v", u, err)
	}
	if _, err := svc.CurrentUser(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("CurrentUser missing: %+v", err)
	}
	if u, err := svc.FindByID(ctx, "u-root"); err != nil || u.Role != "admin" {
		t.Fatalf("FindByID: %+v err=%+v", u, err)
	}
	if all, err := svc.FindAll(ctx); err != nil || len(all) != 1 {
		t.Fatalf("FindAll: %+v err=%+v", all, err)
	}

	// UpdateCurrentUserEmail
	if _, err := svc.UpdateCurrentUserEmail(ctx, "u-root", "bad-email"); err == nil || err.Code != "INVALID_EMAIL" {
		t.Fatalf("bad email: %+v", err)
	}
	stub.emailUsed = true
	if _, err := svc.UpdateCurrentUserEmail(ctx, "u-root", "taken@example.com"); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("taken email: %+v", err)
	}
	stub.emailUsed = false
	if u, err := svc.UpdateCurrentUserEmail(ctx, "u-root", "new@example.com"); err != nil || u.Email != "new@example.com" {
		t.Fatalf("UpdateCurrentUserEmail: %+v err=%+v", u, err)
	}

	// Create validation, role resolution (by ID, by slug, default), duplicate, success
	if _, err := svc.Create(ctx, CreateInput{Username: "bad name"}, "admin"); err == nil || err.Code != "INVALID_USERNAME" {
		t.Fatalf("bad username: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Username: "alice", Email: "bad"}, "admin"); err == nil || err.Code != "INVALID_EMAIL" {
		t.Fatalf("bad email: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Username: "alice", Email: "a@b.com", Password: "123"}, "admin"); err == nil || err.Code != "WEAK_PASSWORD" {
		t.Fatalf("weak pw: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Username: "alice", Email: "a@b.com", Password: "StrongPass123", RoleID: "nope"}, "admin"); err == nil || err.Code != "INVALID_ROLE" {
		t.Fatalf("bad roleId: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Username: "alice", Email: "a@b.com", Password: "StrongPass123", Role: "nope"}, "admin"); err == nil || err.Code != "INVALID_ROLE" {
		t.Fatalf("bad role slug: %+v", err)
	}
	stub.userExists = true
	if _, err := svc.Create(ctx, CreateInput{Username: "alice", Email: "a@b.com", Password: "StrongPass123", Role: "viewer"}, "admin"); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("duplicate user: %+v", err)
	}
	stub.userExists = false
	created, svcErr := svc.Create(ctx, CreateInput{
		Username: "alice_1", Email: "alice@example.com", Password: "StrongPass123",
		FirstName: "Alice", LastName: "Smith",
	}, "u-root")
	if svcErr != nil || created.Username != "alice_1" || created.Role != "viewer" {
		t.Fatalf("Create default role: %+v err=%+v", created, svcErr)
	}

	// Update validation & success
	if _, err := svc.Update(ctx, "missing", UpdateInput{}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Update missing: %+v", err)
	}
	if _, err := svc.Update(ctx, created.ID, UpdateInput{}); err == nil || err.Code != "NO_UPDATES" {
		t.Fatalf("Update empty: %+v", err)
	}
	if _, err := svc.Update(ctx, created.ID, UpdateInput{Username: "bad name"}); err == nil || err.Code != "INVALID_USERNAME" {
		t.Fatalf("Update bad username: %+v", err)
	}
	stub.nameUsed = true
	if _, err := svc.Update(ctx, created.ID, UpdateInput{Username: "taken_name"}); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("Update taken username: %+v", err)
	}
	stub.nameUsed = false
	if _, err := svc.Update(ctx, created.ID, UpdateInput{
		Username: "alice_2", Email: "alice2@example.com", Password: "NewStrongPass123",
		FirstName: &fn, HasFirstName: true, LastName: &ln, HasLastName: true,
		Role: "admin", Permissions: []string{"servers.read"}, IsActive: &active,
	}); err != nil {
		t.Fatalf("Update full: %+v", err)
	}

	// ChangePassword
	if err := svc.ChangePassword(ctx, "u-root", "OldPass123!", "short"); err == nil || err.Code != "WEAK_PASSWORD" {
		t.Fatalf("ChangePassword weak: %+v", err)
	}
	if err := svc.ChangePassword(ctx, "u-root", "WrongOld!", "NewStrong123!"); err == nil || err.Code != "INVALID_PASSWORD" {
		t.Fatalf("ChangePassword wrong current: %+v", err)
	}
	if err := svc.ChangePassword(ctx, "u-root", "OldPass123!", "NewStrong123!"); err != nil {
		t.Fatalf("ChangePassword valid: %+v", err)
	}

	// Delete: self-delete, protected first admin, missing, then valid custom user
	if _, err := svc.Delete(ctx, "u-root", "u-root"); err == nil || err.Code != "SELF_DELETE" {
		t.Fatalf("Delete self: %+v", err)
	}
	if _, err := svc.Delete(ctx, "u-root", "other"); err == nil || err.Code != "PROTECTED_USER" {
		t.Fatalf("Delete protected root: %+v", err)
	}
	if _, err := svc.Delete(ctx, "missing", "u-root"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Delete missing: %+v", err)
	}
	if name, err := svc.Delete(ctx, created.ID, "u-root"); err != nil || name != "alice_1" {
		t.Fatalf("Delete valid: name=%q err=%+v", name, err)
	}

	// Ownership reassignment runs before the user is removed, so if it fails the
	// account must stay intact rather than be deleted with its servers orphaned.
	stub.users["u-keep"] = db.User{
		ID: "u-keep", Username: "keep", Email: "keep@example.com",
		PasswordHash: "x", RoleID: &viewerRole, IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
	stub.listOwnedErr = true
	if _, err := svc.Delete(ctx, "u-keep", "u-root"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete with reassignment failure: %+v", err)
	}
	if _, ok := stub.users["u-keep"]; !ok {
		t.Fatal("user must remain when ownership reassignment fails")
	}
}
