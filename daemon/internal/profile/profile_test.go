package profile_test

import (
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
)

func TestIsReadyLine_Paper(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	line := "Done (12.345s)! For help, type \"help\""
	if !p.IsReadyLine(line) {
		t.Fatalf("expected paper ready line to match: %q", line)
	}
}

func TestIsReadyLine_PaperANSI(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	line := "\x1b[0;32;1mDone (9.475s)! For help, type \"help\"\x1b[m"
	if !p.IsReadyLine(line) {
		t.Fatalf("expected ANSI paper ready line to match: %q", line)
	}
}

func TestParseReadyBootMs(t *testing.T) {
	ms, ok := profile.ParseReadyBootMs(`[12:00:00 INFO]: Done (9.475s)! For help, type "help"`)
	if !ok || ms != 9475 {
		t.Fatalf("got ms=%d ok=%v, want 9475", ms, ok)
	}
}

func TestIsReadyLine_Velocity(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	if !p.IsReadyLine("Done (1.2s)!") {
		t.Fatal("expected velocity Done line")
	}
	if !p.IsReadyLine("Listening on /0.0.0.0:25577") {
		t.Fatal("expected velocity Listening line")
	}
}

func TestIsReadyLine_BungeeCord(t *testing.T) {
	p := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD)
	if !p.IsReadyLine("Listening on /0.0.0.0:25577") {
		t.Fatal("expected bungee Listening line")
	}
	if p.IsReadyLine("Done (1.2s)! For help, type help") {
		t.Fatal("bungee should not require For help text")
	}
}

func TestBuildLaunchArgs_AppendNogui(t *testing.T) {
	paper := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER)
	args := paper.BuildLaunchArgs("server.jar", profile.LaunchInput{Memory: 1024})
	foundNogui := false
	for _, a := range args {
		if a == "nogui" {
			foundNogui = true
		}
	}
	if !foundNogui {
		t.Fatal("paper launch args should include nogui")
	}

	velocity := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	vArgs := velocity.BuildLaunchArgs("server.jar", profile.LaunchInput{Memory: 1024})
	for _, a := range vArgs {
		if a == "nogui" {
			t.Fatal("velocity launch args must not include nogui")
		}
	}
}

func TestStopCommands(t *testing.T) {
	if got := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER).StopCommand; got != "stop" {
		t.Fatalf("paper stop = %q", got)
	}
	if got := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY).StopCommand; got != "shutdown" {
		t.Fatalf("velocity stop = %q", got)
	}
	if got := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD).StopCommand; got != "end" {
		t.Fatalf("bungee stop = %q", got)
	}
}

func TestIsProxySoftware(t *testing.T) {
	if !profile.IsProxySoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY) {
		t.Fatal("velocity is proxy")
	}
	if profile.IsProxySoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER) {
		t.Fatal("paper is not proxy")
	}
}
