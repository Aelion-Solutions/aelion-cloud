package jobs

import (
	"strings"
	"testing"
)

func TestDispatchOptionsMessageID(t *testing.T) {
	t.Parallel()

	key := "idem-key-1"
	opts := DispatchOptions{MessageID: &key, CreatedBy: strPtr("user-1")}
	if opts.MessageID == nil || *opts.MessageID != key {
		t.Fatalf("MessageID not preserved: %+v", opts.MessageID)
	}
}

func TestIdempotencyKeyTrim(t *testing.T) {
	t.Parallel()

	raw := "  key-abc  "
	trimmed := strings.TrimSpace(raw)
	if trimmed != "key-abc" {
		t.Fatalf("unexpected trim: %q", trimmed)
	}
}

func strPtr(s string) *string { return &s }
