package playeravatar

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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func makeResponse(status int, body []byte, contentType string) *http.Response {
	h := make(http.Header)
	if contentType != "" {
		h.Set("Content-Type", contentType)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(bytes.NewReader(body)),
	}
}

func makeMojangProfileJSON(t *testing.T, skinURL string) []byte {
	t.Helper()
	texPayload := map[string]any{
		"timestamp": 1700000000000,
		"textures": map[string]any{
			"SKIN": map[string]any{
				"url": skinURL,
			},
		},
	}
	texJSON, err := json.Marshal(texPayload)
	require.NoError(t, err)
	profile := map[string]any{
		"id":   "069a79f444e94726a5befca90e38aaf5",
		"name": "Notch",
		"properties": []map[string]any{
			{
				"name":  "textures",
				"value": base64.StdEncoding.EncodeToString(texJSON),
			},
		},
	}
	raw, err := json.Marshal(profile)
	require.NoError(t, err)
	return raw
}

func makeSkinPNG(t *testing.T, width, height int, faceColor, hatColor color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 8; y < 16 && y < height; y++ {
		for x := 8; x < 16 && x < width; x++ {
			img.SetNRGBA(x, y, faceColor)
		}
	}
	if height >= 64 && width >= 48 && hatColor.A > 0 {
		// Put hat pixels on the top two rows of the hat region (40,8)-(48,10).
		for y := 8; y < 10; y++ {
			for x := 40; x < 48; x++ {
				img.SetNRGBA(x, y, hatColor)
			}
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func TestParseUUID(t *testing.T) {
	t.Parallel()

	undashed, raw, err := ParseUUID("069a79f4-44e9-4726-a5be-fca90e38aaf5")
	require.NoError(t, err)
	assert.Equal(t, "069a79f444e94726a5befca90e38aaf5", undashed)
	assert.Equal(t, byte(0x06), raw[0])
	assert.Equal(t, byte(0xf5), raw[15])

	upperUndashed, raw2, err := ParseUUID("069A79F444E94726A5BEFCA90E38AAF5")
	require.NoError(t, err)
	assert.Equal(t, undashed, upperUndashed)
	assert.Equal(t, raw, raw2)

	invalidCases := []string{
		"",
		"not-a-uuid",
		"069a79f4-44e9-4726-a5be-fca90e38aaf",    // too short
		"069a79f4-44e9-4726-a5be-fca90e38aaf50",  // too long
		"069a79f44-4e9-4726-a5be-fca90e38aaf5",   // misplaced hyphen
		"069a79f4-44e9-4726-a5be-fca90e38aafg",   // non-hex
		" 069a79f4-44e9-4726-a5be-fca90e38aaf5 ", // surrounding space
		"../etc/passwd",
		"069a79f444e94726a5befca90e38aa\r\n",
	}
	for _, tc := range invalidCases {
		_, _, err := ParseUUID(tc)
		assert.ErrorIs(t, err, ErrInvalidUUID, "input=%q", tc)
	}
}

func TestParseSizeAndClampSize(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 32, ParseSize(""))
	assert.Equal(t, 32, ParseSize("   "))
	assert.Equal(t, 32, ParseSize("abc"))
	assert.Equal(t, 32, ParseSize("0"))
	assert.Equal(t, 32, ParseSize("-16"))
	assert.Equal(t, 8, ParseSize("1"))
	assert.Equal(t, 8, ParseSize("8"))
	assert.Equal(t, 16, ParseSize("9"))
	assert.Equal(t, 16, ParseSize("16"))
	assert.Equal(t, 24, ParseSize("20"))
	assert.Equal(t, 24, ParseSize("24"))
	assert.Equal(t, 32, ParseSize("25"))
	assert.Equal(t, 32, ParseSize("32"))
	assert.Equal(t, 64, ParseSize("33"))
	assert.Equal(t, 64, ParseSize("64"))
	assert.Equal(t, 64, ParseSize("512"))
	assert.Equal(t, 32, ClampSize(0))
}

func TestIsAlexUUIDAndFallbackFaces(t *testing.T) {
	t.Parallel()

	_, steveBytes, err := ParseUUID("00000000-0000-0000-0000-000000000000")
	require.NoError(t, err)
	assert.False(t, IsAlexUUID(steveBytes))

	_, alexBytes, err := ParseUUID("00000000-0000-0000-0000-000000000001")
	require.NoError(t, err)
	assert.True(t, IsAlexUUID(alexBytes))

	// XOR across word LSBs: bytes 3 and 7 both odd -> even -> Steve.
	_, evenXOR, err := ParseUUID("00000001-0000-0001-0000-000000000000")
	require.NoError(t, err)
	assert.False(t, IsAlexUUID(evenXOR))

	// Byte 3 odd only -> odd -> Alex.
	_, oddXOR, err := ParseUUID("00000001-0000-0000-0000-000000000000")
	require.NoError(t, err)
	assert.True(t, IsAlexUUID(oddXOR))

	steve := fallbackFace8x8(steveBytes)
	alex := fallbackFace8x8(alexBytes)
	assert.Equal(t, image.Rect(0, 0, 8, 8), steve.Bounds())
	assert.Equal(t, image.Rect(0, 0, 8, 8), alex.Bounds())
	assert.NotEqual(t, steve.NRGBAAt(0, 0), alex.NRGBAAt(0, 0), "Steve and Alex hair colors must differ")
	assert.NotEqual(t, steve.NRGBAAt(2, 4), alex.NRGBAAt(2, 4), "Steve and Alex eye colors must differ")
}

func TestValidateTextureURL_SSRF(t *testing.T) {
	t.Parallel()

	texHash := strings.Repeat("a1b2c3d4", 8)
	gotHTTPS, err := ValidateTextureURL("https://textures.minecraft.net/texture/" + strings.ToUpper(texHash))
	require.NoError(t, err)
	assert.Equal(t, "https://textures.minecraft.net/texture/"+texHash, gotHTTPS)

	// Mojang's legacy signed profile payloads emit http://; must normalize to https://.
	gotUpgraded, err := ValidateTextureURL("http://textures.minecraft.net/texture/" + texHash)
	require.NoError(t, err)
	assert.Equal(t, "https://textures.minecraft.net/texture/"+texHash, gotUpgraded)

	blocked := []string{
		"",
		"://bad-url",
		"ftp://textures.minecraft.net/texture/" + texHash,
		"file:///etc/passwd",
		"https://evil.example.com/texture/" + texHash,
		"https://textures.minecraft.net.evil.com/texture/" + texHash,
		"https://textures.minecraft.net:443/texture/" + texHash,
		"https://textures.minecraft.net:8080/texture/" + texHash,
		"https://user@textures.minecraft.net/texture/" + texHash,
		"https://127.0.0.1/texture/" + texHash,
		"https://169.254.169.254/latest/meta-data/",
		"https://textures.minecraft.net/other/" + texHash,
		"https://textures.minecraft.net/texture/",
		"https://textures.minecraft.net/texture/../secret",
		"https://textures.minecraft.net/texture/" + texHash + "?foo=bar",
		"https://textures.minecraft.net/texture/" + texHash + "#frag",
		"https://textures.minecraft.net/texture/not-hex-chars!",
		"https://textures.minecraft.net/texture/" + strings.Repeat("a", 129),
	}
	for _, raw := range blocked {
		_, err := ValidateTextureURL(raw)
		assert.Error(t, err, "expected SSRF rejection for %q", raw)
	}
}

func TestExtractFaceAndScaleNearest(t *testing.T) {
	t.Parallel()

	faceCol := color.NRGBA{R: 200, G: 150, B: 100, A: 255}
	hatCol := color.NRGBA{R: 20, G: 40, B: 220, A: 255}

	// 1. Modern 64x64 with visible hat overlay on rows 0-1.
	skin64 := makeSkinPNG(t, 64, 64, faceCol, hatCol)
	face64, err := ExtractFace(skin64)
	require.NoError(t, err)
	assert.Equal(t, hatCol, face64.NRGBAAt(0, 0), "hat row 0 should overlay base face")
	assert.Equal(t, hatCol, face64.NRGBAAt(7, 1), "hat row 1 should overlay base face")
	assert.Equal(t, faceCol, face64.NRGBAAt(0, 2), "transparent hat row 2 should show base face")

	// 2. Modern 64x64 with completely transparent hat (skipped).
	skinNoHat := makeSkinPNG(t, 64, 64, faceCol, color.NRGBA{})
	faceNoHat, err := ExtractFace(skinNoHat)
	require.NoError(t, err)
	assert.Equal(t, faceCol, faceNoHat.NRGBAAt(0, 0))
	assert.Equal(t, faceCol, faceNoHat.NRGBAAt(7, 7))

	// 3. Legacy 64x32 skin.
	skin32 := makeSkinPNG(t, 64, 32, faceCol, color.NRGBA{})
	face32, err := ExtractFace(skin32)
	require.NoError(t, err)
	assert.Equal(t, faceCol, face32.NRGBAAt(3, 4))

	// 4. Oversized (>128x128) rejected before full decode.
	oversized := makeSkinPNG(t, 129, 129, faceCol, color.NRGBA{})
	_, err = ExtractFace(oversized)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceed maximum")

	// 5. Undersized (<64x32) rejected.
	undersized := makeSkinPNG(t, 32, 32, faceCol, color.NRGBA{})
	_, err = ExtractFace(undersized)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "smaller than minimum")

	// 6. Corrupt PNG rejected.
	_, err = ExtractFace([]byte("not a png"))
	require.Error(t, err)

	// 7. Nearest-neighbor scaling preserves razor-sharp exact pixel blocks.
	for _, size := range []int{8, 16, 24, 32, 64} {
		scaled := ScaleNearest(face64, size)
		assert.Equal(t, image.Rect(0, 0, size, size), scaled.Bounds())
		factor := size / 8
		// Top-left block (0,0) must be hatCol; block (0,2) must be faceCol.
		for oy := 0; oy < factor; oy++ {
			for ox := 0; ox < factor; ox++ {
				assert.Equal(t, hatCol, scaled.NRGBAAt(ox, oy))
				assert.Equal(t, faceCol, scaled.NRGBAAt(ox, 2*factor+oy))
			}
		}
	}
}

func TestService_MojangFetchCacheAndMultiSize(t *testing.T) {
	applog.InitTest()

	faceCol := color.NRGBA{R: 180, G: 120, B: 80, A: 255}
	hatCol := color.NRGBA{R: 10, G: 200, B: 90, A: 255}
	skinBytes := makeSkinPNG(t, 64, 64, faceCol, hatCol)
	texHash := strings.Repeat("abcdef01", 8)
	profileBytes := makeMojangProfileJSON(t, "http://textures.minecraft.net/texture/"+texHash)

	var profileHits, skinHits atomic.Int32
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case "https://sessionserver.mojang.com/session/minecraft/profile/069a79f444e94726a5befca90e38aaf5":
			profileHits.Add(1)
			return makeResponse(http.StatusOK, profileBytes, "application/json"), nil
		case "https://textures.minecraft.net/texture/" + texHash:
			skinHits.Add(1)
			return makeResponse(http.StatusOK, skinBytes, "image/png"), nil
		default:
			t.Fatalf("unexpected outbound request URL: %s", req.URL.String())
			return nil, nil
		}
	})

	svc := New(Options{Transport: transport})

	// 1. First fetch (dashed UUID, default size 32).
	res32, err := svc.GetAvatar(context.Background(), "069a79f4-44e9-4726-a5be-fca90e38aaf5", 32)
	require.NoError(t, err)
	assert.Equal(t, SourceMojang, res32.Source)
	assert.Equal(t, 32, res32.Size)
	assert.NotEmpty(t, res32.ETag)
	assert.Equal(t, int32(1), profileHits.Load())
	assert.Equal(t, int32(1), skinHits.Load())

	decoded32, err := png.Decode(bytes.NewReader(res32.PNG))
	require.NoError(t, err)
	assert.Equal(t, image.Rect(0, 0, 32, 32), decoded32.Bounds())

	// 2. Second request for different size (16) and undashed UUID hits cache (0 new Mojang calls).
	res16, err := svc.GetAvatar(context.Background(), "069A79F444E94726A5BEFCA90E38AAF5", 16)
	require.NoError(t, err)
	assert.Equal(t, SourceMojang, res16.Source)
	assert.Equal(t, 16, res16.Size)
	assert.NotEqual(t, res32.ETag, res16.ETag)
	assert.Equal(t, int32(1), profileHits.Load())
	assert.Equal(t, int32(1), skinHits.Load())

	// 3. Repeat size 32 returns identical cached bytes + ETag.
	res32Again, err := svc.GetAvatar(context.Background(), "069a79f4-44e9-4726-a5be-fca90e38aaf5", 32)
	require.NoError(t, err)
	assert.Equal(t, res32.ETag, res32Again.ETag)
	assert.Equal(t, res32.PNG, res32Again.PNG)
	assert.Equal(t, 1, svc.CacheLen())

	// 4. Invalid UUID returns ErrInvalidUUID without touching Mojang.
	_, err = svc.GetAvatar(context.Background(), "invalid-uuid", 32)
	assert.ErrorIs(t, err, ErrInvalidUUID)
}

func TestService_FallbacksAndNegativeTTLRecovery(t *testing.T) {
	applog.InitTest()

	texHash := strings.Repeat("12345678", 8)
	goodSkin := makeSkinPNG(t, 64, 64, color.NRGBA{R: 12, G: 34, B: 56, A: 255}, color.NRGBA{})

	cases := []struct {
		name      string
		transport roundTripFunc
	}{
		{
			name: "mojang 404",
			transport: func(*http.Request) (*http.Response, error) {
				return makeResponse(http.StatusNotFound, nil, ""), nil
			},
		},
		{
			name: "mojang 429",
			transport: func(*http.Request) (*http.Response, error) {
				return makeResponse(http.StatusTooManyRequests, nil, ""), nil
			},
		},
		{
			name: "network error",
			transport: func(*http.Request) (*http.Response, error) {
				return nil, errors.New("dial tcp: offline")
			},
		},
		{
			name: "blocked redirect",
			transport: func(*http.Request) (*http.Response, error) {
				resp := makeResponse(http.StatusFound, nil, "")
				resp.Header.Set("Location", "http://169.254.169.254/latest/meta-data/")
				return resp, nil
			},
		},
		{
			name: "oversized profile body >256KiB",
			transport: func(*http.Request) (*http.Response, error) {
				return makeResponse(http.StatusOK, bytes.Repeat([]byte("a"), maxResponseBytes+10), "application/json"), nil
			},
		},
		{
			name: "invalid profile json",
			transport: func(*http.Request) (*http.Response, error) {
				return makeResponse(http.StatusOK, []byte("{bad-json"), "application/json"), nil
			},
		},
		{
			name: "missing textures property",
			transport: func(*http.Request) (*http.Response, error) {
				return makeResponse(http.StatusOK, []byte(`{"id":"1","properties":[]}`), "application/json"), nil
			},
		},
		{
			name: "invalid textures base64",
			transport: func(*http.Request) (*http.Response, error) {
				return makeResponse(http.StatusOK, []byte(`{"properties":[{"name":"textures","value":"!!!not-base64!!!"}]}`), "application/json"), nil
			},
		},
		{
			name: "invalid textures json",
			transport: func(*http.Request) (*http.Response, error) {
				val := base64.StdEncoding.EncodeToString([]byte("{broken"))
				return makeResponse(http.StatusOK, []byte(`{"properties":[{"name":"textures","value":"`+val+`"}]}`), "application/json"), nil
			},
		},
		{
			name: "empty skin url",
			transport: func(*http.Request) (*http.Response, error) {
				val := base64.StdEncoding.EncodeToString([]byte(`{"textures":{}}`))
				return makeResponse(http.StatusOK, []byte(`{"properties":[{"name":"textures","value":"`+val+`"}]}`), "application/json"), nil
			},
		},
		{
			name: "ssrf non-mojang skin host rejected",
			transport: func(req *http.Request) (*http.Response, error) {
				if strings.HasPrefix(req.URL.String(), mojangProfileBaseURL) {
					return makeResponse(http.StatusOK, makeMojangProfileJSON(t, "https://169.254.169.254/texture/"+texHash), "application/json"), nil
				}
				t.Fatalf("SSRF guard failed — fetched disallowed host: %s", req.URL.String())
				return nil, nil
			},
		},
		{
			name: "corrupt skin png",
			transport: func(req *http.Request) (*http.Response, error) {
				if strings.HasPrefix(req.URL.String(), mojangProfileBaseURL) {
					return makeResponse(http.StatusOK, makeMojangProfileJSON(t, "https://textures.minecraft.net/texture/"+texHash), "application/json"), nil
				}
				return makeResponse(http.StatusOK, []byte("corrupt-png"), "image/png"), nil
			},
		},
		{
			name: "skin fetch 503",
			transport: func(req *http.Request) (*http.Response, error) {
				if strings.HasPrefix(req.URL.String(), mojangProfileBaseURL) {
					return makeResponse(http.StatusOK, makeMojangProfileJSON(t, "https://textures.minecraft.net/texture/"+texHash), "application/json"), nil
				}
				return makeResponse(http.StatusServiceUnavailable, nil, ""), nil
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := New(Options{Transport: tc.transport})
			res, err := svc.GetAvatar(context.Background(), "00000000-0000-0000-0000-000000000000", 32)
			require.NoError(t, err)
			assert.Equal(t, SourceFallback, res.Source)
			img, err := png.Decode(bytes.NewReader(res.PNG))
			require.NoError(t, err)
			assert.Equal(t, image.Rect(0, 0, 32, 32), img.Bounds())
		})
	}

	// Verify negative TTL caching + recovery after expiry.
	var mu sync.Mutex
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	var failUpstream atomic.Bool
	failUpstream.Store(true)
	var calls atomic.Int32

	svc := New(Options{
		NegativeTTL: 10 * time.Minute,
		PositiveTTL: 6 * time.Hour,
		Now:         getNow,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls.Add(1)
			if failUpstream.Load() {
				return makeResponse(http.StatusTooManyRequests, nil, ""), nil
			}
			if strings.HasPrefix(req.URL.String(), mojangProfileBaseURL) {
				return makeResponse(http.StatusOK, makeMojangProfileJSON(t, "https://textures.minecraft.net/texture/"+texHash), "application/json"), nil
			}
			return makeResponse(http.StatusOK, goodSkin, "image/png"), nil
		}),
	})

	uuid := "00000000-0000-0000-0000-000000000001"
	r1, err := svc.GetAvatar(context.Background(), uuid, 32)
	require.NoError(t, err)
	assert.Equal(t, SourceFallback, r1.Source)
	assert.Equal(t, int32(1), calls.Load())

	// Within 10m negative TTL -> served from cache without calling Mojang.
	mu.Lock()
	now = now.Add(5 * time.Minute)
	mu.Unlock()
	r2, err := svc.GetAvatar(context.Background(), uuid, 32)
	require.NoError(t, err)
	assert.Equal(t, SourceFallback, r2.Source)
	assert.Equal(t, int32(1), calls.Load())

	// Past 10m negative TTL -> retries Mojang and recovers cleanly!
	failUpstream.Store(false)
	mu.Lock()
	now = now.Add(6 * time.Minute)
	mu.Unlock()
	r3, err := svc.GetAvatar(context.Background(), uuid, 32)
	require.NoError(t, err)
	assert.Equal(t, SourceMojang, r3.Source)
	assert.Equal(t, int32(3), calls.Load()) // +1 profile, +1 skin
}

func TestService_LRUEvictionAndPositiveTTL(t *testing.T) {
	applog.InitTest()

	var mu sync.Mutex
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	texHash := strings.Repeat("fedcba98", 8)
	skinBytes := makeSkinPNG(t, 64, 64, color.NRGBA{R: 50, G: 100, B: 150, A: 255}, color.NRGBA{})

	var fetches atomic.Int32
	svc := New(Options{
		MaxEntries:  2,
		PositiveTTL: 6 * time.Hour,
		Now:         getNow,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasPrefix(req.URL.String(), mojangProfileBaseURL) {
				fetches.Add(1)
				return makeResponse(http.StatusOK, makeMojangProfileJSON(t, "https://textures.minecraft.net/texture/"+texHash), "application/json"), nil
			}
			return makeResponse(http.StatusOK, skinBytes, "image/png"), nil
		}),
	})

	uuidA := "00000000-0000-0000-0000-00000000000a"
	uuidB := "00000000-0000-0000-0000-00000000000b"
	uuidC := "00000000-0000-0000-0000-00000000000c"

	_, err := svc.GetAvatar(context.Background(), uuidA, 16)
	require.NoError(t, err)
	_, err = svc.GetAvatar(context.Background(), uuidB, 16)
	require.NoError(t, err)
	assert.Equal(t, int32(2), fetches.Load())

	// Touch A so B becomes least recently used.
	_, err = svc.GetAvatar(context.Background(), uuidA, 16)
	require.NoError(t, err)
	assert.Equal(t, int32(2), fetches.Load())

	// Insert C -> evicts B, keeping A and C.
	_, err = svc.GetAvatar(context.Background(), uuidC, 16)
	require.NoError(t, err)
	assert.Equal(t, 2, svc.CacheLen())
	assert.Equal(t, int32(3), fetches.Load())

	// A is still cached; B must re-fetch.
	_, err = svc.GetAvatar(context.Background(), uuidA, 16)
	require.NoError(t, err)
	assert.Equal(t, int32(3), fetches.Load())

	_, err = svc.GetAvatar(context.Background(), uuidB, 16)
	require.NoError(t, err)
	assert.Equal(t, int32(4), fetches.Load())

	// Advance clock past positive TTL -> A expires and re-fetches.
	mu.Lock()
	now = now.Add(6*time.Hour + time.Second)
	mu.Unlock()
	_, err = svc.GetAvatar(context.Background(), uuidA, 16)
	require.NoError(t, err)
	assert.Equal(t, int32(5), fetches.Load())
}

func TestService_SingleflightDeduplication(t *testing.T) {
	applog.InitTest()

	texHash := strings.Repeat("99887766", 8)
	skinBytes := makeSkinPNG(t, 64, 64, color.NRGBA{R: 220, G: 50, B: 50, A: 255}, color.NRGBA{})
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	var profileCalls, skinCalls atomic.Int32

	svc := New(Options{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasPrefix(req.URL.String(), mojangProfileBaseURL) {
				profileCalls.Add(1)
				select {
				case started <- struct{}{}:
				default:
				}
				<-gate
				return makeResponse(http.StatusOK, makeMojangProfileJSON(t, "https://textures.minecraft.net/texture/"+texHash), "application/json"), nil
			}
			skinCalls.Add(1)
			return makeResponse(http.StatusOK, skinBytes, "image/png"), nil
		}),
	})

	const viewers = 50
	uuid := "069a79f4-44e9-4726-a5be-fca90e38aaf5"
	results := make([]*Result, viewers)
	errs := make([]error, viewers)
	var wg sync.WaitGroup
	wg.Add(viewers)

	for i := 0; i < viewers; i++ {
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = svc.GetAvatar(context.Background(), uuid, 32)
		}(i)
	}

	// Wait until the single outbound Mojang request is in flight, then also test
	// that a canceled caller exits promptly without aborting the shared fetch.
	<-started
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, cancelErr := svc.GetAvatar(cancelCtx, uuid, 32)
	assert.ErrorIs(t, cancelErr, context.Canceled)

	close(gate)
	wg.Wait()

	assert.Equal(t, int32(1), profileCalls.Load(), "50 concurrent viewers must trigger exactly 1 Mojang profile fetch")
	assert.Equal(t, int32(1), skinCalls.Load(), "50 concurrent viewers must trigger exactly 1 Mojang skin fetch")

	for i := 0; i < viewers; i++ {
		require.NoError(t, errs[i])
		require.NotNil(t, results[i])
		assert.Equal(t, SourceMojang, results[i].Source)
		assert.Equal(t, results[0].ETag, results[i].ETag)
		assert.Equal(t, results[0].PNG, results[i].PNG)
	}
}

func TestDefaultsAndLogSanitizer(t *testing.T) {
	t.Parallel()

	svc := New(Options{})
	assert.Equal(t, defaultTimeout, svc.timeout)
	assert.Equal(t, defaultMaxEntries, svc.maxEntries)
	assert.Equal(t, defaultPositiveTTL, svc.positiveTTL)
	assert.Equal(t, defaultNegativeTTL, svc.negativeTTL)
	assert.NotNil(t, svc.client.Transport)

	// Redirect blocking callback must always return http.ErrUseLastResponse.
	assert.ErrorIs(t, svc.client.CheckRedirect(nil, nil), http.ErrUseLastResponse)

	// Log sanitizer strips CR/LF injection characters.
	assert.Equal(t, "abcdef", sanitizeLog("ab\rcd\nef"))
}

func TestParseUsername(t *testing.T) {
	t.Parallel()

	got, err := ParseUsername("Variiuz")
	require.NoError(t, err)
	assert.Equal(t, "variiuz", got)

	got2, err := ParseUsername("Kael_09")
	require.NoError(t, err)
	assert.Equal(t, "kael_09", got2)

	for _, bad := range []string{"", "ab", "way_too_long_username_123", "bad-name", "../etc", "has space", "bad\r\n"} {
		_, err := ParseUsername(bad)
		assert.ErrorIs(t, err, ErrInvalidUUID, "input=%q", bad)
	}
}

func TestService_GetAvatarByIdentifierUsernameResolutionAndCache(t *testing.T) {
	applog.InitTest()

	faceCol := color.NRGBA{R: 170, G: 110, B: 70, A: 255}
	hatCol := color.NRGBA{R: 30, G: 180, B: 220, A: 255}
	skinBytes := makeSkinPNG(t, 64, 64, faceCol, hatCol)
	texHash := strings.Repeat("cafe1234", 8)
	profileBytes := makeMojangProfileJSON(t, "https://textures.minecraft.net/texture/"+texHash)

	var mu sync.Mutex
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	var nameCalls, profileCalls, skinCalls atomic.Int32
	svc := New(Options{
		MaxEntries:  2,
		PositiveTTL: 6 * time.Hour,
		NegativeTTL: 10 * time.Minute,
		Now:         getNow,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://api.mojang.com/users/profiles/minecraft/variiuz":
				nameCalls.Add(1)
				return makeResponse(http.StatusOK, []byte(`{"id":"069a79f444e94726a5befca90e38aaf5","name":"Variiuz"}`), "application/json"), nil
			case "https://api.mojang.com/users/profiles/minecraft/unknownuser":
				nameCalls.Add(1)
				return makeResponse(http.StatusNotFound, nil, ""), nil
			case "https://api.mojang.com/users/profiles/minecraft/badjsonuser":
				nameCalls.Add(1)
				return makeResponse(http.StatusOK, []byte("{bad"), "application/json"), nil
			case "https://api.mojang.com/users/profiles/minecraft/baduuiduser":
				nameCalls.Add(1)
				return makeResponse(http.StatusOK, []byte(`{"id":"invalid","name":"baduuiduser"}`), "application/json"), nil
			case "https://sessionserver.mojang.com/session/minecraft/profile/069a79f444e94726a5befca90e38aaf5":
				profileCalls.Add(1)
				return makeResponse(http.StatusOK, profileBytes, "application/json"), nil
			case "https://textures.minecraft.net/texture/" + texHash:
				skinCalls.Add(1)
				return makeResponse(http.StatusOK, skinBytes, "image/png"), nil
			default:
				t.Fatalf("unexpected outbound request URL: %s", req.URL.String())
				return nil, nil
			}
		}),
	})

	// 1. Lookup by mixed-case username resolves UUID via api.mojang.com and renders Mojang skin.
	res1, err := svc.GetAvatarByIdentifier(context.Background(), "Variiuz", 16)
	require.NoError(t, err)
	assert.Equal(t, SourceMojang, res1.Source)
	assert.Equal(t, 16, res1.Size)
	assert.Equal(t, int32(1), nameCalls.Load())
	assert.Equal(t, int32(1), profileCalls.Load())
	assert.Equal(t, int32(1), skinCalls.Load())

	// 2. Different casing hits lowercase username cache + UUID avatar cache (0 new calls).
	res2, err := svc.GetAvatarByIdentifier(context.Background(), "VARIIUZ", 32)
	require.NoError(t, err)
	assert.Equal(t, SourceMojang, res2.Source)
	assert.Equal(t, int32(1), nameCalls.Load())
	assert.Equal(t, int32(1), profileCalls.Load())

	// 3. Direct UUID identifier also works through GetAvatarByIdentifier.
	resUUID, err := svc.GetAvatarByIdentifier(context.Background(), "069a79f4-44e9-4726-a5be-fca90e38aaf5", 16)
	require.NoError(t, err)
	assert.Equal(t, res1.ETag, resUUID.ETag)

	// 4. Unknown username (404), malformed JSON, and invalid UUID return deterministic fallback (never error).
	for _, uname := range []string{"UnknownUser", "BadJsonUser", "BadUuidUser"} {
		fb, err := svc.GetAvatarByIdentifier(context.Background(), uname, 16)
		require.NoError(t, err)
		assert.Equal(t, SourceFallback, fb.Source)
		img, decErr := png.Decode(bytes.NewReader(fb.PNG))
		require.NoError(t, decErr)
		assert.Equal(t, image.Rect(0, 0, 16, 16), img.Bounds())
	}

	// 5. Invalid identifier returns ErrInvalidUUID.
	_, err = svc.GetAvatarByIdentifier(context.Background(), "not-a-valid-id!", 16)
	assert.ErrorIs(t, err, ErrInvalidUUID)

	// 6. Expiry after TTL triggers fresh lookup.
	mu.Lock()
	now = now.Add(6*time.Hour + time.Minute)
	mu.Unlock()
	resAfterTTL, err := svc.GetAvatarByIdentifier(context.Background(), "Variiuz", 16)
	require.NoError(t, err)
	assert.Equal(t, SourceMojang, resAfterTTL.Source)
}
