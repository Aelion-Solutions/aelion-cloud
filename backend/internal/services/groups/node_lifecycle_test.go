package groups

import (
	"bytes"
	"log/slog"
	"testing"
)

func TestLogPurgeResultFailed(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))

	logPurgeResult(log, "test purge", PurgeResult{
		Purged:          1,
		Failed:          2,
		NodeIDs:         []string{"node-1"},
		FailedServerIDs: []string{"srv-1", "srv-2"},
	})

	out := buf.String()
	if !containsAll(out, "test purge", "failed=2", "purged=1") {
		t.Fatalf("unexpected log output: %s", out)
	}
}

func TestLogPurgeResultSuccess(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))

	logPurgeResult(log, "test purge", PurgeResult{Purged: 3, NodeIDs: []string{"node-1"}})

	out := buf.String()
	if !containsAll(out, "test purge", "purged=3") {
		t.Fatalf("unexpected log output: %s", out)
	}
	if containsAll(out, "failed=") {
		t.Fatalf("expected no failure field in success log: %s", out)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, part := range parts {
		if !bytes.Contains([]byte(s), []byte(part)) {
			return false
		}
	}
	return true
}
