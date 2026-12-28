// Package ratelimit ports backend/middleware/rate-limit.ts as a
// Redis-backed fixed-window limiter. Unlike the TS version (which failed open
// on Redis errors), this implementation is fail-closed: if Redis cannot be
// consulted the request is denied.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

const (
	failClosedRetryAfterSeconds int64 = 5
	defaultAPIWindowMS                = 60 * 1000
	defaultAPIMaxRequests             = 100
	defaultAeroMaxRequests            = 300
	defaultDaemonMaxRequests          = 300
)

// fixedWindowScript atomically increments the key and ensures it has a TTL,
// repairing any pre-existing key with missing expiration (PTTL < 0).
var fixedWindowScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
local ttl = redis.call('PTTL', KEYS[1])
if count == 1 or ttl < 0 then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
	ttl = tonumber(ARGV[1])
end
return {count, ttl}
`)

var defaultLoopbackTrustedNets = mustParseLoopbackNets()

func mustParseLoopbackNets() []*net.IPNet {
	nets, err := config.ParseTrustedProxies([]string{"127.0.0.1/8", "::1/128"})
	if err != nil {
		panic(err)
	}
	return nets
}

// Options configures trusted proxy handling and default API rate limits.
type Options struct {
	TrustProxy     bool
	TrustedProxies []string
	APIWindowMS    int
	APIMaxRequests int
}

// KeyFunc derives the rate-limit identity for a request.
type KeyFunc func(r *http.Request) string

// Config mirrors the TS RateLimitConfig.
type Config struct {
	WindowMS    int
	MaxRequests int
	Message     string
	KeyFunc     KeyFunc
}

// Limiter evaluates fixed windows in Redis.
type Limiter struct {
	rdb            *redis.Client
	log            *slog.Logger
	trustProxy     bool
	trustedNets    []*net.IPNet
	apiWindowMS    int
	apiMaxRequests int
}

// NewWithOptions creates a limiter with optional trusted-proxy IP extraction
// and configured API rate-limit window/ceiling.
// When TrustProxy is true and TrustedProxies is empty, only loopback proxies
// are trusted to supply forwarded headers.
func NewWithOptions(rdb *redis.Client, opts Options) *Limiter {
	logger := applog.With("ratelimit")
	var trustedNets []*net.IPNet
	if opts.TrustProxy {
		if len(opts.TrustedProxies) > 0 {
			parsed, err := config.ParseTrustedProxies(opts.TrustedProxies)
			if err != nil {
				logger.Warn("Ignoring invalid trusted proxy configuration; falling back to loopback", "error", err)
				trustedNets = defaultLoopbackTrustedNets
			} else {
				trustedNets = parsed
			}
		} else {
			trustedNets = defaultLoopbackTrustedNets
		}
	}
	apiWindowMS := opts.APIWindowMS
	if apiWindowMS <= 0 {
		apiWindowMS = defaultAPIWindowMS
	}
	apiMaxRequests := opts.APIMaxRequests
	if apiMaxRequests <= 0 {
		apiMaxRequests = defaultAPIMaxRequests
	}
	return &Limiter{
		rdb:            rdb,
		log:            logger,
		trustProxy:     opts.TrustProxy,
		trustedNets:    trustedNets,
		apiWindowMS:    apiWindowMS,
		apiMaxRequests: apiMaxRequests,
	}
}

// Key builds the Redis key for an identifier (matches the TS "ratelimit:" prefix).
func Key(identifier string) string {
	return "ratelimit:" + identifier
}

// DefaultKey mirrors defaultKeyGenerator: "ip:userId" when authenticated,
// otherwise just the IP.
func DefaultKey(ip, userID string) string {
	if userID != "" {
		return ip + ":" + userID
	}
	return ip
}

// Evaluate computes the fixed-window outcome from the current counter value
// and remaining TTL (both as observed in Redis after INCR).
func Evaluate(count int64, ttlSeconds int64, maxRequests int) (allowed bool, remaining int, resetSeconds int64) {
	allowed = count <= int64(maxRequests)
	remaining = maxRequests - int(count)
	if remaining < 0 {
		remaining = 0
	}
	if ttlSeconds < 0 {
		ttlSeconds = 0
	}
	return allowed, remaining, ttlSeconds
}

func sanitizeLog(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "")
}

// Handler builds the middleware for one limiter configuration.
func (l *Limiter) Handler(cfg Config) func(http.Handler) http.Handler {
	keyFunc := cfg.KeyFunc
	if keyFunc == nil {
		keyFunc = func(r *http.Request) string {
			userID := ""
			if p := auth.FromContext(r.Context()); p != nil {
				userID = p.UserID
			}
			return DefaultKey(l.clientIP(r), userID)
		}
	}
	message := cfg.Message
	if message == "" {
		message = "Too many requests, please try again later"
	}
	windowSeconds := int64((time.Duration(cfg.WindowMS) * time.Millisecond).Round(time.Second) / time.Second)
	if windowSeconds < 1 {
		windowSeconds = 1
	}
	windowMS := windowSeconds * 1000

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			key := Key(keyFunc(r))

			count, ttlMS, err := l.incrementWindow(ctx, key, windowMS)
			if err != nil {
				l.failClosed(w, r, key, err)
				return
			}

			ttlSeconds := (ttlMS + 999) / 1000
			allowed, remaining, resetSeconds := Evaluate(count, ttlSeconds, cfg.MaxRequests)

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(cfg.MaxRequests))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetSeconds, 10))

			if !allowed {
				retryAfter := resetSeconds
				if retryAfter < 1 {
					retryAfter = 1
				}
				l.log.Warn("Rate limit exceeded",
					"key", sanitizeLog(key),
					"ip", sanitizeLog(l.clientIP(r)),
					"path", sanitizeLog(r.URL.Path),
					"method", sanitizeLog(r.Method))
				writeRateLimited(w, r, message, retryAfter)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (l *Limiter) incrementWindow(ctx context.Context, key string, windowMS int64) (int64, int64, error) {
	res, err := fixedWindowScript.Run(ctx, l.rdb, []string{key}, windowMS).Int64Slice()
	if err != nil {
		return 0, 0, err
	}
	if len(res) != 2 {
		return 0, 0, fmt.Errorf("unexpected rate-limit script result length %d", len(res))
	}
	return res[0], res[1], nil
}

// failClosed denies the request with 503 when Redis cannot arbitrate the limit.
func (l *Limiter) failClosed(w http.ResponseWriter, r *http.Request, key string, err error) {
	l.log.Error("Rate limit backend error; denying request (fail-closed)",
		"key", sanitizeLog(key),
		"path", sanitizeLog(r.URL.Path),
		"method", sanitizeLog(r.Method),
		"error", err)
	writeBackendUnavailable(w, r, "Rate limiting service is temporarily unavailable. Please try again shortly.", failClosedRetryAfterSeconds)
}

type rateLimitErrorPayload struct {
	Code       string         `json:"code"`
	Message    string         `json:"message"`
	RetryAfter int64          `json:"retryAfter"`
	RequestID  string         `json:"requestId,omitempty"`
	Details    map[string]any `json:"details,omitempty"`
}

type rateLimitEnvelope struct {
	Success bool                  `json:"success"`
	Error   rateLimitErrorPayload `json:"error"`
}

func writeRateLimited(w http.ResponseWriter, r *http.Request, message string, retryAfter int64) {
	w.Header().Set("Retry-After", strconv.FormatInt(retryAfter, 10))
	writeRateLimitJSON(w, http.StatusTooManyRequests, rateLimitErrorPayload{
		Code:       "RATE_LIMIT_EXCEEDED",
		Message:    message,
		RetryAfter: retryAfter,
		RequestID:  middleware.GetReqID(r.Context()),
		Details:    map[string]any{"retryAfter": retryAfter},
	})
}

func writeBackendUnavailable(w http.ResponseWriter, r *http.Request, message string, retryAfter int64) {
	w.Header().Set("Retry-After", strconv.FormatInt(retryAfter, 10))
	writeRateLimitJSON(w, http.StatusServiceUnavailable, rateLimitErrorPayload{
		Code:       "RATE_LIMIT_UNAVAILABLE",
		Message:    message,
		RetryAfter: retryAfter,
		RequestID:  middleware.GetReqID(r.Context()),
		Details:    map[string]any{"retryAfter": retryAfter},
	})
}

func writeRateLimitJSON(w http.ResponseWriter, status int, payload rateLimitErrorPayload) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(rateLimitEnvelope{Success: false, Error: payload})
}

func (l *Limiter) clientIP(r *http.Request) string {
	peer := requestIP(r)
	if !l.trustProxy || len(l.trustedNets) == 0 {
		return peer
	}
	peerIP := net.ParseIP(peer)
	if peerIP == nil || !ipInNets(peerIP, l.trustedNets) {
		return peer
	}
	if forwarded := extractClientIPFromForwarded(r.Header.Get("X-Forwarded-For"), l.trustedNets); forwarded != "" {
		return forwarded
	}
	if realIP := parseSingleIP(r.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}
	return peer
}

func extractClientIPFromForwarded(header string, trustedNets []*net.IPNet) string {
	if strings.TrimSpace(header) == "" {
		return ""
	}
	parts := strings.Split(header, ",")
	var firstValid string
	for i := len(parts) - 1; i >= 0; i-- {
		ipStr := parseSingleIP(parts[i])
		if ipStr == "" {
			continue
		}
		if firstValid == "" {
			firstValid = ipStr
		}
		ip := net.ParseIP(ipStr)
		if ip != nil && !ipInNets(ip, trustedNets) {
			return ipStr
		}
	}
	return firstValid
}

func parseSingleIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		trimmed = host
	}
	trimmed = strings.TrimPrefix(strings.TrimSuffix(trimmed, "]"), "[")
	ip := net.ParseIP(trimmed)
	if ip == nil {
		return ""
	}
	return ip.String()
}

func ipInNets(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n != nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return strings.TrimPrefix(strings.TrimSuffix(r.RemoteAddr, "]"), "[")
	}
	return host
}

// Pre-configured limiters mirroring the TS exports.

// authKey and refreshKey keep their own namespaces: API() runs before
// authentication, so it counts every request under the bare client IP. Sharing
// that key would let ordinary page loads use up the login and refresh limits,
// and would shorten the login window to the API one.
func (l *Limiter) authKey(r *http.Request) string {
	return "auth:ip:" + l.clientIP(r)
}

func (l *Limiter) refreshKey(r *http.Request) string {
	return "refresh:ip:" + l.clientIP(r)
}

// Auth: 30 attempts / 15 minutes, keyed by IP.
func (l *Limiter) Auth() func(http.Handler) http.Handler {
	return l.Handler(Config{
		WindowMS:    15 * 60 * 1000,
		MaxRequests: 30,
		Message:     "Too many login attempts, please try again in 15 minutes",
		KeyFunc:     l.authKey,
	})
}

// Refresh: 10 attempts / minute, keyed by IP.
func (l *Limiter) Refresh() func(http.Handler) http.Handler {
	return l.Handler(Config{
		WindowMS:    60 * 1000,
		MaxRequests: 10,
		Message:     "Too many refresh attempts, please try again later",
		KeyFunc:     l.refreshKey,
	})
}

// AeroTokenKey derives the rate-limit identifier for an Aero Bearer token
// using its SHA-256 hex digest so raw tokens are never stored in Redis or logs.
func AeroTokenKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "aero:token:" + hex.EncodeToString(sum[:])
}

func extractBearerToken(header string) string {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

func (l *Limiter) aeroKey(r *http.Request) string {
	if token := extractBearerToken(r.Header.Get("Authorization")); token != "" {
		return AeroTokenKey(token)
	}
	return "aero:ip:" + l.clientIP(r)
}

func (l *Limiter) daemonKey(r *http.Request) string {
	return "daemon:ip:" + l.clientIP(r)
}

// API uses the configured RATE_LIMIT_MAX_REQUESTS / RATE_LIMIT_WINDOW_MS
// (defaulting to 100 requests / minute), keyed by ip[:userId].
func (l *Limiter) API() func(http.Handler) http.Handler {
	return l.Handler(Config{
		WindowMS:    l.apiWindowMS,
		MaxRequests: l.apiMaxRequests,
		Message:     "Too many API requests, please slow down",
	})
}

// Aero scopes /api/aero/v1/* traffic per Bearer token SHA-256 hash with a
// generous per-server/proxy bucket (at least 300 requests / window) so
// multiple Minecraft JVMs sharing a node IP do not exhaust one shared IP
// bucket. Unauthenticated requests fall back to an isolated per-IP bucket.
func (l *Limiter) Aero() func(http.Handler) http.Handler {
	maxRequests := max(defaultAeroMaxRequests, l.apiMaxRequests)
	return l.Handler(Config{
		WindowMS:    l.apiWindowMS,
		MaxRequests: maxRequests,
		Message:     "Too many Aero API requests, please slow down",
		KeyFunc:     l.aeroKey,
	})
}

// Daemon scopes daemon HTTP endpoints (such as /api/daemon/templates/*) in an
// isolated per-IP namespace so daemon template transfers do not collide with
// user API or Aero plugin buckets.
func (l *Limiter) Daemon() func(http.Handler) http.Handler {
	maxRequests := max(defaultDaemonMaxRequests, l.apiMaxRequests)
	return l.Handler(Config{
		WindowMS:    l.apiWindowMS,
		MaxRequests: maxRequests,
		Message:     "Too many daemon requests, please slow down",
		KeyFunc:     l.daemonKey,
	})
}

// ClientHealthIngest: 20 events / minute per authenticated user (TS parity).
func (l *Limiter) ClientHealthIngest() func(http.Handler) http.Handler {
	return l.Handler(Config{
		WindowMS:    60 * 1000,
		MaxRequests: 20,
		Message:     "Too many client health events, please try again later",
	})
}
