package rpc

import (
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestNodeMemory(t *testing.T) {
	hardware := &cloudv2.DetectedHardware{Memory: &cloudv2.MemoryInfo{Total: 3900}}
	if got := nodeMemory(0, hardware); got != 3900 {
		t.Fatalf("detected: got %d", got)
	}
	if got := nodeMemory(2048, hardware); got != 2048 {
		t.Fatalf("configured: got %d", got)
	}
	if got := nodeMemory(0, nil); got != 0 {
		t.Fatalf("unknown: got %d", got)
	}
}
