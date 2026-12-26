package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type apiKeyAuthRow struct{ scan func(...any) error }

func (r apiKeyAuthRow) Scan(dest ...any) error { return r.scan(dest...) }

type apiKeyAuthStubDB struct {
	keyRow   *db.ApiKey
	keyErr   error
	touchErr error
	userRow  *db.GetUserWithRoleByIDRow
	userErr  error
}

func (s *apiKeyAuthStubDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "TouchAPIKey") && s.touchErr != nil {
		return pgconn.CommandTag{}, s.touchErr
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (s *apiKeyAuthStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, pgx.ErrNoRows
}

func (s *apiKeyAuthStubDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "GetActiveAPIKeyByHash") {
		if s.keyErr != nil || s.keyRow == nil {
			err := s.keyErr
			if err == nil {
				err = pgx.ErrNoRows
			}
			return apiKeyAuthRow{scan: func(...any) error { return err }}
		}
		k := *s.keyRow
		return apiKeyAuthRow{scan: func(dest ...any) error { return scanAuthStruct(k, dest) }}
	}
	if strings.Contains(sql, "GetUserWithRoleByID") {
		if s.userErr != nil || s.userRow == nil {
			err := s.userErr
			if err == nil {
				err = pgx.ErrNoRows
			}
			return apiKeyAuthRow{scan: func(...any) error { return err }}
		}
		u := *s.userRow
		return apiKeyAuthRow{scan: func(dest ...any) error { return scanAuthStruct(u, dest) }}
	}
	return apiKeyAuthRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

func scanAuthStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

func TestAuthenticateAPIKeyHelper(t *testing.T) {
	ctx := context.Background()
	if _, err := AuthenticateAPIKey(ctx, nil, "aelion_abc"); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("nil queries err = %v", err)
	}
	stub := &apiKeyAuthStubDB{}
	q := db.New(stub)
	if _, err := AuthenticateAPIKey(ctx, q, "   "); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("blank header err = %v", err)
	}
	if _, err := AuthenticateAPIKey(ctx, q, "aelion_missing"); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("missing key err = %v", err)
	}

	stub.keyErr = errors.New("db down")
	if _, err := AuthenticateAPIKey(ctx, q, "aelion_abc"); err == nil || errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("expected raw db error, got %v", err)
	}
	stub.keyErr = nil

	stub.keyRow = &db.ApiKey{ID: "k1", UserID: "u1", Permissions: []byte(`["servers.read","legacy"]`)}
	stub.touchErr = errors.New("touch fail")
	if _, err := AuthenticateAPIKey(ctx, q, "aelion_abc"); err == nil {
		t.Fatal("expected touch error")
	}
	stub.touchErr = nil

	stub.userErr = errors.New("user db fail")
	if _, err := AuthenticateAPIKey(ctx, q, "aelion_abc"); err == nil || errors.Is(err, ErrUserInactive) {
		t.Fatalf("expected user db error, got %v", err)
	}
	stub.userErr = nil

	roleSlug := "admin"
	roleID := "r-admin"
	stub.userRow = &db.GetUserWithRoleByIDRow{ID: "u1", Username: "alice", IsActive: false, RoleID: &roleID, RoleSlug: &roleSlug}
	if _, err := AuthenticateAPIKey(ctx, q, "aelion_abc"); !errors.Is(err, ErrUserInactive) {
		t.Fatalf("inactive user err = %v", err)
	}

	stub.userRow.IsActive = true
	p, err := AuthenticateAPIKey(ctx, q, "aelion_abc")
	if err != nil {
		t.Fatalf("valid key err = %v", err)
	}
	if p.Method != MethodAPIKey || p.UserID != "u1" || p.Role != "admin" || p.RoleID != "r-admin" || len(p.Permissions) != 1 || p.Permissions[0] != "servers.read" {
		t.Fatalf("unexpected principal: %+v", p)
	}
}
