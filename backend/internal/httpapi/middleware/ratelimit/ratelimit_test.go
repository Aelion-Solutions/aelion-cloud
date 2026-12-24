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

	limiter := New(rdb)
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

		// Third request exceeds max -> 429 JSON with default message.
		req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusTooManyRequests, rec.Code)
		assert.Equal(t, "0", rec.Header().Get("X-RateLimit-Remaining"))

		var body struct {
			Success bool `json:"success"`
			Error   struct {
				Code       string `json:"code"`
				Message    string `json:"message"`
				RetryAfter int64  `json:"retryAfter"`
			} `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.False(t, body.Success)
		assert.Equal(t, "RATE_LIMIT_EXCEEDED", body.Error.Code)
		assert.Equal(t, "Too many requests, please try again later", body.Error.Message)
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

	t.Run("fail-closed when Redis backend is unavailable", func(t *testing.T) {
		mr.Close()
		h := limiter.Handler(Config{WindowMS: 60_000, MaxRequests: 10, Message: "Backend down"})(okNext)
		req := httptest.NewRequest(http.MethodGet, "/api/down", nil)
		req.RemoteAddr = testIP("203", "0", "113", "99") + ":1000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusTooManyRequests, rec.Code)
		assert.Contains(t, rec.Body.String(), `"RATE_LIMIT_EXCEEDED"`)
		assert.Contains(t, rec.Body.String(), `"Backend down"`)
	})
}
