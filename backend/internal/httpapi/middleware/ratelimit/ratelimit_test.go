package ratelimit

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKey(t *testing.T) {
	assert.Equal(t, "ratelimit:1.2.3.4", Key("1.2.3.4"))
	assert.Equal(t, "ratelimit:1.2.3.4:user_1", Key(DefaultKey("1.2.3.4", "user_1")))
}

func TestDefaultKey(t *testing.T) {
	assert.Equal(t, "1.2.3.4", DefaultKey("1.2.3.4", ""))
	assert.Equal(t, "1.2.3.4:user_1", DefaultKey("1.2.3.4", "user_1"))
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
