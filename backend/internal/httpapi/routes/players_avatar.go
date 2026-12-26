package routes

import (
	"context"
	"errors"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/playeravatar"
)

const (
	avatarRatePerMin            = 120
	avatarRatePerSec    float64 = float64(avatarRatePerMin) / 60.0
	avatarRateBurst     float64 = 60.0
	avatarMaxClients            = 4096
	avatarClientIdleTTL         = 5 * time.Minute

	avatarCacheControlMojang   = "public, max-age=21600, stale-while-revalidate=3600"
	avatarCacheControlFallback = "public, max-age=600, stale-while-revalidate=300"
)

type avatarTokenBucket struct {
	tokens   float64
	lastRef  time.Time
	lastSeen time.Time
}

// avatarRateLimiter enforces a bounded per-IP in-memory token-bucket limit for
// the public GET /api/players/{uuid}/avatar endpoint so <img> elements load
// natively without Bearer auth while resisting abuse.
type avatarRateLimiter struct {
	mu         sync.Mutex
	ratePerSec float64
	burst      float64
	limitLabel string
	maxClients int
	now        func() time.Time
	buckets    map[string]*avatarTokenBucket
}

func newAvatarRateLimiter(ratePerMin int, burst float64, maxClients int, now func() time.Time) *avatarRateLimiter {
	if ratePerMin <= 0 {
		ratePerMin = avatarRatePerMin
	}
	if burst < 1 {
		burst = avatarRateBurst
	}
	if maxClients <= 0 {
		maxClients = avatarMaxClients
	}
	if now == nil {
		now = time.Now
	}
	return &avatarRateLimiter{
		ratePerSec: float64(ratePerMin) / 60.0,
		burst:      burst,
		limitLabel: strconv.Itoa(ratePerMin),
		maxClients: maxClients,
		now:        now,
		buckets:    make(map[string]*avatarTokenBucket, 64),
	}
}

func (l *avatarRateLimiter) allow(ip string) (allowed bool, remaining int, retryAfterSec int64) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[ip]
	if !ok {
		if len(l.buckets) >= l.maxClients {
			l.pruneLocked(now)
		}
		b = &avatarTokenBucket{
			tokens:   l.burst,
			lastRef:  now,
			lastSeen: now,
		}
		l.buckets[ip] = b
	} else {
		elapsed := now.Sub(b.lastRef).Seconds()
		if elapsed > 0 {
			b.tokens = math.Min(l.burst, b.tokens+elapsed*l.ratePerSec)
			b.lastRef = now
		}
		b.lastSeen = now
	}

	if b.tokens >= 1.0 {
		b.tokens -= 1.0
		return true, int(math.Floor(b.tokens)), 0
	}

	deficit := 1.0 - b.tokens
	wait := int64(math.Ceil(deficit / l.ratePerSec))
	if wait < 1 {
		wait = 1
	}
	return false, 0, wait
}

func (l *avatarRateLimiter) pruneLocked(now time.Time) {
	cutoff := now.Add(-avatarClientIdleTTL)
	for k, b := range l.buckets {
		if b.lastSeen.Before(cutoff) {
			delete(l.buckets, k)
		}
	}
	if len(l.buckets) < l.maxClients {
		return
	}
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, b := range l.buckets {
		if first || b.lastSeen.Before(oldestTime) {
			first = false
			oldestKey = k
			oldestTime = b.lastSeen
		}
	}
	if !first {
		delete(l.buckets, oldestKey)
	}
}

func avatarClientIP(r *http.Request) string {
	raw := strings.TrimSpace(r.RemoteAddr)
	if raw == "" {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(raw)
	if err != nil {
		host = strings.TrimPrefix(strings.TrimSuffix(raw, "]"), "[")
	}
	if host == "" {
		return "unknown"
	}
	return host
}

// registerPlayerAvatar mounts the public rate-limited player head PNG proxy on
// r. It is intentionally registered BEFORE the d.Aero == nil early return in
// RegisterPlayers so console player heads work on all servers.
func (d *Deps) registerPlayerAvatar(r chi.Router) {
	svc := playeravatar.New(playeravatar.Options{})
	limiter := newAvatarRateLimiter(avatarRatePerMin, avatarRateBurst, avatarMaxClients, time.Now)
	registerPlayerAvatarWith(r, svc, limiter)
}

func registerPlayerAvatarWith(r chi.Router, svc *playeravatar.Service, limiter *avatarRateLimiter) {
	r.Get("/players/{uuid}/avatar", playerAvatarHandler(svc, limiter))
}

func playerAvatarHandler(svc *playeravatar.Service, limiter *avatarRateLimiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if limiter != nil {
			ip := avatarClientIP(r)
			allowed, remaining, retryAfter := limiter.allow(ip)
			w.Header().Set("X-RateLimit-Limit", limiter.limitLabel)
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			if !allowed {
				w.Header().Set("Retry-After", strconv.FormatInt(retryAfter, 10))
				respond.Error(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many avatar requests, please slow down")
				return
			}
		}

		rawUUID := chi.URLParam(r, "uuid")
		canonicalUUID, _, err := playeravatar.ParseUUID(rawUUID)
		if err != nil {
			respond.Error(w, http.StatusBadRequest, "INVALID_UUID", "Invalid Minecraft player UUID")
			return
		}

		size := playeravatar.ParseSize(r.URL.Query().Get("size"))
		res, err := svc.GetAvatar(r.Context(), canonicalUUID, size)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				respond.Error(w, http.StatusServiceUnavailable, "AVATAR_TIMEOUT", "Avatar request timed out")
				return
			}
			respond.Error(w, http.StatusInternalServerError, "AVATAR_ERROR", "Failed to render player avatar")
			return
		}

		cacheControl := avatarCacheControlMojang
		if res.Source == playeravatar.SourceFallback {
			cacheControl = avatarCacheControlFallback
		}

		h := w.Header()
		h.Set("ETag", res.ETag)
		h.Set("Cache-Control", cacheControl)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Avatar-Source", res.Source)

		if ifNoneMatchMatches(r.Header.Get("If-None-Match"), res.ETag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}

		h.Set("Content-Type", "image/png")
		h.Set("Content-Length", strconv.Itoa(len(res.PNG)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(res.PNG)
	}
}
