package routes

import (
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestTwoFactorReplayRateLimitAndAtomicBackupCode(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterTwoFactor(api) })
	tok := env.adminToken()

	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Aelion", AccountName: "admin@example.com"})
	require.NoError(t, err)
	encSecret, err := env.deps.Cipher.Encrypt(key.Secret())
	require.NoError(t, err)
	pwHash := bcryptHash(t, "SecretPass123!")

	t.Run("replaying identical valid TOTP code within the same 30s window is rejected", func(t *testing.T) {
		auth.ResetTOTPStepForTest("admin-1")
		env.mr.FlushAll()

		env.db.onRow("GetUserByID", db.User{
			ID: "admin-1", Username: "admin", PasswordHash: pwHash,
			TwoFactorEnabled: true, TwoFactorSecret: &encSecret,
		}, nil)
		env.db.onRow("GetSetting", db.SystemSetting{Key: "security.twoFactorEnabled", Value: "false"}, nil)
		env.db.onExec("UpdateTwoFactorBackupCodes", 1, nil)

		validCode, err := totp.GenerateCode(key.Secret(), time.Now())
		require.NoError(t, err)

		// First use succeeds.
		rec1 := doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", tok, map[string]any{"code": validCode})
		assert.Equal(t, http.StatusOK, rec1.Code, "body=%s", rec1.Body.String())

		// Replay of identical code in same 30s window on same endpoint is rejected.
		rec2 := doReq(r, http.MethodPost, "/api/2fa/regenerate-backup", tok, map[string]any{"code": validCode})
		assert.Equal(t, http.StatusBadRequest, rec2.Code, "same-window TOTP replay must fail")

		// Cross-endpoint replay on /api/2fa/disable is also rejected.
		rec3 := doReq(r, http.MethodPost, "/api/2fa/disable", tok, map[string]any{
			"password": "SecretPass123!",
			"code":     validCode,
		})
		assert.Equal(t, http.StatusBadRequest, rec3.Code, "cross-endpoint TOTP replay must fail")
	})

	t.Run("authenticated 2FA mutation routes enforce auth rate limiting (429)", func(t *testing.T) {
		env.db.onRow("GetUserByID", db.User{
			ID: "admin-1", Username: "admin", PasswordHash: pwHash,
			TwoFactorEnabled: true, TwoFactorSecret: &encSecret,
		}, nil)
		env.db.onRow("GetSetting", db.SystemSetting{Key: "security.twoFactorEnabled", Value: "false"}, nil)

		for _, tc := range []struct {
			path string
			body map[string]any
		}{
			{"/api/2fa/verify", map[string]any{"code": "000000"}},
			{"/api/2fa/disable", map[string]any{"password": "SecretPass123!", "code": "000000"}},
			{"/api/2fa/regenerate-backup", map[string]any{"code": "000000"}},
		} {
			env.mr.FlushAll()
			hit429 := false
			for i := 0; i < 35; i++ {
				rec := doReq(r, http.MethodPost, tc.path, tok, tc.body)
				if rec.Code == http.StatusTooManyRequests {
					hit429 = true
					break
				}
			}
			assert.True(t, hit429, "expected 429 Too Many Requests on burst to %s", tc.path)
		}
	})

	t.Run("concurrent backup-code consumption allows exactly one winner", func(t *testing.T) {
		env.mr.FlushAll()
		hashed, err := hashBackupCodes([]string{"ABCD-1234", "EF56-7890"})
		require.NoError(t, err)

		var codesMu sync.Mutex
		storedCodes := common.StringsToJSON(hashed)
		env.db.onRowFn("GetUserByID", func(_ ...any) (any, error) {
			codesMu.Lock()
			cp := append([]byte(nil), storedCodes...)
			codesMu.Unlock()
			return db.User{
				ID: "admin-1", Username: "admin", TwoFactorEnabled: true,
				TwoFactorSecret: &encSecret, TwoFactorBackupCodes: cp,
			}, nil
		})
		env.db.onExecFn("UpdateTwoFactorBackupCodes", func(args ...any) (int64, error) {
			codesMu.Lock()
			storedCodes = append([]byte(nil), args[1].([]byte)...)
			codesMu.Unlock()
			return 1, nil
		})

		const workers = 8
		var wg sync.WaitGroup
		var wins int32
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				matched, cErr := env.deps.Users.ConsumeBackupCode(t.Context(), "admin-1", nil, "ABCD1234")
				if cErr == nil && matched {
					atomic.AddInt32(&wins, 1)
				}
			}()
		}
		wg.Wait()
		assert.Equal(t, int32(1), wins, "single-use backup code must succeed at most once under concurrency")
	})
}
