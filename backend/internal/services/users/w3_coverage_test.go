package users

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil/redistest"
)

type w3UserPgResult struct {
	fields []pgproto3.FieldDescription
	rows   [][][]byte
	tag    string
	errMsg string
}

func w3UserStructToPgResult(v any) w3UserPgResult {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	rt := rv.Type()
	fields := make([]pgproto3.FieldDescription, rt.NumField())
	row := make([][]byte, rt.NumField())
	timeType := reflect.TypeOf(time.Time{})

	for i := 0; i < rt.NumField(); i++ {
		f := rv.Field(i)
		ft := rt.Field(i).Type
		oid := uint32(25)
		var val []byte
		isPtr := ft.Kind() == reflect.Ptr
		elemType := ft
		if isPtr {
			elemType = ft.Elem()
		}
		switch {
		case elemType == timeType:
			oid = 1184
		case elemType.Kind() == reflect.Bool:
			oid = 16
		case elemType.Kind() == reflect.Int32:
			oid = 23
		case elemType.Kind() == reflect.Int64:
			oid = 20
		}
		if !isPtr || !f.IsNil() {
			fv := f
			if isPtr {
				fv = f.Elem()
			}
			switch {
			case elemType == timeType:
				t := fv.Interface().(time.Time)
				if t.IsZero() {
					t = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
				}
				val = []byte(t.UTC().Format("2006-01-02 15:04:05.999999Z07:00"))
			case elemType.Kind() == reflect.Bool:
				if fv.Bool() {
					val = []byte("t")
				} else {
					val = []byte("f")
				}
			case elemType.Kind() == reflect.Int32 || elemType.Kind() == reflect.Int64:
				val = []byte(strconv.FormatInt(fv.Int(), 10))
			case elemType.Kind() == reflect.Slice && elemType.Elem().Kind() == reflect.Uint8:
				val = fv.Bytes()
			default:
				val = []byte(fmt.Sprint(fv.Interface()))
			}
		}
		fields[i] = pgproto3.FieldDescription{
			Name:        []byte(strings.ToLower(rt.Field(i).Name)),
			DataTypeOID: oid,
			Format:      0,
		}
		row[i] = val
	}
	return w3UserPgResult{fields: fields, rows: [][][]byte{row}, tag: "SELECT 1"}
}

func startW3UserFakePgPool(t *testing.T, handler func(sql string) w3UserPgResult) *pgxpool.Pool {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				b := pgproto3.NewBackend(c, c)
				for {
					msg, err := b.ReceiveStartupMessage()
					if err != nil {
						return
					}
					if _, ok := msg.(*pgproto3.SSLRequest); ok {
						_, _ = c.Write([]byte{'N'})
						continue
					}
					break
				}
				b.Send(&pgproto3.AuthenticationOk{})
				b.Send(&pgproto3.ParameterStatus{Name: "server_encoding", Value: "UTF8"})
				b.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
				b.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
				b.Send(&pgproto3.ParameterStatus{Name: "DateStyle", Value: "ISO, MDY"})
				b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				if err := b.Flush(); err != nil {
					return
				}
				txStatus := byte('I')
				for {
					msg, err := b.Receive()
					if err != nil {
						return
					}
					switch m := msg.(type) {
					case *pgproto3.Terminate:
						return
					case *pgproto3.Query:
						upper := strings.ToUpper(strings.TrimSpace(m.String))
						switch {
						case strings.HasPrefix(upper, "BEGIN"):
							txStatus = 'T'
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("BEGIN")})
						case strings.HasPrefix(upper, "COMMIT"):
							txStatus = 'I'
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("COMMIT")})
						case strings.HasPrefix(upper, "ROLLBACK"):
							txStatus = 'I'
							b.Send(&pgproto3.CommandComplete{CommandTag: []byte("ROLLBACK")})
						default:
							res := handler(m.String)
							if res.errMsg != "" {
								b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "P0001", Message: res.errMsg})
							} else {
								if len(res.fields) > 0 {
									b.Send(&pgproto3.RowDescription{Fields: res.fields})
									for _, r := range res.rows {
										b.Send(&pgproto3.DataRow{Values: r})
									}
								}
								tag := res.tag
								if tag == "" {
									tag = "OK"
								}
								b.Send(&pgproto3.CommandComplete{CommandTag: []byte(tag)})
							}
						}
						b.Send(&pgproto3.ReadyForQuery{TxStatus: txStatus})
						if err := b.Flush(); err != nil {
							return
						}
					}
				}
			}(conn)
		}
	}()

	cfg, err := pgxpool.ParseConfig("postgres://test@" + ln.Addr().String() + "/test?sslmode=disable")
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_ = ln.Close()
		<-done
	})
	return pool
}

type w3UserStubDB struct {
	uStubDB
	errBySQL    map[string]error
	failNth     map[string]int
	counts      map[string]int
	rolesRows   []db.Role
	usersList   []db.ListUsersWithRoleRow
	firstUserID string
	emailInUse  bool
	userInUse   bool
	existsFlag  bool
}

func (d *w3UserStubDB) matchErr(sql string) error {
	for sub, err := range d.errBySQL {
		if err != nil && strings.Contains(sql, sub) {
			if d.failNth != nil {
				if want, ok := d.failNth[sub]; ok {
					if d.counts == nil {
						d.counts = map[string]int{}
					}
					d.counts[sub]++
					if d.counts[sub] != want {
						continue
					}
				}
			}
			return err
		}
	}
	return nil
}

func (d *w3UserStubDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if err := d.matchErr(sql); err != nil {
		return pgconn.CommandTag{}, err
	}
	return d.uStubDB.Exec(ctx, sql, args...)
}

func (d *w3UserStubDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := d.matchErr(sql); err != nil {
		return nil, err
	}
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
		return &uRows{items: toAny(d.rolesRows)}, nil
	case strings.Contains(sql, "ListUsersWithRole"):
		return &uRows{items: toAny(d.usersList)}, nil
	}
	return d.uStubDB.Query(ctx, sql, args...)
}

func (d *w3UserStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := d.matchErr(sql); err != nil {
		return uRow{scan: func(...any) error { return err }}
	}
	switch {
	case strings.Contains(sql, "EmailInUseByOther"):
		return uRow{scan: func(dest ...any) error { *dest[0].(*bool) = d.emailInUse; return nil }}
	case strings.Contains(sql, "UsernameInUseByOther"):
		return uRow{scan: func(dest ...any) error { *dest[0].(*bool) = d.userInUse; return nil }}
	case strings.Contains(sql, "UsernameOrEmailExists"):
		return uRow{scan: func(dest ...any) error { *dest[0].(*bool) = d.existsFlag; return nil }}
	case strings.Contains(sql, "GetFirstUserID"):
		if d.firstUserID == "" {
			return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return uRow{scan: func(dest ...any) error { *dest[0].(*string) = d.firstUserID; return nil }}
	case strings.Contains(sql, "CreateUser"):
		u := db.User{
			ID: args[0].(string), Username: args[1].(string), Email: args[2].(string),
			PasswordHash: args[3].(string), FirstName: args[4].(*string), LastName: args[5].(*string),
			RoleID: args[6].(*string), Permissions: args[7].([]byte), IsActive: true,
			CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		return uRow{scan: func(dest ...any) error { return scanUserStruct(u, dest) }}
	case strings.Contains(sql, "UpdateUser"):
		id := "u1"
		if len(args) > 0 {
			if s, ok := args[len(args)-1].(string); ok {
				id = s
			}
		}
		u := db.User{ID: id, Username: "updated", Email: "u@example.com", Permissions: []byte("[]"), IsActive: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
		return uRow{scan: func(dest ...any) error { return scanUserStruct(u, dest) }}
	}
	return d.uStubDB.QueryRow(ctx, sql, args...)
}

func TestW3RefreshRotationAndSessionErrors(t *testing.T) {
	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	roleID := "r-admin"
	now := time.Now().UTC()
	alice := db.User{
		ID: "u1", Username: "alice", Email: "alice@example.com",
		RoleID: &roleID, Permissions: []byte(`[]`), IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}

	rawTok := "raw-refresh-token"
	stub := &w3UserStubDB{
		uStubDB: uStubDB{
			usersByID: map[string]db.User{"u1": alice},
			tokensByHash: map[string]db.RefreshToken{
				hashRefreshToken(rawTok): {
					ID: "rt-1", Token: hashRefreshToken(rawTok), UserID: "u1",
					FamilyID: "fam-1", ExpiresAt: now.Add(time.Hour), IsRevoked: false,
				},
			},
			revokeCount: 1,
		},
		rolesRows: []db.Role{{ID: roleID, Slug: "admin", Name: "Admin", Color: "#000", Permissions: []byte(`["*"]`), Hierarchy: 100}},
	}

	claimMode := "ok"
	revokeAllErr := false
	pool := startW3UserFakePgPool(t, func(sql string) w3UserPgResult {
		switch {
		case strings.Contains(sql, "RevokeAllUserTokens"):
			if revokeAllErr {
				return w3UserPgResult{errMsg: "revoke all failed"}
			}
			return w3UserPgResult{tag: "UPDATE 1"}
		case strings.Contains(sql, "ClaimRefreshToken"):
			switch claimMode {
			case "zero":
				return w3UserPgResult{tag: "UPDATE 0"}
			case "err":
				return w3UserPgResult{errMsg: "claim failed"}
			default:
				return w3UserPgResult{tag: "UPDATE 1"}
			}
		case strings.Contains(sql, "RevokeTokenFamily"):
			if claimMode == "revoke_err" {
				return w3UserPgResult{errMsg: "revoke family failed"}
			}
			return w3UserPgResult{tag: "UPDATE 1"}
		case strings.Contains(sql, "CreateRefreshToken"):
			if claimMode == "create_err" {
				return w3UserPgResult{errMsg: "create token failed"}
			}
			return w3UserStructToPgResult(db.RefreshToken{
				ID: "rt-2", Token: "h2", UserID: "u1", FamilyID: "fam-1",
				ExpiresAt: now.Add(time.Hour), LastUsedAt: now, CreatedAt: now,
			})
		}
		return w3UserPgResult{tag: "OK"}
	})

	st := &store.Store{Pool: pool, Queries: db.New(stub)}
	roleSvc := roles.NewService(st)
	cfg := &config.Config{}
	cfg.JWT.Secret = "unit-test-jwt-secret-32-chars-min"
	cfg.JWT.ExpiresIn = "15m"
	cfg.Security.BcryptRounds = bcrypt.MinCost
	svc := NewService(st, rdb, cfg, roleSvc, settings.NewService(st, cfg), nil)
	ctx := context.Background()

	// 1. Atomic rotation happy path.
	res, svcErr := svc.RefreshAccessToken(ctx, rawTok)
	if svcErr != nil || res.AccessToken == "" || res.RefreshToken == "" {
		t.Fatalf("RefreshAccessToken success failed: res=%+v err=%+v", res, svcErr)
	}

	// 2. Atomic rotation replay race (ClaimRefreshToken returns 0 -> revokes family -> TOKEN_REPLAY_DETECTED).
	claimMode = "zero"
	if _, err := svc.RefreshAccessToken(ctx, rawTok); err == nil || err.Code != "TOKEN_REPLAY_DETECTED" {
		t.Fatalf("replay race expected TOKEN_REPLAY_DETECTED, got %+v", err)
	}

	// 3. Atomic rotation error branches inside tx.
	claimMode = "err"
	if _, err := svc.RefreshAccessToken(ctx, rawTok); err == nil || err.Code != "REFRESH_TOKEN_ERROR" {
		t.Fatalf("claim err: %+v", err)
	}
	claimMode = "create_err"
	if _, err := svc.RefreshAccessToken(ctx, rawTok); err == nil || err.Code != "REFRESH_TOKEN_ERROR" {
		t.Fatalf("create err: %+v", err)
	}
	// RevokeTokenFamily error when claimed==0.
	claimMode = "zero"
	poolRevErr := startW3UserFakePgPool(t, func(sql string) w3UserPgResult {
		if strings.Contains(sql, "ClaimRefreshToken") {
			return w3UserPgResult{tag: "UPDATE 0"}
		}
		if strings.Contains(sql, "RevokeTokenFamily") {
			return w3UserPgResult{errMsg: "revoke err"}
		}
		return w3UserPgResult{tag: "OK"}
	})
	svcRevErr := NewService(&store.Store{Pool: poolRevErr, Queries: db.New(stub)}, rdb, cfg, roleSvc, settings.NewService(st, cfg), nil)
	if _, err := svcRevErr.RefreshAccessToken(ctx, rawTok); err == nil || err.Code != "REFRESH_TOKEN_ERROR" {
		t.Fatalf("revoke family err: %+v", err)
	}

	// 4. RefreshAccessToken DB error branches.
	dbErr := errors.New("db down")
	stub.errBySQL = map[string]error{"GetRefreshTokenByToken": dbErr}
	if _, err := svc.RefreshAccessToken(ctx, rawTok); err == nil || err.Code != "REFRESH_TOKEN_ERROR" {
		t.Fatalf("get token err: %+v", err)
	}
	stub.tokensByHash[hashRefreshToken("rev-err")] = db.RefreshToken{ID: "r2", UserID: "u1", FamilyID: "f2", IsRevoked: true}
	stub.errBySQL = map[string]error{"RevokeTokenFamily": dbErr}
	if _, err := svc.RefreshAccessToken(ctx, "rev-err"); err == nil || err.Code != "REFRESH_TOKEN_ERROR" {
		t.Fatalf("isRevoked revoke err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetUserByID": dbErr}
	if _, err := svc.RefreshAccessToken(ctx, rawTok); err == nil || err.Code != "REFRESH_TOKEN_ERROR" {
		t.Fatalf("get user err: %+v", err)
	}
	// roleForUser / signAccessTokenFor errors using uncached roles.Service with failing ListRoles.
	stub.errBySQL = map[string]error{"ListRoles": dbErr}
	freshRoleSvc := roles.NewService(st)
	svcRoleErr := NewService(st, rdb, cfg, freshRoleSvc, settings.NewService(st, cfg), nil)
	if _, err := svcRoleErr.RefreshAccessToken(ctx, rawTok); err == nil || err.Code != "REFRESH_TOKEN_ERROR" {
		t.Fatalf("roleForUser err in Refresh: %+v", err)
	}
	if _, err := svcRoleErr.CreateSession(ctx, "u1", "UA", "203.0.113.1", false); err == nil || err.Code != "CREATE_SESSION_ERROR" {
		t.Fatalf("roleForUser err in CreateSession: %+v", err)
	}
	// User with nil RoleID reaches signAccessTokenFor -> EffectivePermissions error.
	stub.usersByID["u-norole"] = db.User{ID: "u-norole", Username: "nr", Email: "nr@example.com", RoleID: nil, IsActive: true}
	stub.tokensByHash[hashRefreshToken("nr-tok")] = db.RefreshToken{ID: "rt-nr", UserID: "u-norole", FamilyID: "fnr", ExpiresAt: now.Add(time.Hour)}
	if _, err := svcRoleErr.RefreshAccessToken(ctx, "nr-tok"); err == nil || err.Code != "REFRESH_TOKEN_ERROR" {
		t.Fatalf("signAccessTokenFor err in Refresh: %+v", err)
	}
	if _, err := svcRoleErr.CreateSession(ctx, "u-norole", "", "", false); err == nil || err.Code != "CREATE_SESSION_ERROR" {
		t.Fatalf("signAccessTokenFor err in CreateSession: %+v", err)
	}

	// CreateSession error branches: not found, GetUserByID err, CreateRefreshToken err, UpdateUserLastLogin err.
	stub.errBySQL = nil
	if _, err := svc.CreateSession(ctx, "missing", "", "", false); err == nil || err.Code != "USER_NOT_FOUND" {
		t.Fatalf("CreateSession missing: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetUserByID": dbErr}
	if _, err := svc.CreateSession(ctx, "u1", "", "", false); err == nil || err.Code != "CREATE_SESSION_ERROR" {
		t.Fatalf("CreateSession get user err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CreateRefreshToken": dbErr}
	if _, err := svc.CreateSession(ctx, "u1", "", "", false); err == nil || err.Code != "CREATE_SESSION_ERROR" {
		t.Fatalf("CreateSession create token err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateUserLastLogin": dbErr}
	if _, err := svc.CreateSession(ctx, "u1", "", "", false); err == nil || err.Code != "CREATE_SESSION_ERROR" {
		t.Fatalf("CreateSession last login err: %+v", err)
	}

	// Sessions, RevokeToken, RevokeSession, RevokeAllSessions DB error branches.
	stub.errBySQL = map[string]error{"ListUserSessions": dbErr}
	if _, err := svc.Sessions(ctx, "u1"); err == nil || err.Code != "FETCH_SESSIONS_ERROR" {
		t.Fatalf("Sessions err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetRefreshTokenByToken": dbErr}
	if err := svc.RevokeToken(ctx, "x"); err == nil || err.Code != "REVOKE_TOKEN_ERROR" {
		t.Fatalf("RevokeToken err: %+v", err)
	}
	stub.errBySQL = map[string]error{"RevokeSessionByIDAndUser": dbErr}
	if err := svc.RevokeSession(ctx, "s1", "u1"); err == nil || err.Code != "REVOKE_SESSION_ERROR" {
		t.Fatalf("RevokeSession err: %+v", err)
	}
	stub.errBySQL = nil
	revokeAllErr = true
	if err := svc.RevokeAllSessions(ctx, "u1"); err == nil || err.Code != "REVOKE_ALL_SESSIONS_ERROR" {
		t.Fatalf("RevokeAllSessions err: %+v", err)
	}
	revokeAllErr = false
}

func TestW3UsersCRUDLoginAPIKeysAndAvatarsErrors(t *testing.T) {
	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	pwHash, err := bcrypt.GenerateFromPassword([]byte("SecretPass123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	backupHash, err := bcrypt.GenerateFromPassword([]byte("BACKUP99"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := auth.NewTOTPCipher("test-totp-secret-key-at-least-32-chars")
	if err != nil {
		t.Fatal(err)
	}
	encSecret, err := cipher.Encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}

	roleID := "r-admin"
	oldAvatar := "/uploads/avatars/prev.png"
	badCipher := "not-valid-cipher"
	now := time.Now().UTC()

	stub := &w3UserStubDB{
		uStubDB: uStubDB{
			usersByID: map[string]db.User{
				"u1": {ID: "u1", Username: "alice", Email: "alice@example.com", PasswordHash: string(pwHash), RoleID: &roleID, AvatarUrl: &oldAvatar, Permissions: []byte("[]"), IsActive: true, CreatedAt: now, UpdatedAt: now},
				"u2": {ID: "u2", Username: "bob", Email: "bob@example.com", PasswordHash: string(pwHash), RoleID: &roleID, TwoFactorEnabled: true, TwoFactorSecret: &encSecret, TwoFactorBackupCodes: common.StringsToJSON([]string{string(backupHash)}), Permissions: []byte("[]"), IsActive: true},
				"u3": {ID: "u3", Username: "bad2fa", Email: "b@example.com", TwoFactorSecret: &badCipher, Permissions: []byte("[]"), IsActive: true},
			},
			loginByName: map[string]db.GetUserWithRoleByLoginRow{
				"alice": {ID: "u1", Username: "alice", Email: "alice@example.com", PasswordHash: string(pwHash), IsActive: true, RoleID: &roleID},
			},
			apiKeyByID: map[string]db.ApiKey{"ak-1": {ID: "ak-1", Name: "Key", UserID: "u1"}},
		},
		rolesRows: []db.Role{
			{ID: roleID, Slug: "admin", Name: "Admin", Color: "#000", Permissions: []byte(`["*"]`), Hierarchy: 100, IsDefault: true},
		},
		usersList: []db.ListUsersWithRoleRow{
			{ID: "u1", Username: "alice", Email: "alice@example.com", RoleID: &roleID, Permissions: []byte("[]"), IsActive: true},
		},
		firstUserID: "u-first",
	}

	st := &store.Store{Queries: db.New(stub)}
	cfg := &config.Config{}
	cfg.JWT.Secret = "unit-test-jwt-secret-32-chars-min"
	cfg.JWT.ExpiresIn = "15m"
	cfg.Security.BcryptRounds = bcrypt.MinCost
	svc := NewService(st, rdb, cfg, roles.NewService(st), settings.NewService(st, cfg), cipher)
	ctx := context.Background()
	dbErr := errors.New("db fail")

	// API keys DB error branches
	stub.errBySQL = map[string]error{"ListAPIKeysByUser": dbErr}
	if _, err := svc.APIKeys(ctx, "u1"); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("APIKeys err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CreateAPIKey": dbErr}
	if _, err := svc.CreateAPIKey(ctx, "u1", "k", []string{"servers.read"}, nil); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("CreateAPIKey err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetAPIKeyByIDAndUser": dbErr}
	if _, err := svc.DeleteAPIKey(ctx, "u1", "ak-1"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("DeleteAPIKey get err: %+v", err)
	}
	stub.errBySQL = map[string]error{"DeleteAPIKey": dbErr}
	if _, err := svc.DeleteAPIKey(ctx, "u1", "ak-1"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("DeleteAPIKey del err: %+v", err)
	}
	stub.errBySQL = nil

	// Avatar edge cases & errors
	tmpDir := t.TempDir()
	t.Setenv("AELION_DATA_DIR", tmpDir)
	svc.DeleteAvatarFile("")
	// Non-empty directory at target path triggers non-ENOENT error branch in DeleteAvatarFile.
	dirAsAvatar := filepath.Join(AvatarsDir(), "dir-avatar")
	if err := os.MkdirAll(filepath.Join(dirAsAvatar, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	svc.DeleteAvatarFile("dir-avatar")
	// Prev avatar exists and gets cleaned up on UploadAvatar.
	if err := os.WriteFile(filepath.Join(AvatarsDir(), "prev.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.UploadAvatar(ctx, "u1", ""); err == nil || err.Code != "UPLOAD_ERROR" {
		t.Fatalf("UploadAvatar empty filename: %+v", err)
	}
	if url, _, err := svc.UploadAvatar(ctx, "u1", "new.png"); err != nil || url != "/uploads/avatars/new.png" {
		t.Fatalf("UploadAvatar replace old: url=%q err=%+v", url, err)
	}
	stub.errBySQL = map[string]error{"GetUserByID": dbErr}
	if _, _, err := svc.UploadAvatar(ctx, "u1", "a.png"); err == nil || err.Code != "UPLOAD_ERROR" {
		t.Fatalf("UploadAvatar get user err: %+v", err)
	}
	if _, err := svc.DeleteAvatar(ctx, "u1"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("DeleteAvatar get user err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateUserAvatar": dbErr}
	if _, _, err := svc.UploadAvatar(ctx, "u1", "a.png"); err == nil || err.Code != "UPLOAD_ERROR" {
		t.Fatalf("UploadAvatar update err: %+v", err)
	}
	if _, err := svc.DeleteAvatar(ctx, "u1"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("DeleteAvatar update err: %+v", err)
	}
	// CurrentUser fails on 2nd GetUserByID inside UploadAvatar / DeleteAvatar (both ErrNoRows and generic DB error).
	stub.errBySQL = map[string]error{"GetUserByID": pgx.ErrNoRows}
	stub.failNth = map[string]int{"GetUserByID": 2}
	stub.counts = nil
	if _, _, err := svc.UploadAvatar(ctx, "u1", "a.png"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("UploadAvatar CurrentUser NOT_FOUND: %+v", err)
	}
	stub.counts = nil
	if _, err := svc.DeleteAvatar(ctx, "u1"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("DeleteAvatar CurrentUser NOT_FOUND: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetUserByID": dbErr}
	stub.counts = nil
	if _, _, err := svc.UploadAvatar(ctx, "u1", "a.png"); err == nil || err.Code != "UPLOAD_ERROR" {
		t.Fatalf("UploadAvatar CurrentUser DB err: %+v", err)
	}
	stub.counts = nil
	u1 := stub.usersByID["u1"]
	u1.AvatarUrl = &oldAvatar
	stub.usersByID["u1"] = u1
	if _, err := svc.DeleteAvatar(ctx, "u1"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("DeleteAvatar CurrentUser DB err: %+v", err)
	}
	stub.errBySQL = nil
	stub.failNth = nil

	// ValidateAndStoreAvatar: >1024 byte PNG with suspicious content in head, plus unwritable dir (file blocking MkdirAll).
	if verifyAvatarSignature([]byte{0x00}, "image/unknown") {
		t.Fatal("unknown mime should not verify")
	}
	largeBad := append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, []byte("<script>alert(1)</script>")...)
	largeBad = append(largeBad, make([]byte, 1200)...)
	if _, err := ValidateAndStoreAvatar("image/png", "pic.png", largeBad); err == nil || err.Code != "INVALID_FILE" {
		t.Fatalf("large suspicious PNG: %+v", err)
	}
	blockingFile := filepath.Join(tmpDir, "not-a-dir")
	if err := os.WriteFile(blockingFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_DATA_DIR", blockingFile)
	goodPNG := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x01}
	if _, err := ValidateAndStoreAvatar("image/png", "pic.png", goodPNG); err == nil || err.Code != "UPLOAD_ERROR" {
		t.Fatalf("unwritable avatars dir: %+v", err)
	}
	t.Setenv("AELION_DATA_DIR", tmpDir)

	// CRUD error & edge branches
	if _, err := svc.CurrentUser(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("CurrentUser missing: %+v", err)
	}
	if _, err := svc.FindByID(ctx, "u1"); err != nil {
		t.Fatalf("FindByID ok: %+v", err)
	}
	if _, err := svc.FindByID(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("FindByID missing: %+v", err)
	}
	if _, err := svc.UpdateCurrentUserEmail(ctx, "u1", "bad-email"); err == nil || err.Code != "INVALID_EMAIL" {
		t.Fatalf("UpdateCurrentUserEmail invalid: %+v", err)
	}
	stub.emailInUse = true
	if _, err := svc.UpdateCurrentUserEmail(ctx, "u1", "taken@example.com"); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("UpdateCurrentUserEmail conflict: %+v", err)
	}
	stub.emailInUse = false
	if _, err := svc.UpdateCurrentUserEmail(ctx, "u1", "new@example.com"); err != nil {
		t.Fatalf("UpdateCurrentUserEmail ok: %+v", err)
	}
	if list, err := svc.FindAll(ctx); err != nil || len(list) != 1 {
		t.Fatalf("FindAll ok: %+v %+v", list, err)
	}

	// Create/Update/Delete/ChangePassword error branches
	fn := "Alice"
	ln := "Smith"
	if _, err := svc.Create(ctx, CreateInput{Username: "newusr", Email: "newusr@example.com", Password: "ValidPassword123!", FirstName: fn, LastName: ln, RoleID: roleID}, "admin"); err != nil {
		t.Fatalf("Create with names & RoleID: %+v", err)
	}
	if _, err := svc.Update(ctx, "u1", UpdateInput{HasFirstName: true, FirstName: &fn, HasLastName: true, LastName: &ln, Role: "admin"}); err != nil {
		t.Fatalf("Update names & Role slug: %+v", err)
	}
	if _, err := svc.Update(ctx, "u1", UpdateInput{RoleID: "missing-role"}); err == nil || err.Code != "INVALID_ROLE" {
		t.Fatalf("Update bad roleId: %+v", err)
	}
	if _, err := svc.Update(ctx, "u1", UpdateInput{Role: "missing-slug"}); err == nil || err.Code != "INVALID_ROLE" {
		t.Fatalf("Update bad role slug: %+v", err)
	}
	if err := svc.ChangePassword(ctx, "missing", "SecretPass123!", "NewValidPass123!"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ChangePassword missing: %+v", err)
	}
	if err := svc.ChangePassword(ctx, "u1", "WrongPass!", "NewValidPass123!"); err == nil || err.Code != "INVALID_PASSWORD" {
		t.Fatalf("ChangePassword wrong current: %+v", err)
	}

	// DB errors on CRUD methods
	stub.errBySQL = map[string]error{"GetUserByID": dbErr}
	if _, err := svc.CurrentUser(ctx, "u1"); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("CurrentUser db err: %+v", err)
	}
	if _, err := svc.FindByID(ctx, "u1"); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindByID db err: %+v", err)
	}
	if _, err := svc.Update(ctx, "u1", UpdateInput{Username: "bob2"}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update get err: %+v", err)
	}
	if _, err := svc.Delete(ctx, "u1", "other"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete get err: %+v", err)
	}
	if err := svc.ChangePassword(ctx, "u1", "SecretPass123!", "NewValidPass123!"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("ChangePassword get err: %+v", err)
	}
	stub.errBySQL = map[string]error{"EmailInUseByOther": dbErr}
	if _, err := svc.UpdateCurrentUserEmail(ctx, "u1", "x@example.com"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("UpdateCurrentUserEmail check err: %+v", err)
	}
	if _, err := svc.Update(ctx, "u1", UpdateInput{Email: "x@example.com"}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update email check err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateUserEmail": dbErr}
	if _, err := svc.UpdateCurrentUserEmail(ctx, "u1", "x@example.com"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("UpdateCurrentUserEmail save err: %+v", err)
	}
	stub.errBySQL = map[string]error{"ListUsersWithRole": dbErr}
	if _, err := svc.FindAll(ctx); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindAll list err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UsernameOrEmailExists": dbErr}
	if _, err := svc.Create(ctx, CreateInput{Username: "newusr2", Email: "newusr2@example.com", Password: "ValidPassword123!"}, "admin"); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create exists err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CreateUser": dbErr}
	if _, err := svc.Create(ctx, CreateInput{Username: "newusr2", Email: "newusr2@example.com", Password: "ValidPassword123!"}, "admin"); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create insert err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UsernameInUseByOther": dbErr}
	if _, err := svc.Update(ctx, "u1", UpdateInput{Username: "different"}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update username check err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateUser": dbErr}
	if _, err := svc.Update(ctx, "u1", UpdateInput{Username: "different"}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update save err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetFirstUserID": dbErr}
	if _, err := svc.Delete(ctx, "u1", "other"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete first user err: %+v", err)
	}
	stub.errBySQL = map[string]error{"DeleteUser": dbErr}
	if _, err := svc.Delete(ctx, "u1", "other"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete exec err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateUserPasswordHash": dbErr}
	if err := svc.ChangePassword(ctx, "u1", "SecretPass123!", "NewValidPass123!"); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("ChangePassword save err: %+v", err)
	}

	// Roles lookup error branches (fresh uncached roles.Service + failing ListRoles).
	stub.errBySQL = map[string]error{"ListRoles": dbErr}
	badRoleSvc := NewService(st, rdb, cfg, roles.NewService(st), settings.NewService(st, cfg), cipher)
	if _, err := badRoleSvc.CurrentUser(ctx, "u1"); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("CurrentUser role err: %+v", err)
	}
	if _, err := badRoleSvc.FindByID(ctx, "u1"); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindByID role err: %+v", err)
	}
	if _, err := badRoleSvc.FindAll(ctx); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindAll roles.All err: %+v", err)
	}
	if _, err := badRoleSvc.Create(ctx, CreateInput{Username: "newusr3", Email: "n3@example.com", Password: "ValidPassword123!", RoleID: roleID}, "admin"); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create roles.ByID err: %+v", err)
	}
	if _, err := badRoleSvc.Create(ctx, CreateInput{Username: "newusr3", Email: "n3@example.com", Password: "ValidPassword123!", Role: "admin"}, "admin"); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create roles.BySlug err: %+v", err)
	}
	if _, err := badRoleSvc.Create(ctx, CreateInput{Username: "newusr3", Email: "n3@example.com", Password: "ValidPassword123!"}, "admin"); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create roles.Default err: %+v", err)
	}
	if _, err := badRoleSvc.Update(ctx, "u1", UpdateInput{RoleID: roleID}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update roles.ByID err: %+v", err)
	}
	if _, err := badRoleSvc.Update(ctx, "u1", UpdateInput{Role: "admin"}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update roles.BySlug err: %+v", err)
	}
	stub.errBySQL = nil

	// Login & 2FA remaining branches: enforced2FA=true, DB error, backup code consume DB error, bad cipher decrypt, Redis errors.
	stub.enforced2FA = true
	resEnforced, errEnf := svc.Login(ctx, "alice", "SecretPass123!", "", "", false)
	if errEnf != nil || resEnforced.Challenge == nil || !resEnforced.Challenge.RequiresTwoFactor {
		t.Fatalf("enforced 2FA login: %+v %+v", resEnforced, errEnf)
	}
	stub.enforced2FA = false

	stub.errBySQL = map[string]error{"GetUserWithRoleByLogin": dbErr}
	if _, err := svc.Login(ctx, "alice", "SecretPass123!", "", "", false); err == nil || err.Code != "LOGIN_ERROR" {
		t.Fatalf("Login db err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateTwoFactorBackupCodes": dbErr}
	if svc.checkBackupCode(ctx, stub.usersByID["u2"], "BACKUP99") {
		t.Fatal("expected checkBackupCode false when DB update fails")
	}
	if svc.checkBackupCode(ctx, stub.usersByID["u1"], "BACKUP99") {
		t.Fatal("expected checkBackupCode false when nil backup codes")
	}
	stub.errBySQL = nil

	tokBadCipher, _ := svc.Generate2FAToken(ctx, "u3")
	if _, err := svc.Verify2FA(ctx, tokBadCipher, "123456", "", "", false); err == nil || err.Code != "2FA_ERROR" {
		t.Fatalf("Verify2FA bad cipher: %+v", err)
	}
	tokDbErr, _ := svc.Generate2FAToken(ctx, "u2")
	stub.errBySQL = map[string]error{"GetUserByID": dbErr}
	if _, err := svc.Verify2FA(ctx, tokDbErr, "123456", "", "", false); err == nil || err.Code != "2FA_ERROR" {
		t.Fatalf("Verify2FA get user err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CreateRefreshToken": dbErr}
	if _, err := svc.Login(ctx, "alice", "SecretPass123!", "", "", false); err == nil || err.Code != "CREATE_SESSION_ERROR" {
		t.Fatalf("Login completeLogin err: %+v", err)
	}
	stub.errBySQL = nil

	// Redis down -> Generate2FAToken & Validate2FAToken error branches.
	redistest.TakeDown(t, mr)
	if _, err := svc.Generate2FAToken(ctx, "u1"); err == nil {
		t.Fatal("expected Generate2FAToken error on closed redis")
	}
	if got := svc.Validate2FAToken(ctx, "any"); got != "" {
		t.Fatalf("expected empty userID on closed redis, got %q", got)
	}
}
