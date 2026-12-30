// Package playeravatar fetches, crops, composites, caches, and serves crisp 2D
// Minecraft player head PNGs using 100% Go stdlib image processing and
// SSRF-hardened Mojang API requests with deterministic offline Steve/Alex
// fallbacks.
package playeravatar

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/netutil"
)

const (
	// DefaultSize is the default rendered avatar dimension (32x32 pixels).
	DefaultSize = 32

	// SourceMojang indicates the avatar was rendered from Mojang's skin CDN.
	SourceMojang = "mojang"
	// SourceFallback indicates the deterministic embedded Steve/Alex fallback was served.
	SourceFallback = "fallback"

	defaultTimeout     = 3 * time.Second
	defaultMaxEntries  = 2048
	defaultPositiveTTL = 6 * time.Hour
	defaultNegativeTTL = 10 * time.Minute

	maxResponseBytes = 256 * 1024 // 256 KiB cap for profile JSON & skin PNG bodies
	maxSkinDimension = 128        // reject oversized PNGs (>128x128) before decode allocation
	minSkinWidth     = 64
	minSkinHeight    = 32

	mojangProfileBaseURL  = "https://sessionserver.mojang.com/session/minecraft/profile/"
	mojangUsernameBaseURL = "https://api.mojang.com/users/profiles/minecraft/"
	mojangTextureBaseURL  = "https://textures.minecraft.net/texture/"
	mojangTextureHost     = "textures.minecraft.net"
	mojangTexturePrefix   = "/texture/"
	avatarUserAgent       = "AelionCloud-AvatarProxy/1.0"

	minUsernameLen = 3
	maxUsernameLen = 16
)

// ErrInvalidUUID is returned when a supplied player UUID is not a valid
// canonical dashed (36-char) or undashed (32-char) Minecraft hex UUID.
var ErrInvalidUUID = errors.New("invalid minecraft player uuid")

var logSanitizer = strings.NewReplacer("\r", "", "\n", "")

func sanitizeLog(s string) string {
	return logSanitizer.Replace(s)
}

// Options configures a playeravatar Service.
type Options struct {
	// Transport overrides the outbound HTTP RoundTripper (primarily for unit
	// tests). When nil, netutil.SafeHTTPTransport is used. Redirects are ALWAYS
	// blocked regardless of Transport.
	Transport http.RoundTripper
	// Timeout bounds each outbound Mojang HTTP request. Defaults to 3s.
	Timeout time.Duration
	// MaxEntries bounds the in-memory LRU avatar cache. Defaults to 2048.
	MaxEntries int
	// PositiveTTL controls how long fetched Mojang skins are cached. Defaults to 6h.
	PositiveTTL time.Duration
	// NegativeTTL controls how long fallback results after a transient Mojang
	// failure are cached. Defaults to 10m.
	NegativeTTL time.Duration
	// Now overrides time.Now for deterministic tests.
	Now func() time.Time
	// Logger overrides the default structured logger.
	Logger *slog.Logger
}

// Result holds a rendered avatar PNG along with its ETag and provenance.
type Result struct {
	PNG    []byte
	ETag   string
	Source string
	Size   int
}

type cacheEntry struct {
	key       string
	face8x8   *image.NRGBA
	source    string
	expiresAt time.Time

	encMu sync.Mutex
	pngs  map[int][]byte
	etags map[int]string
}

func (e *cacheEntry) render(size int) (*Result, error) {
	size = ClampSize(size)
	e.encMu.Lock()
	if data, ok := e.pngs[size]; ok {
		etag := e.etags[size]
		e.encMu.Unlock()
		return &Result{
			PNG:    data,
			ETag:   etag,
			Source: e.source,
			Size:   size,
		}, nil
	}
	e.encMu.Unlock()

	scaled := ScaleNearest(e.face8x8, size)
	encoded, err := EncodePNG(scaled)
	if err != nil {
		return nil, err
	}
	etag := ComputeETag(encoded)

	e.encMu.Lock()
	if e.pngs == nil {
		e.pngs = make(map[int][]byte, 2)
		e.etags = make(map[int]string, 2)
	}
	e.pngs[size] = encoded
	e.etags[size] = etag
	e.encMu.Unlock()

	return &Result{
		PNG:    encoded,
		ETag:   etag,
		Source: e.source,
		Size:   size,
	}, nil
}

type inflightCall struct {
	done  chan struct{}
	entry *cacheEntry
}

type usernameCacheEntry struct {
	key       string
	uuid      string
	found     bool
	expiresAt time.Time
}

type usernameInflightCall struct {
	done  chan struct{}
	entry *usernameCacheEntry
}

// Service fetches, composites, and caches Minecraft player head avatars.
type Service struct {
	client      *http.Client
	timeout     time.Duration
	maxEntries  int
	positiveTTL time.Duration
	negativeTTL time.Duration
	now         func() time.Time
	log         *slog.Logger

	mu      sync.Mutex
	entries map[string]*list.Element
	lru     *list.List

	sfMu     sync.Mutex
	inflight map[string]*inflightCall

	userMu      sync.Mutex
	userEntries map[string]*list.Element
	userLRU     *list.List

	userSFMu     sync.Mutex
	userInflight map[string]*usernameInflightCall

	fetchSem chan struct{}
}

const maxConcurrentAvatarFetches = 24

// New constructs a new SSRF-hardened player avatar service.
func New(opts Options) *Service {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxEntries := opts.MaxEntries
	if maxEntries <= 0 {
		maxEntries = defaultMaxEntries
	}
	positiveTTL := opts.PositiveTTL
	if positiveTTL <= 0 {
		positiveTTL = defaultPositiveTTL
	}
	negativeTTL := opts.NegativeTTL
	if negativeTTL <= 0 {
		negativeTTL = defaultNegativeTTL
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	logger := opts.Logger
	if logger == nil {
		logger = applog.With("playeravatar")
	}

	transport := opts.Transport
	if transport == nil {
		transport = netutil.SafeHTTPTransport(netutil.SafeDialOptions{
			Timeout: timeout,
		})
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &Service{
		client:       client,
		timeout:      timeout,
		maxEntries:   maxEntries,
		positiveTTL:  positiveTTL,
		negativeTTL:  negativeTTL,
		now:          nowFn,
		log:          logger,
		entries:      make(map[string]*list.Element, 64),
		lru:          list.New(),
		fetchSem:     make(chan struct{}, maxConcurrentAvatarFetches),
		inflight:     make(map[string]*inflightCall),
		userEntries:  make(map[string]*list.Element, 64),
		userLRU:      list.New(),
		userInflight: make(map[string]*usernameInflightCall),
	}
}

// ParseUsername validates a Minecraft player username (3-16 ASCII chars in
// [A-Za-z0-9_]) and returns a freshly constructed lowercase canonical string.
func ParseUsername(raw string) (string, error) {
	if len(raw) < minUsernameLen || len(raw) > maxUsernameLen {
		return "", ErrInvalidUUID
	}
	clean := make([]byte, len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c >= '0' && c <= '9':
			clean[i] = c
		case c >= 'a' && c <= 'z':
			clean[i] = c
		case c >= 'A' && c <= 'Z':
			clean[i] = c + ('a' - 'A')
		case c == '_':
			clean[i] = c
		default:
			return "", ErrInvalidUUID
		}
	}
	return string(clean), nil
}

// ParseUUID validates a Minecraft player UUID in either canonical dashed
// (`xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`) or undashed 32-hex form.
// It returns the freshly re-encoded lowercase 32-hex string and raw 16 bytes.
func ParseUUID(raw string) (string, [16]byte, error) {
	var out [16]byte
	var hexBuf [32]byte

	switch len(raw) {
	case 32:
		copy(hexBuf[:], raw)
	case 36:
		if raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
			return "", out, ErrInvalidUUID
		}
		copy(hexBuf[0:8], raw[0:8])
		copy(hexBuf[8:12], raw[9:13])
		copy(hexBuf[12:16], raw[14:18])
		copy(hexBuf[16:20], raw[19:23])
		copy(hexBuf[20:32], raw[24:36])
	default:
		return "", out, ErrInvalidUUID
	}

	if _, err := hex.Decode(out[:], hexBuf[:]); err != nil {
		return "", [16]byte{}, ErrInvalidUUID
	}
	return hex.EncodeToString(out[:]), out, nil
}

// ParseSize parses an optional `?size=` query parameter and clamps it to the
// exact allowed integer set `{8, 16, 24, 32, 64}` (defaulting to 32).
func ParseSize(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultSize
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n <= 0 {
		return DefaultSize
	}
	return ClampSize(n)
}

// ClampSize clamps a requested pixel size to the exact allowed set
// `{8, 16, 24, 32, 64}` (values <= 0 default to 32).
func ClampSize(n int) int {
	switch {
	case n <= 0:
		return DefaultSize
	case n <= 8:
		return 8
	case n <= 16:
		return 16
	case n <= 24:
		return 24
	case n <= 32:
		return 32
	default:
		return 64
	}
}

// GetAvatarByIdentifier resolves and renders a player's 2D head PNG from either
// a canonical Minecraft UUID (dashed or undashed) or a valid Minecraft username
// (`^[A-Za-z0-9_]{3,16}$`). Username lookups resolve via Mojang's official
// api.mojang.com profile endpoint and cache lowercase(username) -> uuid in the
// bounded 6h LRU cache, falling back deterministically to Steve/Alex on 404 or
// transient errors.
func (s *Service) GetAvatarByIdentifier(ctx context.Context, rawID string, size int) (*Result, error) {
	if undashed, rawBytes, err := ParseUUID(rawID); err == nil {
		return s.getAvatarByParsedUUID(ctx, undashed, rawBytes, size)
	}
	lowerName, err := ParseUsername(rawID)
	if err != nil {
		return nil, ErrInvalidUUID
	}
	entry, err := s.resolveUsernameSingleflight(ctx, lowerName)
	if err != nil {
		return nil, err
	}
	if entry.found && entry.uuid != "" {
		return s.GetAvatar(ctx, entry.uuid, size)
	}
	return s.fallbackAvatarForUsername(lowerName, size)
}

func (s *Service) getAvatarByParsedUUID(ctx context.Context, undashed string, rawBytes [16]byte, size int) (*Result, error) {
	targetSize := ClampSize(size)

	if entry := s.cacheGet(undashed); entry != nil {
		return entry.render(targetSize)
	}

	entry, err := s.resolveSingleflight(ctx, undashed, rawBytes)
	if err != nil {
		return nil, err
	}
	return entry.render(targetSize)
}

func (s *Service) fallbackAvatarForUsername(lowerName string, size int) (*Result, error) {
	sum := sha256.Sum256([]byte("OfflinePlayer:" + lowerName))
	var offlineUUID [16]byte
	copy(offlineUUID[:], sum[:16])
	entry := &cacheEntry{
		key:     "user:" + lowerName,
		face8x8: fallbackFace8x8(offlineUUID),
		source:  SourceFallback,
	}
	return entry.render(ClampSize(size))
}

func (s *Service) userCacheGet(lowerName string) *usernameCacheEntry {
	now := s.now()
	s.userMu.Lock()
	defer s.userMu.Unlock()

	elem, ok := s.userEntries[lowerName]
	if !ok {
		return nil
	}
	entry := elem.Value.(*usernameCacheEntry)
	if !now.Before(entry.expiresAt) {
		s.userLRU.Remove(elem)
		delete(s.userEntries, lowerName)
		return nil
	}
	s.userLRU.MoveToFront(elem)
	return entry
}

func (s *Service) userCachePut(entry *usernameCacheEntry) {
	s.userMu.Lock()
	defer s.userMu.Unlock()

	if elem, ok := s.userEntries[entry.key]; ok {
		elem.Value = entry
		s.userLRU.MoveToFront(elem)
		return
	}
	elem := s.userLRU.PushFront(entry)
	s.userEntries[entry.key] = elem
	for s.userLRU.Len() > s.maxEntries {
		back := s.userLRU.Back()
		if back == nil {
			break
		}
		evicted := back.Value.(*usernameCacheEntry)
		s.userLRU.Remove(back)
		delete(s.userEntries, evicted.key)
	}
}

func (s *Service) resolveUsernameSingleflight(ctx context.Context, lowerName string) (*usernameCacheEntry, error) {
	if cached := s.userCacheGet(lowerName); cached != nil {
		return cached, nil
	}

	s.userSFMu.Lock()
	if call, ok := s.userInflight[lowerName]; ok {
		s.userSFMu.Unlock()
		select {
		case <-call.done:
			return call.entry, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if cached := s.userCacheGet(lowerName); cached != nil {
		s.userSFMu.Unlock()
		return cached, nil
	}

	if s.fetchSem != nil {
		select {
		case s.fetchSem <- struct{}{}:
		default:
			s.userSFMu.Unlock()
			return &usernameCacheEntry{
				key:       lowerName,
				found:     false,
				expiresAt: s.now().Add(s.negativeTTL),
			}, nil
		}
	}

	call := &usernameInflightCall{done: make(chan struct{})}
	s.userInflight[lowerName] = call
	s.userSFMu.Unlock()

	go func() {
		if s.fetchSem != nil {
			defer func() { <-s.fetchSem }()
		}
		fetchCtx, cancel := context.WithTimeout(context.Background(), s.timeout*2)
		defer cancel()

		entry := s.fetchUsernameEntry(fetchCtx, lowerName)
		s.userCachePut(entry)

		call.entry = entry
		close(call.done)

		s.userSFMu.Lock()
		delete(s.userInflight, lowerName)
		s.userSFMu.Unlock()
	}()

	select {
	case <-call.done:
		return call.entry, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type mojangUsernameResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Service) fetchUsernameEntry(ctx context.Context, lowerName string) *usernameCacheEntry {
	now := s.now()
	targetURL := mojangUsernameBaseURL + lowerName
	body, err := s.fetchBounded(ctx, targetURL, "application/json")
	if err != nil {
		s.log.Debug("Falling back to default avatar for unresolved username",
			"username", sanitizeLog(lowerName),
			"reason", sanitizeLog(err.Error()),
		)
		return &usernameCacheEntry{
			key:       lowerName,
			found:     false,
			expiresAt: now.Add(s.negativeTTL),
		}
	}
	var resp mojangUsernameResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return &usernameCacheEntry{
			key:       lowerName,
			found:     false,
			expiresAt: now.Add(s.negativeTTL),
		}
	}
	undashed, _, err := ParseUUID(resp.ID)
	if err != nil {
		return &usernameCacheEntry{
			key:       lowerName,
			found:     false,
			expiresAt: now.Add(s.negativeTTL),
		}
	}
	return &usernameCacheEntry{
		key:       lowerName,
		uuid:      undashed,
		found:     true,
		expiresAt: now.Add(s.positiveTTL),
	}
}

// GetAvatar resolves and renders a player's 2D head PNG at the requested size.
// Invalid UUIDs return ErrInvalidUUID; Mojang outages or missing skins never
// error and instead return a deterministic Steve/Alex fallback PNG.
func (s *Service) GetAvatar(ctx context.Context, rawUUID string, size int) (*Result, error) {
	undashed, rawBytes, err := ParseUUID(rawUUID)
	if err != nil {
		return nil, err
	}
	return s.getAvatarByParsedUUID(ctx, undashed, rawBytes, size)
}

func (s *Service) cacheGet(key string) *cacheEntry {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()

	elem, ok := s.entries[key]
	if !ok {
		return nil
	}
	entry := elem.Value.(*cacheEntry)
	if !now.Before(entry.expiresAt) {
		s.lru.Remove(elem)
		delete(s.entries, key)
		return nil
	}
	s.lru.MoveToFront(elem)
	return entry
}

func (s *Service) cachePut(entry *cacheEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if elem, ok := s.entries[entry.key]; ok {
		elem.Value = entry
		s.lru.MoveToFront(elem)
		return
	}
	elem := s.lru.PushFront(entry)
	s.entries[entry.key] = elem
	for s.lru.Len() > s.maxEntries {
		back := s.lru.Back()
		if back == nil {
			break
		}
		evicted := back.Value.(*cacheEntry)
		s.lru.Remove(back)
		delete(s.entries, evicted.key)
	}
}

// CacheLen returns the current number of cached UUID entries.
func (s *Service) CacheLen() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}

func (s *Service) resolveSingleflight(ctx context.Context, undashed string, rawBytes [16]byte) (*cacheEntry, error) {
	s.sfMu.Lock()
	if call, ok := s.inflight[undashed]; ok {
		s.sfMu.Unlock()
		select {
		case <-call.done:
			return call.entry, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	// A fetch may have finished between the caller's cache miss and the lock.
	if entry := s.cacheGet(undashed); entry != nil {
		s.sfMu.Unlock()
		return entry, nil
	}

	if s.fetchSem != nil {
		select {
		case s.fetchSem <- struct{}{}:
		default:
			s.sfMu.Unlock()
			return &cacheEntry{
				key:       undashed,
				face8x8:   fallbackFace8x8(rawBytes),
				source:    SourceFallback,
				expiresAt: s.now().Add(s.negativeTTL),
			}, nil
		}
	}

	call := &inflightCall{done: make(chan struct{})}
	s.inflight[undashed] = call
	s.sfMu.Unlock()

	// Run the outbound fetch on a detached bounded context so a single aborted
	// caller does not cancel a shared singleflight lookup for other waiters.
	go func() {
		if s.fetchSem != nil {
			defer func() { <-s.fetchSem }()
		}
		fetchCtx, cancel := context.WithTimeout(context.Background(), s.timeout*2)
		defer cancel()

		entry := s.fetchEntry(fetchCtx, undashed, rawBytes)
		s.cachePut(entry)

		call.entry = entry
		close(call.done)

		s.sfMu.Lock()
		delete(s.inflight, undashed)
		s.sfMu.Unlock()
	}()

	select {
	case <-call.done:
		return call.entry, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) fetchEntry(ctx context.Context, undashed string, rawBytes [16]byte) *cacheEntry {
	face, err := s.fetchMojangFace(ctx, undashed)
	now := s.now()
	if err != nil {
		s.log.Debug("Falling back to default player avatar",
			"uuid", sanitizeLog(undashed),
			"reason", sanitizeLog(err.Error()),
		)
		return &cacheEntry{
			key:       undashed,
			face8x8:   fallbackFace8x8(rawBytes),
			source:    SourceFallback,
			expiresAt: now.Add(s.negativeTTL),
		}
	}
	return &cacheEntry{
		key:       undashed,
		face8x8:   face,
		source:    SourceMojang,
		expiresAt: now.Add(s.positiveTTL),
	}
}

type mojangProfileResponse struct {
	ID         string                  `json:"id"`
	Name       string                  `json:"name"`
	Properties []mojangProfileProperty `json:"properties"`
}

type mojangProfileProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type mojangTexturesPayload struct {
	Textures struct {
		Skin *struct {
			URL string `json:"url"`
		} `json:"SKIN"`
	} `json:"textures"`
}

func (s *Service) fetchMojangFace(ctx context.Context, undashed string) (*image.NRGBA, error) {
	profileURL := mojangProfileBaseURL + undashed
	profileBody, err := s.fetchBounded(ctx, profileURL, "application/json")
	if err != nil {
		return nil, fmt.Errorf("profile fetch failed: %w", err)
	}

	var profile mojangProfileResponse
	if err := json.Unmarshal(profileBody, &profile); err != nil {
		return nil, fmt.Errorf("profile json decode failed: %w", err)
	}

	rawSkinURL, err := extractSkinURL(profile.Properties)
	if err != nil {
		return nil, err
	}

	safeTextureURL, err := ValidateTextureURL(rawSkinURL)
	if err != nil {
		return nil, err
	}

	skinBytes, err := s.fetchBounded(ctx, safeTextureURL, "image/png")
	if err != nil {
		return nil, fmt.Errorf("skin fetch failed: %w", err)
	}

	face, err := ExtractFace(skinBytes)
	if err != nil {
		return nil, fmt.Errorf("skin decode failed: %w", err)
	}
	return face, nil
}

func (s *Service) fetchBounded(ctx context.Context, targetURL, accept string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", avatarUserAgent)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseBytes {
		return nil, errors.New("upstream response exceeded 256 KiB limit")
	}
	return data, nil
}

func extractSkinURL(props []mojangProfileProperty) (string, error) {
	for _, prop := range props {
		if prop.Name != "textures" {
			continue
		}
		if len(prop.Value) == 0 || len(prop.Value) > maxResponseBytes {
			return "", errors.New("invalid textures property size")
		}
		decoded, err := base64.StdEncoding.DecodeString(prop.Value)
		if err != nil {
			return "", fmt.Errorf("textures base64 decode failed: %w", err)
		}
		if len(decoded) > maxResponseBytes {
			return "", errors.New("decoded textures payload exceeded limit")
		}
		var payload mojangTexturesPayload
		if err := json.Unmarshal(decoded, &payload); err != nil {
			return "", fmt.Errorf("textures json decode failed: %w", err)
		}
		if payload.Textures.Skin == nil || strings.TrimSpace(payload.Textures.Skin.URL) == "" {
			return "", errors.New("profile has no custom skin url")
		}
		return payload.Textures.Skin.URL, nil
	}
	return "", errors.New("profile missing textures property")
}

// ValidateTextureURL enforces a strict SSRF allowlist on Mojang skin URLs.
//
// Only exact host `textures.minecraft.net` (no port, no userinfo, no query, no
// fragment) with path `/texture/<hex>` is accepted. Mojang's signed profile
// JSON historically emits `http://textures.minecraft.net/texture/<hash>`, so
// both `https` and legacy `http` schemes are validated and normalized to a
// freshly constructed `https://textures.minecraft.net/texture/<hex>` URL so
// outbound traffic is always HTTPS and free of untrusted URL taint.
func ValidateTextureURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("empty skin texture url")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid skin texture url: %w", err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", fmt.Errorf("disallowed skin texture scheme %q", u.Scheme)
	}
	if u.User != nil {
		return "", errors.New("skin texture url must not contain userinfo")
	}
	if !strings.EqualFold(u.Host, mojangTextureHost) {
		return "", fmt.Errorf("disallowed skin texture host %q", u.Host)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("skin texture url must not contain query or fragment")
	}
	if !strings.HasPrefix(u.Path, mojangTexturePrefix) {
		return "", errors.New("skin texture path must start with /texture/")
	}

	textureID := strings.TrimPrefix(u.Path, mojangTexturePrefix)
	if len(textureID) == 0 || len(textureID) > 128 {
		return "", errors.New("invalid skin texture id length")
	}
	cleanID := make([]byte, len(textureID))
	for i := 0; i < len(textureID); i++ {
		c := textureID[i]
		switch {
		case c >= '0' && c <= '9':
			cleanID[i] = c
		case c >= 'a' && c <= 'f':
			cleanID[i] = c
		case c >= 'A' && c <= 'F':
			cleanID[i] = c + ('a' - 'A')
		default:
			return "", errors.New("skin texture id contains non-hex characters")
		}
	}
	return mojangTextureBaseURL + string(cleanID), nil
}

// ExtractFace decodes a 64x64 or legacy 64x32 Minecraft skin PNG (rejecting
// images larger than 128x128 before allocating pixel buffers), crops the 8x8
// base face at (8,8)-(16,16), and composites the hat overlay at (40,8)-(48,16)
// via draw.Over when height >= 64 and the hat region has non-transparent pixels.
func ExtractFace(rawPNG []byte) (*image.NRGBA, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(rawPNG))
	if err != nil {
		return nil, fmt.Errorf("invalid png header: %w", err)
	}
	if cfg.Width > maxSkinDimension || cfg.Height > maxSkinDimension {
		return nil, fmt.Errorf("skin dimensions %dx%d exceed maximum %dx%d", cfg.Width, cfg.Height, maxSkinDimension, maxSkinDimension)
	}
	if cfg.Width < minSkinWidth || cfg.Height < minSkinHeight {
		return nil, fmt.Errorf("skin dimensions %dx%d smaller than minimum %dx%d", cfg.Width, cfg.Height, minSkinWidth, minSkinHeight)
	}

	skinImg, err := png.Decode(bytes.NewReader(rawPNG))
	if err != nil {
		return nil, fmt.Errorf("png decode failed: %w", err)
	}
	bounds := skinImg.Bounds()
	if bounds.Dx() < minSkinWidth || bounds.Dy() < minSkinHeight || bounds.Dx() > maxSkinDimension || bounds.Dy() > maxSkinDimension {
		return nil, fmt.Errorf("decoded skin bounds %dx%d out of range", bounds.Dx(), bounds.Dy())
	}

	face := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	faceOrigin := image.Pt(bounds.Min.X+8, bounds.Min.Y+8)
	draw.Draw(face, face.Bounds(), skinImg, faceOrigin, draw.Src)

	if bounds.Dy() >= 64 {
		hatOrigin := image.Pt(bounds.Min.X+40, bounds.Min.Y+8)
		if hasVisiblePixels(skinImg, hatOrigin, 8, 8) {
			draw.Draw(face, face.Bounds(), skinImg, hatOrigin, draw.Over)
		}
	}
	return face, nil
}

func hasVisiblePixels(img image.Image, origin image.Point, w, h int) bool {
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			_, _, _, a := img.At(origin.X+x, origin.Y+y).RGBA()
			if a > 0 {
				return true
			}
		}
	}
	return false
}

// ScaleNearest performs exact integer nearest-neighbor scaling of an 8x8 face
// to one of the allowed sizes `{8, 16, 24, 32, 64}` so every pixel remains
// razor-sharp with zero interpolation blur.
func ScaleNearest(src *image.NRGBA, size int) *image.NRGBA {
	target := ClampSize(size)
	dst := image.NewNRGBA(image.Rect(0, 0, target, target))
	if target == 8 {
		copy(dst.Pix, src.Pix)
		return dst
	}

	factor := target / 8
	for sy := 0; sy < 8; sy++ {
		for sx := 0; sx < 8; sx++ {
			srcOff := src.PixOffset(sx, sy)
			r, g, b, a := src.Pix[srcOff], src.Pix[srcOff+1], src.Pix[srcOff+2], src.Pix[srcOff+3]
			dyBase := sy * factor
			dxBase := sx * factor
			for oy := 0; oy < factor; oy++ {
				rowOff := dst.PixOffset(dxBase, dyBase+oy)
				for ox := 0; ox < factor; ox++ {
					p := rowOff + ox*4
					dst.Pix[p] = r
					dst.Pix[p+1] = g
					dst.Pix[p+2] = b
					dst.Pix[p+3] = a
				}
			}
		}
	}
	return dst
}

// EncodePNG encodes img as a PNG byte slice.
func EncodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ComputeETag computes a strong quoted SHA-256 prefix ETag for PNG bytes.
func ComputeETag(raw []byte) string {
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}
