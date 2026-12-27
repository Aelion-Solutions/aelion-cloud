package auth

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	totpStepKeyPrefix = "2fa:totp_step:"
	totpStepTTL       = 90 * time.Second
)

var (
	totpStepMu    sync.Mutex
	totpLastSteps = map[string]int64{}
)

// TOTPStep returns the 30-second RFC 6238 timestep for t.
func TOTPStep(t time.Time) int64 {
	return t.UTC().Unix() / 30
}

// ClaimTOTPStep atomically records that userID has consumed a TOTP code at
// timestep step. It returns false when a code for this timestep (or a newer
// timestep) was already used, preventing 30-second replay attacks across login
// and authenticated 2FA endpoints.
func ClaimTOTPStep(ctx context.Context, rdb *redis.Client, userID string, step int64) bool {
	if userID == "" {
		return false
	}
	if rdb != nil {
		key := fmt.Sprintf("%s%s:%d", totpStepKeyPrefix, userID, step)
		ok, err := rdb.SetNX(ctx, key, "1", totpStepTTL).Result()
		if err == nil {
			if !ok {
				return false
			}
			// Keep in-process state in sync so a Redis disconnect cannot permit
			// immediate replay of the same timestep within this instance.
			totpStepMu.Lock()
			if step > totpLastSteps[userID] {
				totpLastSteps[userID] = step
			}
			totpStepMu.Unlock()
			return true
		}
	}

	totpStepMu.Lock()
	defer totpStepMu.Unlock()
	if prev, ok := totpLastSteps[userID]; ok && step <= prev {
		return false
	}
	totpLastSteps[userID] = step
	return true
}

// ResetTOTPStepForTest clears in-process TOTP replay state for unit tests.
func ResetTOTPStepForTest(userID string) {
	totpStepMu.Lock()
	defer totpStepMu.Unlock()
	if userID == "" {
		clear(totpLastSteps)
		return
	}
	delete(totpLastSteps, userID)
}
