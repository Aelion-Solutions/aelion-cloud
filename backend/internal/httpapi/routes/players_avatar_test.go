package routes

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/playeravatar"
)

type mockAvatarRoundTripper func(req *http.Request) (*http.Response, error)

func (f mockAvatarRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func buildTestSkinPNG(t *testing.T, width, height int, faceCol, hatCol color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 8; y < 16 && y < height; y++ {
		for x := 8; x < 16 && x < width; x++ {
			img.SetNRGBA(x, y, faceCol)
		}
	}
	if height >= 64 && width >= 48 && hatCol.A > 0 {
		for y := 8; y < 10; y++ {
			for x := 40; x < 48; x++ {
				img.SetNRGBA(x, y, hatCol)
			}
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func buildTestMojangProfile(t *testing.T, skinURL string) []byte {
	t.Helper()
	texJSON, err := json.Marshal(map[string]any{
		"textures": map[string]any{
			"SKIN": map[string]any{"url": skinURL},
		},
	})
	require.NoError(t, err)
	raw, err := json.Marshal(map[string]any{
		"id":   "069a79f444e94726a5befca90e38aaf5",
		"name": "PlayerOne",
		"properties": []map[string]any{
			{"name": "textures", "value": base64.StdEncoding.EncodeToString(texJSON)},
		},
	})
	require.NoError(t, err)
	return raw
}

func TestRegisterPlayers_MountsAvatarBeforeAeroGuard(t *testing.T) {
	applog.InitTest()

	deps := &Deps{Aero: nil}
	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		deps.RegisterPlayers(api)
	})

	// Avatar endpoint MUST be reachable even when Aero is nil (non-Aero servers).
	req := httptest.NewRequest(http.MethodGet, "/api/players/not-a-valid-uuid/avatar", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	env := parseEnvelope(t, rec)
	assert.False(t, env.Success)
	require.NotNil(t, env.Error)
	assert.Equal(t, "INVALID_UUID", env.Error.Code)

	// Aero-dependent /api/players directory remains unmounted when Aero is nil.
	reqList := httptest.NewRequest(http.MethodGet, "/api/players", nil)
	recList := httptest.NewRecorder()
	r.ServeHTTP(recList, reqList)
	assert.Equal(t, http.StatusNotFound, recList.Code)
}

func TestPlayerAvatarRoute_MojangSkinSizesAndETag304(t *testing.T) {
	applog.InitTest()

	faceCol := color.NRGBA{R: 190, G: 130, B: 90, A: 255}
	hatCol := color.NRGBA{R: 40, G: 90, B: 210, A: 255}
	skinPNG := buildTestSkinPNG(t, 64, 64, faceCol, hatCol)
	texHash := strings.Repeat("aabbccdd", 8)
	profileJSON := buildTestMojangProfile(t, "https://textures.minecraft.net/texture/"+texHash)

	svc := playeravatar.New(playeravatar.Options{
		Transport: mockAvatarRoundTripper(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Host, "sessionserver.mojang.com") {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(profileJSON)),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(skinPNG)),
			}, nil
		}),
	})
	limiter := newAvatarRateLimiter(120, 60, 128, time.Now)

	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		registerPlayerAvatarWith(api, svc, limiter)
	})

	// 1. Default size (32x32) with no Authorization header (public img endpoint).
	req := httptest.NewRequest(http.MethodGet, "/api/players/069a79f4-44e9-4726-a5be-fca90e38aaf5/avatar", nil)
	req.RemoteAddr = "198.51.100.5:41234"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	assert.Equal(t, avatarCacheControlMojang, rec.Header().Get("Cache-Control"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, playeravatar.SourceMojang, rec.Header().Get("X-Avatar-Source"))
	assert.Equal(t, "120", rec.Header().Get("X-RateLimit-Limit"))
	etag := rec.Header().Get("ETag")
	require.NotEmpty(t, etag)

	decoded, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
	require.NoError(t, err)
	assert.Equal(t, image.Rect(0, 0, 32, 32), decoded.Bounds())
	assert.Equal(t, hatCol, color.NRGBAModel.Convert(decoded.At(0, 0)))
	assert.Equal(t, faceCol, color.NRGBAModel.Convert(decoded.At(0, 16)))

	// 2. Conditional GET with matching If-None-Match -> 304 Not Modified.
	req304 := httptest.NewRequest(http.MethodGet, "/api/players/069a79f4-44e9-4726-a5be-fca90e38aaf5/avatar", nil)
	req304.RemoteAddr = "198.51.100.5:41234"
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	r.ServeHTTP(rec304, req304)
	require.Equal(t, http.StatusNotModified, rec304.Code)
	assert.Equal(t, etag, rec304.Header().Get("ETag"))
	assert.Equal(t, 0, rec304.Body.Len())

	// 3. Weak ETag list match -> 304 Not Modified.
	reqWeak := httptest.NewRequest(http.MethodGet, "/api/players/069a79f4-44e9-4726-a5be-fca90e38aaf5/avatar", nil)
	reqWeak.RemoteAddr = "198.51.100.5:41234"
	reqWeak.Header.Set("If-None-Match", `"other", W/`+etag)
	recWeak := httptest.NewRecorder()
	r.ServeHTTP(recWeak, reqWeak)
	assert.Equal(t, http.StatusNotModified, recWeak.Code)

	// 4. Query param ?size= clamping across allowed set {8,16,24,32,64}.
	sizeTests := []struct {
		query string
		want  int
	}{
		{"8", 8},
		{"16", 16},
		{"24", 24},
		{"32", 32},
		{"64", 64},
		{"999", 64},
		{"4", 8},
		{"invalid", 32},
	}
	for _, st := range sizeTests {
		qReq := httptest.NewRequest(http.MethodGet, "/api/players/069a79f444e94726a5befca90e38aaf5/avatar?size="+st.query, nil)
		qReq.RemoteAddr = "198.51.100.5:41234"
		qRec := httptest.NewRecorder()
		r.ServeHTTP(qRec, qReq)
		require.Equal(t, http.StatusOK, qRec.Code)
		img, err := png.Decode(bytes.NewReader(qRec.Body.Bytes()))
		require.NoError(t, err)
		assert.Equal(t, image.Rect(0, 0, st.want, st.want), img.Bounds(), "size query=%s", st.query)
	}
}

func TestPlayerAvatarRoute_FallbackSteveAndAlex(t *testing.T) {
	applog.InitTest()

	svc := playeravatar.New(playeravatar.Options{
		Transport: mockAvatarRoundTripper(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("air-gapped network")
		}),
	})
	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		registerPlayerAvatarWith(api, svc, newAvatarRateLimiter(120, 60, 128, time.Now))
	})

	reqSteve := httptest.NewRequest(http.MethodGet, "/api/players/00000000-0000-0000-0000-000000000000/avatar?size=16", nil)
	recSteve := httptest.NewRecorder()
	r.ServeHTTP(recSteve, reqSteve)
	require.Equal(t, http.StatusOK, recSteve.Code)
	assert.Equal(t, "image/png", recSteve.Header().Get("Content-Type"))
	assert.Equal(t, playeravatar.SourceFallback, recSteve.Header().Get("X-Avatar-Source"))
	assert.Equal(t, avatarCacheControlFallback, recSteve.Header().Get("Cache-Control"))

	reqAlex := httptest.NewRequest(http.MethodGet, "/api/players/00000000-0000-0000-0000-000000000001/avatar?size=16", nil)
	recAlex := httptest.NewRecorder()
	r.ServeHTTP(recAlex, reqAlex)
	require.Equal(t, http.StatusOK, recAlex.Code)
	assert.Equal(t, playeravatar.SourceFallback, recAlex.Header().Get("X-Avatar-Source"))
	assert.NotEqual(t, recSteve.Body.Bytes(), recAlex.Body.Bytes(), "Steve and Alex fallback PNGs must differ")
	assert.NotEqual(t, recSteve.Header().Get("ETag"), recAlex.Header().Get("ETag"))
}

func TestPlayerAvatarRoute_RateLimit429RefillAndPrune(t *testing.T) {
	applog.InitTest()

	var mu sync.Mutex
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	svc := playeravatar.New(playeravatar.Options{
		Transport: mockAvatarRoundTripper(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("offline")
		}),
	})
	// 60 req/min (1 token/sec), burst 2, maxClients 2 to exercise eviction.
	limiter := newAvatarRateLimiter(60, 2, 2, getNow)

	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		registerPlayerAvatarWith(api, svc, limiter)
	})

	doGet := func(remoteAddr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/players/00000000-0000-0000-0000-000000000000/avatar", nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// Burst of 2 succeeds; 3rd is rate-limited with 429.
	r1 := doGet("198.51.100.10:1111")
	require.Equal(t, http.StatusOK, r1.Code)
	assert.Equal(t, "1", r1.Header().Get("X-RateLimit-Remaining"))

	r2 := doGet("198.51.100.10:1111")
	require.Equal(t, http.StatusOK, r2.Code)
	assert.Equal(t, "0", r2.Header().Get("X-RateLimit-Remaining"))

	r3 := doGet("198.51.100.10:1111")
	require.Equal(t, http.StatusTooManyRequests, r3.Code)
	assert.NotEmpty(t, r3.Header().Get("Retry-After"))
	env := parseEnvelope(t, r3)
	assert.False(t, env.Success)
	require.NotNil(t, env.Error)
	assert.Equal(t, "RATE_LIMIT_EXCEEDED", env.Error.Code)

	// Different IP is unaffected.
	rOther := doGet("198.51.100.20:2222")
	assert.Equal(t, http.StatusOK, rOther.Code)

	// Third IP triggers maxClients eviction cleanly (no idle buckets yet).
	rThird := doGet("198.51.100.30:3333")
	assert.Equal(t, http.StatusOK, rThird.Code)

	// Advance clock by 2s -> token refills for first IP.
	mu.Lock()
	now = now.Add(2 * time.Second)
	mu.Unlock()
	rRefilled := doGet("198.51.100.10:1111")
	assert.Equal(t, http.StatusOK, rRefilled.Code)

	// Advance clock past idle TTL -> idle bucket pruning branch executes cleanly.
	mu.Lock()
	now = now.Add(avatarClientIdleTTL + time.Minute)
	mu.Unlock()
	rPruned := doGet("198.51.100.40:4444")
	assert.Equal(t, http.StatusOK, rPruned.Code)
}

func TestPlayerAvatarRoute_CanceledContextAndHelpers(t *testing.T) {
	applog.InitTest()

	block := make(chan struct{})
	defer close(block)

	svc := playeravatar.New(playeravatar.Options{
		Transport: mockAvatarRoundTripper(func(*http.Request) (*http.Response, error) {
			<-block
			return nil, errors.New("blocked")
		}),
	})
	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		registerPlayerAvatarWith(api, svc, newAvatarRateLimiter(0, 0, 0, nil))
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/players/069a79f4-44e9-4726-a5be-fca90e38aaf5/avatar", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	env := parseEnvelope(t, rec)
	require.NotNil(t, env.Error)
	assert.Equal(t, "AVATAR_TIMEOUT", env.Error.Code)

	// Client IP extraction edge cases.
	assert.Equal(t, "unknown", avatarClientIP(&http.Request{RemoteAddr: ""}))
	assert.Equal(t, "unknown", avatarClientIP(&http.Request{RemoteAddr: "[]"}))
	assert.Equal(t, "203.0.113.5", avatarClientIP(&http.Request{RemoteAddr: "203.0.113.5:8080"}))
	assert.Equal(t, "203.0.113.5", avatarClientIP(&http.Request{RemoteAddr: "203.0.113.5"}))
	assert.Equal(t, "::1", avatarClientIP(&http.Request{RemoteAddr: "[::1]:443"}))
}

func TestPlayerAvatarRoute_UsernameResolution(t *testing.T) {
	applog.InitTest()

	faceCol := color.NRGBA{R: 150, G: 100, B: 60, A: 255}
	skinPNG := buildTestSkinPNG(t, 64, 64, faceCol, color.NRGBA{})
	texHash := strings.Repeat("11223344", 8)
	profileJSON := buildTestMojangProfile(t, "https://textures.minecraft.net/texture/"+texHash)

	svc := playeravatar.New(playeravatar.Options{
		Transport: mockAvatarRoundTripper(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.Contains(req.URL.Host, "api.mojang.com"):
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader([]byte(`{"id":"069a79f444e94726a5befca90e38aaf5","name":"Variiuz"}`))),
				}, nil
			case strings.Contains(req.URL.Host, "sessionserver.mojang.com"):
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewReader(profileJSON)),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"image/png"}},
					Body:       io.NopCloser(bytes.NewReader(skinPNG)),
				}, nil
			}
		}),
	})

	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		registerPlayerAvatarWith(api, svc, newAvatarRateLimiter(120, 60, 128, time.Now))
	})

	req := httptest.NewRequest(http.MethodGet, "/api/players/Variiuz/avatar?size=16", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	assert.Equal(t, playeravatar.SourceMojang, rec.Header().Get("X-Avatar-Source"))
	img, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
	require.NoError(t, err)
	assert.Equal(t, image.Rect(0, 0, 16, 16), img.Bounds())
}
