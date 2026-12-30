package rpc

import (
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestNodeCapacity(t *testing.T) {
	hardware := &cloudv2.DetectedHardware{
		Memory:  &cloudv2.MemoryInfo{Total: 3900},
		Storage: &cloudv2.StorageInfo{Total: 20000},
	}
	if m, d := nodeCapacity(config.ResourcesConfig{}, hardware); m != 3900 || d != 20000 {
		t.Fatalf("detected: got %d, %d", m, d)
	}
	if m, d := nodeCapacity(config.ResourcesConfig{Memory: 2048, Disk: 5000}, hardware); m != 2048 || d != 5000 {
		t.Fatalf("configured: got %d, %d", m, d)
	}
	if m, d := nodeCapacity(config.ResourcesConfig{}, nil); m != 0 || d != 0 {
		t.Fatalf("unknown: got %d, %d", m, d)
	}
}
