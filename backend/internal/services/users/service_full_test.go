package users

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pquerna/otp/totp"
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
)

func scanUserStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type uRow struct{ scan func(...any) error }

func (r uRow) Scan(dest ...any) error { return r.scan(dest...) }

type uRows struct {
	items []any
	idx   int
}

func (r *uRows) Close()                                       {}
func (r *uRows) Err() error                                   { return nil }
func (r *uRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *uRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *uRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *uRows) Scan(dest ...any) error { return scanUserStruct(r.items[r.idx-1], dest) }
func (r *uRows) Values() ([]any, error) { return nil, nil }
func (r *uRows) RawValues() [][]byte    { return nil }
func (r *uRows) Conn() *pgx.Conn        { return nil }

type uStubDB struct {
	usersByID    map[string]db.User
	loginByName  map[string]db.GetUserWithRoleByLoginRow
	tokensByHash map[string]db.RefreshToken
	sessions     []db.RefreshToken
	apiKeys      []db.ApiKey
	apiKeyByID   map[string]db.ApiKey
	enforced2FA  bool
	revokeCount  int64
}

func (d *uStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "UpdateUserAvatar") && len(args) >= 2 {
		if id, ok := args[1].(string); ok {
			if u, exists := d.usersByID[id]; exists {
				u.AvatarUrl = args[0].(*string)
				d.usersByID[id] = u
			}
		} else if id, ok := args[0].(string); ok {
			if u, exists := d.usersByID[id]; exists {
				u.AvatarUrl = args[1].(*string)
				d.usersByID[id] = u
			}
		}
	}
	if strings.Contains(sql, "RevokeRefreshTokenByToken") || strings.Contains(sql, "RevokeSessionByIDAndUser") || strings.Contains(sql, "RevokeTokenFamily") {
		if d.revokeCount == 0 {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		}
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *uStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	toAny := func(slice any) []any {
		rv := reflect.ValueOf(slice)
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out
	}
	switch {
	case strings.Contains(sql, "ListUserSessions"):
		return &uRows{items: toAny(d.sessions)}, nil
	case strings.Contains(sql, "ListAPIKeysByUser"):
		return &uRows{items: toAny(d.apiKeys)}, nil
	default:
		return &uRows{}, nil
	}
}

func (d *uStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetUserByID"):
		u, ok := d.usersByID[strArg]
		if !ok {
			return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return uRow{scan: func(dest ...any) error { return scanUserStruct(u, dest) }}
	case strings.Contains(sql, "GetUserWithRoleByLogin"):
		u, ok := d.loginByName[strArg]
		if !ok {
			return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return uRow{scan: func(dest ...any) error { return scanUserStruct(u, dest) }}
	case strings.Contains(sql, "GetSetting"):
		if d.enforced2FA && strArg == "security.twoFactorEnabled" {
			return uRow{scan: func(dest ...any) error {
				return scanUserStruct(db.SystemSetting{Key: strArg, Value: "true", Type: "boolean", Category: "security"}, dest)
			}}
		}
		return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "CreateRefreshToken"):
		row := db.RefreshToken{ID: args[0].(string), Token: args[1].(string), UserID: args[2].(string), FamilyID: args[3].(string), ExpiresAt: args[4].(time.Time)}
		if d.tokensByHash == nil {
			d.tokensByHash = map[string]db.RefreshToken{}
		}
		d.tokensByHash[row.Token] = row
		return uRow{scan: func(dest ...any) error { return scanUserStruct(row, dest) }}
	case strings.Contains(sql, "GetRefreshTokenByToken"):
		tok, ok := d.tokensByHash[strArg]
		if !ok {
			return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return uRow{scan: func(dest ...any) error { return scanUserStruct(tok, dest) }}
	case strings.Contains(sql, "CreateAPIKey"):
		row := db.ApiKey{ID: args[0].(string), Name: args[1].(string), KeyPrefix: args[2].(string), KeyHash: args[3].(string), Permissions: args[4].([]byte), UserID: args[5].(string), CreatedAt: time.Now()}
		return uRow{scan: func(dest ...any) error { return scanUserStruct(row, dest) }}
	case strings.Contains(sql, "GetAPIKeyByIDAndUser"):
		k, ok := d.apiKeyByID[strArg]
		if !ok {
			return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return uRow{scan: func(dest ...any) error { return scanUserStruct(k, dest) }}
	default:
		return uRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestUsersLogin2FASessionsAPIKeysAndAvatars(t *testing.T) {
	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	pwHash, err := bcrypt.GenerateFromPassword([]byte("SecretPass123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	backupHash, err := bcrypt.GenerateFromPassword([]byte("BACKUP01"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	cipher, err := auth.NewTOTPCipher("test-totp-secret-key-at-least-32-chars")
	if err != nil {
		t.Fatal(err)
	}
	totpKey, err := totp.Generate(totp.GenerateOpts{Issuer: "Aelion", AccountName: "alice@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	encSecret, err := cipher.Encrypt(totpKey.Secret())
	if err != nil {
		t.Fatal(err)
	}

	roleID := "r-admin"
	now := time.Now().UTC()
	alice := db.User{
		ID: "u1", Username: "alice", Email: "alice@example.com",
		PasswordHash: string(pwHash), RoleID: &roleID, Permissions: []byte(`["servers.read"]`),
		IsActive: true, CreatedAt: now, UpdatedAt: now,
	}
	bob2FA := db.User{
		ID: "u2", Username: "bob", Email: "bob@example.com",
		PasswordHash: string(pwHash), RoleID: &roleID, Permissions: []byte(`[]`),
		IsActive: true, TwoFactorEnabled: true, TwoFactorSecret: &encSecret,
		TwoFactorBackupCodes: common.StringsToJSON([]string{string(backupHash)}),
		CreatedAt:            now, UpdatedAt: now,
	}
	disabled := db.User{ID: "u3", Username: "off", PasswordHash: string(pwHash), IsActive: false}

	stub := &uStubDB{
		usersByID: map[string]db.User{"u1": alice, "u2": bob2FA, "u3": disabled},
		loginByName: map[string]db.GetUserWithRoleByLoginRow{
			"alice": {ID: "u1", Username: "alice", Email: "alice@example.com", PasswordHash: string(pwHash), IsActive: true, RoleID: &roleID},
			"bob":   {ID: "u2", Username: "bob", Email: "bob@example.com", PasswordHash: string(pwHash), IsActive: true, TwoFactorEnabled: true, RoleID: &roleID},
			"off":   {ID: "u3", Username: "off", PasswordHash: string(pwHash), IsActive: false},
		},
		sessions: []db.RefreshToken{
			{ID: "sess-1", LastUsedAt: now, CreatedAt: now, ExpiresAt: now.Add(time.Hour)},
		},
		apiKeys: []db.ApiKey{
			{ID: "ak-1", Name: "CI", KeyPrefix: "aelion_1", Permissions: []byte(`["read"]`), CreatedAt: now},
		},
		apiKeyByID: map[string]db.ApiKey{
			"ak-1": {ID: "ak-1", Name: "CI", UserID: "u1"},
		},
		revokeCount: 1,
	}

	st := &store.Store{Queries: db.New(stub)}
	roleSvc := roles.NewStaticService(roles.Role{
		ID: roleID, Slug: "admin", Name: "Admin", Color: "#ef4444", Hierarchy: 1000, Permissions: []string{"*"},
	})
	cfg := &config.Config{}
	cfg.JWT.Secret = "unit-test-jwt-secret-32-chars-min"
	cfg.JWT.ExpiresIn = "15m"
	cfg.Security.BcryptRounds = bcrypt.MinCost
	svc := NewService(st, rdb, cfg, roleSvc, settings.NewService(st, cfg), cipher)
	ctx := context.Background()

	// mapUser & roleDetailsFrom
	if roleDetailsFrom(nil) != nil {
		t.Fatal("roleDetailsFrom(nil)")
	}
	mapped := mapUser(alice, &roles.Role{ID: roleID, Slug: "admin", Name: "Admin", Color: "#f00", Hierarchy: 100})
	if mapped.Role != "admin" || mapped.RoleDetails == nil {
		t.Fatalf("mapUser: %+v", mapped)
	}

	// Login: unknown, wrong password, disabled, full login, 2FA challenge
	if _, err := svc.Login(ctx, "ghost", "x", "", "", false); err == nil || err.Code != "INVALID_CREDENTIALS" {
		t.Fatalf("ghost login: %+v", err)
	}
	if _, err := svc.Login(ctx, "alice", "wrong", "", "", false); err == nil || err.Code != "INVALID_CREDENTIALS" {
		t.Fatalf("bad password: %+v", err)
	}
	if _, err := svc.Login(ctx, "off", "SecretPass123!", "", "", false); err == nil || err.Code != "ACCOUNT_DISABLED" {
		t.Fatalf("disabled login: %+v", err)
	}
	res, svcErr := svc.Login(ctx, "alice", "SecretPass123!", "Mozilla/5.0 Chrome/120 Linux", "203.0.113.10", true)
	if svcErr != nil || res.Success == nil || res.Success.AccessToken == "" || res.Success.RefreshToken == "" {
		t.Fatalf("alice login failed: res=%+v err=%+v", res, svcErr)
	}

	// 2FA challenge -> Verify2FA with TOTP and backup code
	res2FA, svcErr := svc.Login(ctx, "bob", "SecretPass123!", "Mozilla/5.0", "203.0.113.11", false)
	if svcErr != nil || res2FA.Challenge == nil || !res2FA.Challenge.RequiresTwoFactor {
		t.Fatalf("bob 2FA challenge: res=%+v err=%+v", res2FA, svcErr)
	}
	if _, err := svc.Verify2FA(ctx, "bad-token", "000000", "", "", false); err == nil || err.Code != "INVALID_2FA_TOKEN" {
		t.Fatalf("bad 2FA token: %+v", err)
	}
	validCode, err := totp.GenerateCode(totpKey.Secret(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if okLogin, err := svc.Verify2FA(ctx, res2FA.Challenge.TwoFactorToken, validCode, "", "", false); err != nil || okLogin.AccessToken == "" {
		t.Fatalf("Verify2FA TOTP failed: %+v err=%+v", okLogin, err)
	}

	// Verify2FA using backup code
	tok2, _ := svc.Generate2FAToken(ctx, "u2")
	if okLogin, err := svc.Verify2FA(ctx, tok2, "backup-01", "", "", false); err != nil || okLogin.AccessToken == "" {
		t.Fatalf("Verify2FA backup code failed: %+v err=%+v", okLogin, err)
	}
	// Verify2FA invalid code
	tok3, _ := svc.Generate2FAToken(ctx, "u2")
	if _, err := svc.Verify2FA(ctx, tok3, "000000", "", "", false); err == nil || err.Code != "INVALID_2FA_CODE" {
		t.Fatalf("Verify2FA invalid code: %+v", err)
	}
	// Verify2FA not configured
	tok4, _ := svc.Generate2FAToken(ctx, "u1")
	if _, err := svc.Verify2FA(ctx, tok4, "000000", "", "", false); err == nil || err.Code != "2FA_NOT_CONFIGURED" {
		t.Fatalf("Verify2FA not configured: %+v", err)
	}

	// Sessions, RefreshAccessToken error branches, RevokeToken, RevokeSession, RevokeAllSessions
	if sessions, err := svc.Sessions(ctx, "u1"); err != nil || len(sessions) != 1 {
		t.Fatalf("Sessions: %+v err=%+v", sessions, err)
	}
	if _, err := svc.RefreshAccessToken(ctx, "unknown"); err == nil || err.Code != "INVALID_REFRESH_TOKEN" {
		t.Fatalf("unknown refresh: %+v", err)
	}
	stub.tokensByHash[hashRefreshToken("revoked-tok")] = db.RefreshToken{ID: "rt1", UserID: "u1", FamilyID: "fam1", IsRevoked: true}
	if _, err := svc.RefreshAccessToken(ctx, "revoked-tok"); err == nil || err.Code != "TOKEN_REPLAY_DETECTED" {
		t.Fatalf("revoked refresh: %+v", err)
	}
	stub.tokensByHash[hashRefreshToken("expired-tok")] = db.RefreshToken{ID: "rt2", UserID: "u1", FamilyID: "fam2", ExpiresAt: time.Now().Add(-time.Minute)}
	if _, err := svc.RefreshAccessToken(ctx, "expired-tok"); err == nil || err.Code != "TOKEN_EXPIRED" {
		t.Fatalf("expired refresh: %+v", err)
	}
	if err := svc.RevokeToken(ctx, "any"); err != nil {
		t.Fatalf("RevokeToken: %+v", err)
	}
	if err := svc.RevokeSession(ctx, "sess-1", "u1"); err != nil {
		t.Fatalf("RevokeSession: %+v", err)
	}
	if err := svc.RevokeAllSessions(ctx, "u1"); err != nil {
		t.Fatalf("RevokeAllSessions: %+v", err)
	}
	stub.revokeCount = 0
	if err := svc.RevokeToken(ctx, "missing"); err == nil || err.Code != "TOKEN_NOT_FOUND" {
		t.Fatalf("RevokeToken missing: %+v", err)
	}
	if err := svc.RevokeSession(ctx, "missing", "u1"); err == nil || err.Code != "SESSION_NOT_FOUND" {
		t.Fatalf("RevokeSession missing: %+v", err)
	}

	// API Keys
	if keys, err := svc.APIKeys(ctx, "u1"); err != nil || len(keys) != 1 {
		t.Fatalf("APIKeys: %+v err=%+v", keys, err)
	}
	if createdKey, err := svc.CreateAPIKey(ctx, "u1", "Deploy", []string{"servers.read"}, nil); err != nil || !strings.HasPrefix(createdKey.Key, "aelion_") {
		t.Fatalf("CreateAPIKey: %+v err=%+v", createdKey, err)
	}
	if name, err := svc.DeleteAPIKey(ctx, "u1", "ak-1"); err != nil || name != "CI" {
		t.Fatalf("DeleteAPIKey: name=%q err=%+v", name, err)
	}
	if _, err := svc.DeleteAPIKey(ctx, "u1", "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("DeleteAPIKey missing: %+v", err)
	}

	// Avatars
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	if AvatarURL("") != "" || AvatarURL("a/b/pic.png") != "/uploads/avatars/pic.png" {
		t.Fatal("AvatarURL mismatch")
	}
	if err := os.MkdirAll(AvatarsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(AvatarsDir(), "old.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	url, _, svcErr := svc.UploadAvatar(ctx, "u1", "old.png")
	if svcErr != nil || url != "/uploads/avatars/old.png" {
		t.Fatalf("UploadAvatar: url=%q err=%+v", url, svcErr)
	}
	if _, svcErr := svc.DeleteAvatar(ctx, "u1"); svcErr != nil {
		t.Fatalf("DeleteAvatar: %+v", svcErr)
	}
	if _, svcErr := svc.DeleteAvatar(ctx, "u1"); svcErr == nil || svcErr.Code != "NOT_FOUND" {
		t.Fatalf("DeleteAvatar second time: %+v", svcErr)
	}
}
