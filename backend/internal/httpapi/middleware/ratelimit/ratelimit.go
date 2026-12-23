// Package ratelimit ports backend/middleware/rate-limit.ts as a
// Redis-backed fixed-window limiter. Unlike the TS version (which failed open
// on Redis errors), this implementation is fail-closed: if Redis cannot be
// consulted the request is denied.
package ratelimit

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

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
	rdb *redis.Client
	log *slog.Logger
}

func New(rdb *redis.Client) *Limiter {
	return &Limiter{rdb: rdb, log: applog.With("ratelimit")}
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

// Handler builds the middleware for one limiter configuration.
func (l *Limiter) Handler(cfg Config) func(http.Handler) http.Handler {
	keyFunc := cfg.KeyFunc
	if keyFunc == nil {
		keyFunc = func(r *http.Request) string {
			userID := ""
			if p := auth.FromContext(r.Context()); p != nil {
				userID = p.UserID
			}
			return DefaultKey(requestIP(r), userID)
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

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			key := Key(keyFunc(r))

			count, err := l.rdb.Incr(ctx, key).Result()
			if err != nil {
				l.failClosed(w, r, key, message, err)
				return
			}
			if count == 1 {
				if err := l.rdb.Expire(ctx, key, time.Duration(windowSeconds)*time.Second).Err(); err != nil {
					l.failClosed(w, r, key, message, err)
					return
				}
			}
			ttl, err := l.rdb.TTL(ctx, key).Result()
			if err != nil {
				l.failClosed(w, r, key, message, err)
				return
			}

			allowed, remaining, resetSeconds := Evaluate(count, int64(ttl/time.Second), cfg.MaxRequests)

			w.Header().Set("X-RateLimit-Limit", fmt.Sprint(cfg.MaxRequests))
			w.Header().Set("X-RateLimit-Remaining", fmt.Sprint(remaining))
			w.Header().Set("X-RateLimit-Reset", fmt.Sprint(resetSeconds))

			if !allowed {
				l.log.Warn("Rate limit exceeded for "+key, "ip", requestIP(r), "path", r.URL.Path, "method", r.Method)
				writeRateLimited(w, message, resetSeconds)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// failClosed denies the request when Redis cannot arbitrate the limit.
func (l *Limiter) failClosed(w http.ResponseWriter, r *http.Request, key, message string, err error) {
	l.log.Error("Rate limit backend error; denying request (fail-closed)",
		"key", key, "path", r.URL.Path, "method", r.Method, "error", err)
	writeRateLimited(w, message, 0)
}

func writeRateLimited(w http.ResponseWriter, message string, retryAfter int64) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = fmt.Fprintf(w,
		`{"success":false,"error":{"code":"RATE_LIMIT_EXCEEDED","message":%q,"retryAfter":%d}}`+"\n",
		message, retryAfter)
}

func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Pre-configured limiters mirroring the TS exports.

// Auth: 30 attempts / 15 minutes, keyed by IP.
func (l *Limiter) Auth() func(http.Handler) http.Handler {
	return l.Handler(Config{
		WindowMS:    15 * 60 * 1000,
		MaxRequests: 30,
		Message:     "Too many login attempts, please try again in 15 minutes",
		KeyFunc:     func(r *http.Request) string { return requestIP(r) },
	})
}

// Refresh: 10 attempts / minute, keyed by IP.
func (l *Limiter) Refresh() func(http.Handler) http.Handler {
	return l.Handler(Config{
		WindowMS:    60 * 1000,
		MaxRequests: 10,
		Message:     "Too many refresh attempts, please try again later",
		KeyFunc:     func(r *http.Request) string { return requestIP(r) },
	})
}

// API: 100 requests / minute, keyed by ip[:userId].
func (l *Limiter) API() func(http.Handler) http.Handler {
	return l.Handler(Config{
		WindowMS:    60 * 1000,
		MaxRequests: 100,
		Message:     "Too many API requests, please slow down",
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
