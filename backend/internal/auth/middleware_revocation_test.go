package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestAuthorizeIgnoresStaleJWTPermissionsAfterRoleDowngrade(t *testing.T) {
	// Role initially had servers.delete when the JWT was issued, but the live
	// role in DB now holds only servers.read.
	liveRoles := roles.NewStaticService(
		roles.Role{ID: "r-dev", Slug: "developer", Permissions: []string{"servers.read"}},
	)
	stub := &authStubDB{
		user: &db.GetUserWithRoleByIDRow{
			ID:          "u-dev",
			Username:    "dev",
			IsActive:    true,
			RoleID:      strPtr("r-dev"),
			RoleSlug:    strPtr("developer"),
			Permissions: []byte(`[]`),
		},
	}
	mw, secret := newTestMiddleware(t, stub, liveRoles)

	// Mint a JWT with stale servers.delete baked into claims.Permissions.
	staleTok, err := SignAccessToken(secret, Claims{
		UserID:      "u-dev",
		Username:    "dev",
		Role:        "developer",
		RoleID:      "r-dev",
		Permissions: []string{"servers.read", "servers.delete"},
	}, time.Hour)
	require.NoError(t, err)

	okNext := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	chain := mw.Authenticate(mw.Authorize("servers.delete")(okNext))

	req := httptest.NewRequest(http.MethodDelete, "/api/servers/s1", nil)
	req.Header.Set("Authorization", "Bearer "+staleTok)
	rec := httptest.NewRecorder()
	chain.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code, "stale JWT claim must not bypass live role revocation")

	// Live DB permission (servers.read) still works.
	readChain := mw.Authenticate(mw.Authorize("servers.read")(okNext))
	reqRead := httptest.NewRequest(http.MethodGet, "/api/servers/s1", nil)
	reqRead.Header.Set("Authorization", "Bearer "+staleTok)
	recRead := httptest.NewRecorder()
	readChain.ServeHTTP(recRead, reqRead)
	assert.Equal(t, http.StatusNoContent, recRead.Code)
}

func TestAuthorizeIntersectsAPIKeyWithLiveOwnerRole(t *testing.T) {
	// Owner's live role lost servers.delete, while their pre-existing API key
	// still lists ["servers.read", "servers.delete"].
	liveRoles := roles.NewStaticService(
		roles.Role{ID: "r-dev", Slug: "developer", Permissions: []string{"servers.read"}},
	)
	rawKey, prefix := GenerateAPIKey()
	stub := &authStubDB{
		apiKey: &db.ApiKey{
			ID:          "k-dev",
			KeyPrefix:   prefix,
			KeyHash:     HashAPIKey(rawKey),
			UserID:      "u-dev",
			Permissions: []byte(`["servers.read","servers.delete"]`),
			IsActive:    true,
		},
		user: &db.GetUserWithRoleByIDRow{
			ID:          "u-dev",
			Username:    "dev",
			IsActive:    true,
			RoleID:      strPtr("r-dev"),
			RoleSlug:    strPtr("developer"),
			Permissions: []byte(`[]`),
		},
	}
	mw, _ := newTestMiddleware(t, stub, liveRoles)
	okNext := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	// Revoked permission is denied even though the API key JSON still contains it.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/servers/s1", nil)
	delReq.Header.Set("X-API-Key", "aelion_"+rawKey)
	delRec := httptest.NewRecorder()
	mw.Authenticate(mw.Authorize("servers.delete")(okNext)).ServeHTTP(delRec, delReq)
	assert.Equal(t, http.StatusForbidden, delRec.Code)

	// Still-held permission in intersection succeeds.
	readReq := httptest.NewRequest(http.MethodGet, "/api/servers/s1", nil)
	readReq.Header.Set("X-API-Key", "aelion_"+rawKey)
	readRec := httptest.NewRecorder()
	mw.Authenticate(mw.Authorize("servers.read")(okNext)).ServeHTTP(readRec, readReq)
	assert.Equal(t, http.StatusNoContent, readRec.Code)
}

func TestPermissionWildcardIntersectionAndTOTPStepReplay(t *testing.T) {
	assert.True(t, HasPermission([]string{"servers.*"}, "servers.delete"))
	assert.True(t, HasPermission([]string{"*"}, "anything.here"))
	assert.False(t, HasPermission([]string{"servers.read"}, "servers.*"))
	assert.False(t, HasPermission([]string{"servers.*"}, "*"))

	assert.Equal(t, []string{"servers.read"}, IntersectPermissions(
		[]string{"servers.read", "servers.delete", "*"},
		[]string{"servers.read"},
	))
	assert.Equal(t, []string{"servers.read", "servers.delete"}, IntersectPermissions(
		[]string{"servers.read", "servers.delete"},
		[]string{"servers.*"},
	))
	assert.True(t, PermissionsSubset([]string{"servers.*"}, []string{"servers.read", "servers.delete"}))
	assert.False(t, PermissionsSubset([]string{"users.create"}, []string{"servers.read"}))

	// TOTP replay guard rejects same or older timestep, accepts strictly newer step.
	ResetTOTPStepForTest("u-totp-test")
	t.Cleanup(func() { ResetTOTPStepForTest("u-totp-test") })

	step := TOTPStep(time.Unix(1_700_000_010, 0))
	assert.True(t, ClaimTOTPStep(context.Background(), nil, "u-totp-test", step))
	assert.False(t, ClaimTOTPStep(context.Background(), nil, "u-totp-test", step), "same 30s step replay must be rejected")
	assert.False(t, ClaimTOTPStep(context.Background(), nil, "u-totp-test", step-1), "older step must be rejected")
	assert.True(t, ClaimTOTPStep(context.Background(), nil, "u-totp-test", step+1), "next 30s step must be accepted")
	assert.False(t, ClaimTOTPStep(context.Background(), nil, "", step+2), "empty userID must fail closed")
}
