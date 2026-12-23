package jobs

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
)

func TestTrackingIDFromArgs(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(ServerStartArgs{
		ServerActionArgs: ServerActionArgs{
			Tracked:  Tracked{TrackingID: "abc-123"},
			ServerID: "srv-1",
		},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got := trackingIDFromArgs(raw); got != "abc-123" {
		t.Fatalf("trackingIDFromArgs = %q, want abc-123", got)
	}
	if got := trackingIDFromArgs([]byte(`{"serverId":"x"}`)); got != "" {
		t.Fatalf("expected empty tracking id for legacy payload, got %q", got)
	}
}

func TestUnwrapTypedNil(t *testing.T) {
	t.Parallel()

	if got := unwrapTypedNil(nil); got != nil {
		t.Fatalf("nil interface: got %v", got)
	}

	var typedNil *common.ServiceError
	if got := unwrapTypedNil(typedNil); got != nil {
		t.Fatalf("typed-nil *ServiceError: got %v", got)
	}

	realErr := common.Err("prefetch failed", "PLUGIN_PREFETCH_FAILED")
	if got := unwrapTypedNil(realErr); !errors.Is(got, realErr) {
		t.Fatalf("real ServiceError: got %v, want %v", got, realErr)
	}

	plain := errors.New("disk full")
	if got := unwrapTypedNil(plain); !errors.Is(got, plain) {
		t.Fatalf("plain error: got %v, want %v", got, plain)
	}
}

func TestTrackingWillRetry(t *testing.T) {
	t.Parallel()

	if trackingWillRetry(1, 3) != true {
		t.Fatal("attempt 1 of 3 should retry")
	}
	if trackingWillRetry(3, 3) != false {
		t.Fatal("attempt 3 of 3 should not retry")
	}
	if trackingWillRetry(2, 2) != false {
		t.Fatal("attempt 2 of 2 should not retry")
	}
}
