package ratelimit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil/redistest"
)

func testIP(parts ...string) string {
	return strings.Join(parts, ".")
}

func TestKey(t *testing.T) {
	ip := testIP("198", "51", "100", "4")
	assert.Equal(t, "ratelimit:"+ip, Key(ip))
	assert.Equal(t, "ratelimit:"+ip+":user_1", Key(DefaultKey(ip, "user_1")))
}

func TestDefaultKey(t *testing.T) {
	ip := testIP("198", "51", "100", "4")
	assert.Equal(t, ip, DefaultKey(ip, ""))
	assert.Equal(t, ip+":user_1", DefaultKey(ip, "user_1"))
}

func TestAeroTokenKeyAndBearerExtraction(t *testing.T) {
	tokA := "aero-alpha-sample"
	tokB := "aero-beta-sample"
	keyA := AeroTokenKey(tokA)
	keyB := AeroTokenKey(tokB)

	assert.True(t, strings.HasPrefix(keyA, "aero:token:"))
	assert.NotEqual(t, keyA, keyB)
	assert.NotContains(t, keyA, tokA)
	assert.Equal(t, len("aero:token:")+64, len(keyA))

	assert.Equal(t, tokA, extractBearerToken("Bearer "+tokA))
	assert.Equal(t, tokA, extractBearerToken("bearer  "+tokA+"  "))
	assert.Equal(t, "", extractBearerToken(""))
	assert.Equal(t, "", extractBearerToken("Bearer   "))
	assert.Equal(t, "", extractBearerToken("Basic abc"))
}

func TestEvaluate(t *testing.T) {
	// Under the limit.
	allowed, remaining, reset := Evaluate(1, 60, 100)
	assert.True(t, allowed)
	assert.Equal(t, 99, remaining)
	assert.Equal(t, int64(60), reset)

	// Exactly at the limit is still allowed (count <= max).
	allowed, remaining, _ = Evaluate(100, 30, 100)
	assert.True(t, allowed)
	assert.Equal(t, 0, remaining)

	// Over the limit.
	allowed, remaining, _ = Evaluate(101, 30, 100)
	assert.False(t, allowed)
	assert.Equal(t, 0, remaining)

	// Negative TTL clamps to zero.
	_, _, reset = Evaluate(1, -1, 100)
	assert.Equal(t, int64(0), reset)
}

func TestRequestIP(t *testing.T) {
	ip := testIP("203", "0", "113", "9")
	reqWithPort := httptest.NewRequest(http.MethodGet, "/", nil)
	reqWithPort.RemoteAddr = ip + ":54321"
	assert.Equal(t, ip, requestIP(reqWithPort))

	reqBare := httptest.NewRequest(http.MethodGet, "/", nil)
	reqBare.RemoteAddr = ip
	assert.Equal(t, ip, requestIP(reqBare))
}

func TestLimiterHandlerAndPresets(t *testing.T) {
	applog.InitTest()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	limiter := NewWithOptions(rdb, Options{})
	okNext := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	t.Run("enforces limit, sets headers, clamps sub-second window, uses default message", func(t *testing.T) {
		h := limiter.Handler(Config{WindowMS: 100, MaxRequests: 2})
		handler := h(okNext)
		ip := testIP("203", "0", "113", "10")

		for i := 1; i <= 2; i++ {
			req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
			req.RemoteAddr = ip + ":1234"
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "2", rec.Header().Get("X-RateLimit-Limit"))
			assert.Equal(t, string(rune('0'+(2-i))), rec.Header().Get("X-RateLimit-Remaining"))
			assert.NotEmpty(t, rec.Header().Get("X-RateLimit-Reset"))
		}

		// Third request exceeds max -> 429 JSON with default message, Retry-After header, and details.retryAfter.
		req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusTooManyRequests, rec.Code)
		assert.Equal(t, "0", rec.Header().Get("X-RateLimit-Remaining"))
		assert.NotEmpty(t, rec.Header().Get("Retry-After"))

		var body struct {
			Success bool `json:"success"`
			Error   struct {
				Code       string         `json:"code"`
				Message    string         `json:"message"`
				RetryAfter int64          `json:"retryAfter"`
				Details    map[string]any `json:"details"`
			} `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.False(t, body.Success)
		assert.Equal(t, "RATE_LIMIT_EXCEEDED", body.Error.Code)
		assert.Equal(t, "Too many requests, please try again later", body.Error.Message)
		assert.GreaterOrEqual(t, body.Error.RetryAfter, int64(1))
		require.NotNil(t, body.Error.Details)
		assert.Equal(t, float64(body.Error.RetryAfter), body.Error.Details["retryAfter"])
	})

	t.Run("repairs pre-existing Redis key without TTL atomically", func(t *testing.T) {
		ip := testIP("203", "0", "113", "55")
		require.NoError(t, mr.Set(Key(ip), "1"))
		assert.Equal(t, time.Duration(0), mr.TTL(Key(ip)))

		h := limiter.Handler(Config{WindowMS: 30_000, MaxRequests: 5, KeyFunc: requestIP})(okNext)
		req := httptest.NewRequest(http.MethodGet, "/api/heal", nil)
		req.RemoteAddr = ip + ":5555"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Greater(t, mr.TTL(Key(ip)), time.Duration(0))
	})

	t.Run("trusted proxy IP extraction blocks X-Forwarded-For spoofing", func(t *testing.T) {
		// Default limiter (TrustProxy=false) ignores X-Forwarded-For completely.
		untrustedLimiter := NewWithOptions(rdb, Options{})
		req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
		req.RemoteAddr = testIP("203", "0", "113", "77") + ":1234"
		req.Header.Set("X-Forwarded-For", testIP("198", "51", "100", "1"))
		assert.Equal(t, testIP("203", "0", "113", "77"), untrustedLimiter.clientIP(req))

		// TrustProxy=true with default loopback trust rejects non-loopback peers.
		loopbackLimiter := NewWithOptions(rdb, Options{TrustProxy: true})
		assert.Equal(t, testIP("203", "0", "113", "77"), loopbackLimiter.clientIP(req))

		// Loopback proxy honors rightmost untrusted IP in X-Forwarded-For (prevents leftmost spoofing).
		proxyReq := httptest.NewRequest(http.MethodGet, "/api/x", nil)
		proxyReq.RemoteAddr = "127.0.0.1:4321"
		proxyReq.Header.Set("X-Forwarded-For", testIP("198", "51", "100", "9")+", "+testIP("203", "0", "113", "88"))
		assert.Equal(t, testIP("203", "0", "113", "88"), loopbackLimiter.clientIP(proxyReq))

		// Explicit trusted proxy CIDR skips trusted intermediate hops and falls back to X-Real-IP.
		cidrLimiter := NewWithOptions(rdb, Options{TrustProxy: true, TrustedProxies: []string{"10.0.0.0/8"}})
		chainedReq := httptest.NewRequest(http.MethodGet, "/api/x", nil)
		chainedReq.RemoteAddr = "10.0.0.5:8080"
		chainedReq.Header.Set("X-Forwarded-For", testIP("198", "51", "100", "1")+", "+testIP("203", "0", "113", "66")+", 10.0.0.2")
		assert.Equal(t, testIP("203", "0", "113", "66"), cidrLimiter.clientIP(chainedReq))

		realIPReq := httptest.NewRequest(http.MethodGet, "/api/x", nil)
		realIPReq.RemoteAddr = "10.0.0.5:8080"
		realIPReq.Header.Set("X-Real-IP", testIP("198", "51", "100", "44"))
		assert.Equal(t, testIP("198", "51", "100", "44"), cidrLimiter.clientIP(realIPReq))

		// Invalid trusted proxy config falls back safely to loopback only.
		badCfgLimiter := NewWithOptions(rdb, Options{TrustProxy: true, TrustedProxies: []string{"not-a-cidr"}})
		assert.Equal(t, testIP("203", "0", "113", "88"), badCfgLimiter.clientIP(proxyReq))
		assert.Equal(t, testIP("203", "0", "113", "77"), badCfgLimiter.clientIP(req))
	})

	t.Run("default key incorporates authenticated user ID", func(t *testing.T) {
		secret := "test-jwt-secret-minimum-length-32-chars"
		cfg := &config.Config{JWT: config.JWT{Secret: secret, ExpiresIn: "15m"}}
		authMW := auth.NewMiddleware(cfg, &store.Store{}, roles.NewStaticService(), nil)
		tok, err := auth.SignAccessToken(secret, auth.Claims{UserID: "u-42", Username: "alice", Role: "viewer"}, time.Minute)
		require.NoError(t, err)

		h := authMW.Authenticate(limiter.Handler(Config{WindowMS: 60_000, MaxRequests: 1})(okNext))
		ip := testIP("203", "0", "113", "20")

		req := httptest.NewRequest(http.MethodGet, "/api/items", nil)
		req.RemoteAddr = ip + ":4444"
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.True(t, mr.Exists(Key(DefaultKey(ip, "u-42"))))
	})

	t.Run("presets configure expected limits", func(t *testing.T) {
		presets := []struct {
			name      string
			mw        func(http.Handler) http.Handler
			wantLimit string
		}{
			{"Auth", limiter.Auth(), "30"},
			{"Refresh", limiter.Refresh(), "10"},
			{"API", limiter.API(), "100"},
			{"Aero", limiter.Aero(), "300"},
			{"Daemon", limiter.Daemon(), "300"},
			{"ClientHealthIngest", limiter.ClientHealthIngest(), "20"},
		}
		for idx, p := range presets {
			t.Run(p.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodPost, "/api/preset", nil)
				req.RemoteAddr = testIP("203", "0", "113", string(rune('1'+idx))) + ":9000"
				rec := httptest.NewRecorder()
				p.mw(okNext).ServeHTTP(rec, req)
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Equal(t, p.wantLimit, rec.Header().Get("X-RateLimit-Limit"))
			})
		}
	})

	t.Run("API preset honors configured MaxRequests and WindowMS", func(t *testing.T) {
		customLimiter := NewWithOptions(rdb, Options{
			APIWindowMS:    120_000,
			APIMaxRequests: 3,
		})
		h := customLimiter.API()(okNext)
		ip := testIP("198", "51", "100", "71")

		for i := 0; i < 3; i++ {
			req := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
			req.RemoteAddr = ip + ":4000"
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "3", rec.Header().Get("X-RateLimit-Limit"))
		}

		// Fourth request exceeds configured MaxRequests=3 (not hardcoded 100).
		req := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		req.RemoteAddr = ip + ":4000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusTooManyRequests, rec.Code)

		// Redis TTL reflects configured 120s window (not hardcoded 60s).
		ttl := mr.TTL(Key(ip))
		assert.Greater(t, ttl, 90*time.Second)
		assert.LessOrEqual(t, ttl, 120*time.Second)
	})

	t.Run("Aero scopes per Bearer token hash independently on shared IP and still limits unauthenticated IP", func(t *testing.T) {
		aeroLimiter := NewWithOptions(rdb, Options{
			APIWindowMS:    60_000,
			APIMaxRequests: 100,
		})
		h := aeroLimiter.Aero()(okNext)
		sharedIP := testIP("198", "51", "100", "55")
		tokenA := "aero-alpha-server"
		tokenB := "aero-beta-server"

		// Send 60 requests each (120 combined > 100) from the same node IP under two
		// distinct Aero tokens: neither bucket should 429 or collide with the other.
		for i := 0; i < 60; i++ {
			reqA := httptest.NewRequest(http.MethodGet, "/api/aero/v1/servers", nil)
			reqA.RemoteAddr = sharedIP + ":50001"
			reqA.Header.Set("Authorization", "Bearer "+tokenA)
			recA := httptest.NewRecorder()
			h.ServeHTTP(recA, reqA)
			require.Equal(t, http.StatusOK, recA.Code)
			assert.Equal(t, "300", recA.Header().Get("X-RateLimit-Limit"))

			reqB := httptest.NewRequest(http.MethodGet, "/api/aero/v1/servers", nil)
			reqB.RemoteAddr = sharedIP + ":50002"
			reqB.Header.Set("Authorization", "Bearer "+tokenB)
			recB := httptest.NewRecorder()
			h.ServeHTTP(recB, reqB)
			require.Equal(t, http.StatusOK, recB.Code)
			assert.Equal(t, "300", recB.Header().Get("X-RateLimit-Limit"))
		}

		// Keys are hashed; raw tokens must never appear as Redis keys.
		assert.True(t, mr.Exists(Key(AeroTokenKey(tokenA))))
		assert.True(t, mr.Exists(Key(AeroTokenKey(tokenB))))
		assert.False(t, mr.Exists(Key("aero:token:"+tokenA)))

		// Exhaust tokenA's 300-req bucket; tokenB on the same IP remains unaffected.
		for i := 60; i < 300; i++ {
			reqA := httptest.NewRequest(http.MethodGet, "/api/aero/v1/health", nil)
			reqA.RemoteAddr = sharedIP + ":50001"
			reqA.Header.Set("Authorization", "Bearer "+tokenA)
			recA := httptest.NewRecorder()
			h.ServeHTTP(recA, reqA)
			require.Equal(t, http.StatusOK, recA.Code)
		}
		reqAOver := httptest.NewRequest(http.MethodGet, "/api/aero/v1/health", nil)
		reqAOver.RemoteAddr = sharedIP + ":50001"
		reqAOver.Header.Set("Authorization", "Bearer "+tokenA)
		recAOver := httptest.NewRecorder()
		h.ServeHTTP(recAOver, reqAOver)
		assert.Equal(t, http.StatusTooManyRequests, recAOver.Code)

		reqBStillOK := httptest.NewRequest(http.MethodGet, "/api/aero/v1/health", nil)
		reqBStillOK.RemoteAddr = sharedIP + ":50002"
		reqBStillOK.Header.Set("Authorization", "Bearer "+tokenB)
		recBStillOK := httptest.NewRecorder()
		h.ServeHTTP(recBStillOK, reqBStillOK)
		assert.Equal(t, http.StatusOK, recBStillOK.Code)

		// Unauthenticated requests from one IP fall back to an isolated IP bucket and are rate-limited.
		unauthIP := testIP("198", "51", "100", "60")
		for i := 0; i < 300; i++ {
			req := httptest.NewRequest(http.MethodGet, "/api/aero/v1/health", nil)
			req.RemoteAddr = unauthIP + ":51000"
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
		}
		reqUnauthOver := httptest.NewRequest(http.MethodGet, "/api/aero/v1/health", nil)
		reqUnauthOver.RemoteAddr = unauthIP + ":51000"
		recUnauthOver := httptest.NewRecorder()
		h.ServeHTTP(recUnauthOver, reqUnauthOver)
		assert.Equal(t, http.StatusTooManyRequests, recUnauthOver.Code)
		assert.True(t, mr.Exists(Key("aero:ip:"+unauthIP)))
	})

	t.Run("Daemon preset uses isolated namespace and does not collide with API or Aero", func(t *testing.T) {
		nodeIP := testIP("198", "51", "100", "77")
		apiH := limiter.API()(okNext)
		daemonH := limiter.Daemon()(okNext)

		reqDaemon := httptest.NewRequest(http.MethodGet, "/api/daemon/templates/t1/archive", nil)
		reqDaemon.RemoteAddr = nodeIP + ":60001"
		recDaemon := httptest.NewRecorder()
		daemonH.ServeHTTP(recDaemon, reqDaemon)
		assert.Equal(t, http.StatusOK, recDaemon.Code)
		assert.Equal(t, "300", recDaemon.Header().Get("X-RateLimit-Limit"))
		assert.True(t, mr.Exists(Key("daemon:ip:"+nodeIP)))
		assert.False(t, mr.Exists(Key(nodeIP)))

		reqAPI := httptest.NewRequest(http.MethodGet, "/api/servers", nil)
		reqAPI.RemoteAddr = nodeIP + ":60002"
		recAPI := httptest.NewRecorder()
		apiH.ServeHTTP(recAPI, reqAPI)
		assert.Equal(t, http.StatusOK, recAPI.Code)
		assert.Equal(t, "99", recAPI.Header().Get("X-RateLimit-Remaining"))
	})

	t.Run("Refresh and Auth presets are not used up by API traffic from the same IP", func(t *testing.T) {
		ip := testIP("198", "51", "100", "90")
		send := func(h http.Handler, path string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req.RemoteAddr = ip + ":61000"
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			return rec
		}
		// Same nesting as the router: API() wraps the auth routes.
		apiH := limiter.API()(okNext)
		refreshH := limiter.API()(limiter.Refresh()(okNext))
		authH := limiter.API()(limiter.Auth()(okNext))

		for range 40 {
			require.Equal(t, http.StatusOK, send(apiH, "/api/servers").Code)
		}

		for range 10 {
			require.Equal(t, http.StatusOK, send(refreshH, "/api/auth/refresh").Code)
		}
		assert.Equal(t, http.StatusTooManyRequests, send(refreshH, "/api/auth/refresh").Code)

		for range 30 {
			require.Equal(t, http.StatusOK, send(authH, "/api/auth/login").Code)
		}
		blocked := send(authH, "/api/auth/login")
		assert.Equal(t, http.StatusTooManyRequests, blocked.Code)
		// The login window is its own 15 minutes, not the shorter API window.
		assert.Greater(t, mr.TTL(Key("auth:ip:"+ip)), 14*time.Minute)

		mr.FastForward(61 * time.Second)
		assert.Equal(t, http.StatusOK, send(refreshH, "/api/auth/refresh").Code)
		assert.Equal(t, http.StatusTooManyRequests, send(authH, "/api/auth/login").Code)
	})

	t.Run("fail-closed returns 503 when Redis backend is unavailable", func(t *testing.T) {
		redistest.TakeDown(t, mr)
		h := limiter.Handler(Config{WindowMS: 60_000, MaxRequests: 10, Message: "Backend down"})(okNext)
		req := httptest.NewRequest(http.MethodGet, "/api/down", nil)
		req.RemoteAddr = testIP("203", "0", "113", "99") + ":1000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.Equal(t, "5", rec.Header().Get("Retry-After"))
		assert.Contains(t, rec.Body.String(), `"RATE_LIMIT_UNAVAILABLE"`)
	})
}
