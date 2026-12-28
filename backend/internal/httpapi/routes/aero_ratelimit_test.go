package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/middleware/ratelimit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonauth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestAeroV1RateLimitScopesByTokenAndDaemonTemplatesStayIsolated(t *testing.T) {
	env := newRouteTestEnv(t)
	env.deps.Cfg.RateLimit.Enabled = true
	env.deps.Cfg.RateLimit.WindowMs = 60_000
	env.deps.Cfg.RateLimit.MaxRequests = 100
	env.deps.RateLimit = ratelimit.NewWithOptions(env.rdb, ratelimit.Options{
		APIWindowMS:    60_000,
		APIMaxRequests: 100,
	})

	tokA := "aero-node-server-a"
	tokB := "aero-node-server-b"
	hashA := aero.HashAeroToken(tokA)
	hashB := aero.HashAeroToken(tokB)

	env.db.onRowFn("FindServerByAeroTokenHash", func(args ...any) (any, error) {
		if len(args) > 0 {
			if h, ok := args[0].(*string); ok && h != nil {
				switch *h {
				case hashA:
					return db.FindServerByAeroTokenHashRow{ID: "srv-a", Name: "lobby-1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING}, nil
				case hashB:
					return db.FindServerByAeroTokenHashRow{ID: "srv-b", Name: "survival-1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING}, nil
				}
			}
		}
		return nil, pgx.ErrNoRows
	})

	dAuth := daemonauth.New(env.store, env.rdb, env.deps.Settings, nil)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterAeroV1(api)
		env.deps.RegisterDaemonTemplates(api, dAuth)
	})

	nodeIP := strings.Join([]string{"198", "51", "100", "55"}, ".") + ":44556"
	for i := 0; i < 60; i++ {
		reqA := httptest.NewRequest(http.MethodGet, "/api/aero/v1/health", nil)
		reqA.RemoteAddr = nodeIP
		reqA.Header.Set("Authorization", "Bearer "+tokA)
		recA := httptest.NewRecorder()
		r.ServeHTTP(recA, reqA)
		require.Equal(t, http.StatusOK, recA.Code)
		assert.Equal(t, "300", recA.Header().Get("X-RateLimit-Limit"))

		reqB := httptest.NewRequest(http.MethodGet, "/api/aero/v1/health", nil)
		reqB.RemoteAddr = nodeIP
		reqB.Header.Set("Authorization", "Bearer "+tokB)
		recB := httptest.NewRecorder()
		r.ServeHTTP(recB, reqB)
		require.Equal(t, http.StatusOK, recB.Code)
		assert.Equal(t, "300", recB.Header().Get("X-RateLimit-Limit"))
	}

	// Daemon template route uses its own isolated daemon bucket (300/min), not user API's 100/min.
	reqDaemon := httptest.NewRequest(http.MethodGet, "/api/daemon/templates/tpl-1/archive", nil)
	reqDaemon.RemoteAddr = nodeIP
	recDaemon := httptest.NewRecorder()
	r.ServeHTTP(recDaemon, reqDaemon)
	assert.Equal(t, http.StatusUnauthorized, recDaemon.Code)
	assert.Equal(t, "300", recDaemon.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "299", recDaemon.Header().Get("X-RateLimit-Remaining"))
}
