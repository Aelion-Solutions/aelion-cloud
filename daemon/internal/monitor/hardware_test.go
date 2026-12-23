package monitor

import (
	"runtime"
	"testing"
)

func TestCollectDetectedHardwareReportsHostCPUs(t *testing.T) {
	hw := CollectDetectedHardware()
	if hw == nil {
		t.Fatal("expected hardware snapshot")
	}
	if hw.Cpu == nil {
		t.Fatal("expected cpu info")
	}

	expected := int32(runtime.NumCPU())
	if expected < 1 {
		expected = 1
	}
	if hw.Cpu.Cores != expected {
		t.Fatalf("cores = %d, want %d", hw.Cpu.Cores, expected)
	}
	if hw.Cpu.Threads != expected {
		t.Fatalf("threads = %d, want %d", hw.Cpu.Threads, expected)
	}
	if hw.Cpu.Architecture != runtime.GOARCH {
		t.Fatalf("architecture = %q, want %q", hw.Cpu.Architecture, runtime.GOARCH)
	}
	if hw.Memory == nil || hw.Memory.Total <= 0 {
		t.Fatalf("expected positive memory total, got %+v", hw.Memory)
	}
	if hw.Storage == nil {
		t.Fatal("expected storage info")
	}
	if hw.System == nil || hw.System.Hostname == "" {
		t.Fatal("expected system hostname")
	}
	if hw.System.Kernel == "" {
		t.Fatal("expected system kernel version")
	}
	if len(hw.System.Kernel) >= 2 && hw.System.Kernel[:2] == "go" {
		t.Fatalf("kernel = %q, should be OS version not Go runtime.Version()", hw.System.Kernel)
	}
}
