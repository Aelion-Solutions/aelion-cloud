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

func TestParseLinuxMemInfoMb(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		wantTotal int32
		wantAvail int32
		wantOK    bool
	}{
		{
			name: "prefers MemAvailable over low MemFree",
			content: `MemTotal:       16777216 kB
MemFree:          162816 kB
MemAvailable:    2726297 kB
Buffers:          245760 kB
Cached:          2100000 kB
SReclaimable:     350000 kB
`,
			wantTotal: 16384,
			wantAvail: 2662,
			wantOK:    true,
		},
		{
			name: "falls back to MemFree + Buffers + Cached + SReclaimable when MemAvailable absent",
			content: `MemTotal:       16777216 kB
MemFree:          163840 kB
Buffers:          262144 kB
Cached:          2097152 kB
SReclaimable:     524288 kB
`,
			wantTotal: 16384,
			wantAvail: 2976,
			wantOK:    true,
		},
		{
			name: "includes SReclaimable even when other fallback fields are zero",
			content: `MemTotal:       8388608 kB
MemFree:               0 kB
SReclaimable:    1048576 kB
`,
			wantTotal: 8192,
			wantAvail: 1024,
			wantOK:    true,
		},
		{
			name: "clamps MemAvailable greater than MemTotal",
			content: `MemTotal:        4194304 kB
MemAvailable:    8388608 kB
`,
			wantTotal: 4096,
			wantAvail: 4096,
			wantOK:    true,
		},
		{
			name: "clamps fallback sum greater than MemTotal",
			content: `MemTotal:        4194304 kB
MemFree:         2097152 kB
Buffers:         1048576 kB
Cached:          2097152 kB
SReclaimable:    1048576 kB
`,
			wantTotal: 4096,
			wantAvail: 4096,
			wantOK:    true,
		},
		{
			name: "ignores malformed lines while parsing valid entries",
			content: `not a valid line
MemTotal:       16777216 kB
MemFree:          -100 kB
Buffers:        garbage kB
Cached:         1048576 MB
MemAvailable:    4194304 kB
EmptyVal:
`,
			wantTotal: 16384,
			wantAvail: 4096,
			wantOK:    true,
		},
		{
			name: "accepts explicit zero MemAvailable",
			content: `MemTotal:        4194304 kB
MemAvailable:          0 kB
`,
			wantTotal: 4096,
			wantAvail: 0,
			wantOK:    true,
		},
		{
			name: "fails when MemTotal missing",
			content: `MemFree:         1048576 kB
MemAvailable:    2097152 kB
`,
			wantOK: false,
		},
		{
			name: "fails when MemTotal is zero or sub-MiB",
			content: `MemTotal:            512 kB
MemAvailable:        256 kB
`,
			wantOK: false,
		},
		{
			name:    "fails when no availability fields present",
			content: "MemTotal:       16777216 kB\nSwapTotal: 0 kB\n",
			wantOK:  false,
		},
		{
			name:    "fails on empty or malformed input",
			content: "garbage\nwithout: valid numbers\n",
			wantOK:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			total, avail, ok := parseLinuxMemInfoMb(tc.content)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (total=%d, avail=%d)", ok, tc.wantOK, total, avail)
			}
			if !tc.wantOK {
				return
			}
			if total != tc.wantTotal || avail != tc.wantAvail {
				t.Fatalf("got (total=%d, avail=%d), want (total=%d, avail=%d)", total, avail, tc.wantTotal, tc.wantAvail)
			}
		})
	}
}

func TestParseLinuxCPUInfoAndProcStat(t *testing.T) {
	x86Info := `processor	: 0
vendor_id	: AuthenticAMD
model name	: AMD EPYC 7763 64-Core Processor
cpu MHz		: 2445.406
processor	: 1
model name	: AMD EPYC 7763 64-Core Processor
cpu MHz		: 3200.600
`
	model, mhz := parseLinuxCPUInfo(x86Info)
	if model != "AMD EPYC 7763 64-Core Processor" || mhz != 3201 {
		t.Fatalf("x86 parseLinuxCPUInfo = (%q, %d)", model, mhz)
	}

	armInfo := `processor : 0
Hardware  : BCM2711
clock     : 1800.000MHz
`
	armModel, armMHz := parseLinuxCPUInfo(armInfo)
	if armModel != "BCM2711" || armMHz != 1800 {
		t.Fatalf("arm parseLinuxCPUInfo = (%q, %d)", armModel, armMHz)
	}

	if m, f := parseLinuxCPUInfo("processor : 0\nmalformed\n"); m != "" || f != 0 {
		t.Fatalf("malformed parseLinuxCPUInfo = (%q, %d)", m, f)
	}

	if got := parseLinuxCPUFreqMaxKHz("3400000\n"); got != 3400 {
		t.Fatalf("parseLinuxCPUFreqMaxKHz = %d, want 3400", got)
	}
	if got := parseLinuxCPUFreqMaxKHz("500"); got != 0 {
		t.Fatalf("sub-1000 kHz should return 0, got %d", got)
	}

	statContent := `cpu  1000 50 450 8000 500 0 0 0 0 0
cpu0 500 25 225 4000 250 0 0 0 0 0
`
	idle, total, ok := parseLinuxProcStatCPU(statContent)
	if !ok || idle != 8500 || total != 10000 {
		t.Fatalf("parseLinuxProcStatCPU = (%d, %d, %v), want (8500, 10000, true)", idle, total, ok)
	}
	if _, _, ok := parseLinuxProcStatCPU("intr 123\n"); ok {
		t.Fatal("expected ok=false when cpu line absent")
	}

	// Delta: total +1000, idle +750 => 25% busy
	if pct := computeHostCPUPercent(8500, 10000, 9250, 11000); pct != 25.0 {
		t.Fatalf("computeHostCPUPercent = %v, want 25.0", pct)
	}
	if pct := computeHostCPUPercent(100, 1000, 100, 1000); pct != 0 {
		t.Fatalf("zero delta should be 0, got %v", pct)
	}
	if pct := computeHostCPUPercent(100, 1000, 1200, 1500); pct != 0 {
		t.Fatalf("idle delta >= total delta should be 0, got %v", pct)
	}

	mgr := &Manager{prevProc: make(map[int]*processSample)}
	usage := mgr.CollectHostUsage(".")
	if usage.MemoryTotalMB <= 0 || usage.MemoryUsedMB < 0 {
		t.Fatalf("unexpected CollectHostUsage memory: %+v", usage)
	}
	// Second call computes delta without panicking.
	usage2 := mgr.CollectHostUsage(".")
	if usage2.CPUPercent < 0 || usage2.CPUPercent > 100 {
		t.Fatalf("unexpected CollectHostUsage CPU%%: %+v", usage2)
	}
}
