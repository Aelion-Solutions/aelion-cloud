// Package redisx provides the required Redis client. Redis is part of the
// mandatory stack for the Go backend: startup fails fast when unreachable.
package redisx

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	defaultConnectRetryBudget = 15 * time.Second
	connectRetryInitialDelay  = 250 * time.Millisecond
	connectRetryMaxDelay      = 2 * time.Second
	pingAttemptTimeout        = 5 * time.Second
)

func resolveConnectRetryBudget() time.Duration {
	budget := defaultConnectRetryBudget
	if raw := strings.TrimSpace(os.Getenv("REDIS_CONNECT_RETRY_TIMEOUT")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			budget = d
		} else if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
			budget = time.Duration(secs) * time.Second
		}
	}
	return budget
}

func waitRetryDelay(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// Connect parses REDIS_URL, connects, and verifies with a ping using bounded startup retry.
func Connect(ctx context.Context, url string) (*redis.Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	client := redis.NewClient(opts)

	retryCtx, retryCancel := context.WithTimeout(ctx, resolveConnectRetryBudget())
	defer retryCancel()

	delay := connectRetryInitialDelay
	var lastErr error
	for {
		attemptCtx, attemptCancel := context.WithTimeout(retryCtx, pingAttemptTimeout)
		lastErr = client.Ping(attemptCtx).Err()
		attemptCancel()
		if lastErr == nil {
			return client, nil
		}
		if retryCtx.Err() != nil {
			break
		}
		if !waitRetryDelay(retryCtx, delay) {
			break
		}
		delay = min(delay*2, connectRetryMaxDelay)
	}
	_ = client.Close()
	return nil, fmt.Errorf("redis ping: %w (Redis is required - start it or fix REDIS_URL)", lastErr)
}
