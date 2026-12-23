package health

import (
	"testing"
)

func TestParseOSReleasePrettyName(t *testing.T) {
	in := `NAME="Ubuntu"
VERSION="24.04.1 LTS (Noble Numbat)"
PRETTY_NAME="Ubuntu 24.04.1 LTS"
ID=ubuntu
`
	got := parseOSReleasePrettyName(in)
	if got != "Ubuntu 24.04.1 LTS" {
		t.Fatalf("got %q", got)
	}
	if parseOSReleasePrettyName("NAME=foo\n") != "" {
		t.Fatal("expected empty without PRETTY_NAME")
	}
}

func TestParseCPUInfoModelName(t *testing.T) {
	in := `processor	: 0
vendor_id	: GenuineIntel
model name	: Intel(R) Core(TM) i7-9750H CPU @ 2.60GHz
stepping	: 13
`
	got := parseCPUInfoModelName(in)
	if got != "Intel(R) Core(TM) i7-9750H CPU @ 2.60GHz" {
		t.Fatalf("got %q", got)
	}

	arm := `processor	: 0
Hardware	: Raspberry Pi 4 Model B Rev 1.4
`
	if parseCPUInfoModelName(arm) != "Raspberry Pi 4 Model B Rev 1.4" {
		t.Fatalf("arm hardware: got %q", parseCPUInfoModelName(arm))
	}
}

func TestParseMemInfo(t *testing.T) {
	in := `MemTotal:       16384000 kB
MemFree:         2048000 kB
MemAvailable:    8192000 kB
Buffers:          512000 kB
Cached:          4096000 kB
`
	got := parseMemInfo(in)
	wantTotal := uint64(16384000 * 1024)
	wantUsed := wantTotal - uint64(8192000*1024)
	if got.Total != wantTotal {
		t.Fatalf("total: got %d want %d", got.Total, wantTotal)
	}
	if got.Used != wantUsed {
		t.Fatalf("used: got %d want %d", got.Used, wantUsed)
	}
	if got.Percentage < 49 || got.Percentage > 51 {
		t.Fatalf("percentage: got %f", got.Percentage)
	}
}

func TestMemPercentage(t *testing.T) {
	if memPercentage(0, 0) != 0 {
		t.Fatal("zero total should be 0")
	}
	if memPercentage(50, 100) != 50 {
		t.Fatal("expected 50")
	}
}

func TestServerInfoUsesProbes(t *testing.T) {
	info := serverInfo()
	if info["hostname"] == nil || info["hostname"] == "" {
		t.Fatal("expected hostname")
	}
	if info["cpus"] == nil {
		t.Fatal("expected cpus")
	}
	// cpuModel should not be bare GOARCH when a probe succeeds; when it fails
	// we still fall back to arch - either way it must be a non-empty string.
	model, ok := info["cpuModel"].(string)
	if !ok || model == "" {
		t.Fatalf("cpuModel: %+v", info["cpuModel"])
	}
}

func TestBuildMemoryUsage(t *testing.T) {
	usage := buildMemoryUsage(100, 200, systemMemory{Used: 40, Total: 100, Percentage: 40})
	proc := usage["process"].(map[string]any)
	sys := usage["system"].(map[string]any)
	if proc["percentage"].(float64) != 50 {
		t.Fatalf("process pct: %v", proc["percentage"])
	}
	if sys["used"].(uint64) != 40 || sys["total"].(uint64) != 100 {
		t.Fatalf("system: %+v", sys)
	}
}
