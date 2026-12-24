package osservice

import (
	"runtime"
	"strings"
	"testing"
)

func TestDaemonWorkDirAndNopProgram(t *testing.T) {
	var nop nopProgram
	if err := nop.Start(nil); err != nil {
		t.Fatalf("nop.Start: %v", err)
	}
	if err := nop.Stop(nil); err != nil {
		t.Fatalf("nop.Stop: %v", err)
	}

	switch runtime.GOOS {
	case "windows":
		t.Setenv("ProgramData", "")
		got := daemonWorkDir(`C:\bin\aelion-daemon.exe`)
		if !strings.Contains(got, `C:\ProgramData\Aelion\daemon`) {
			t.Fatalf("fallback ProgramData workdir = %q", got)
		}
		t.Setenv("ProgramData", `D:\CustomData`)
		got = daemonWorkDir(`C:\bin\aelion-daemon.exe`)
		if !strings.Contains(got, `D:\CustomData`) {
			t.Fatalf("custom ProgramData workdir = %q", got)
		}
	case "linux":
		if got := daemonWorkDir("/usr/bin/aelion-daemon"); got != "/var/lib/aelion/daemon" {
			t.Fatalf("linux workdir = %q", got)
		}
	}
}
