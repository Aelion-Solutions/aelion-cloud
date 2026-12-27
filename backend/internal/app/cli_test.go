package app

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
)

func TestPeelNoUI(t *testing.T) {
	rest, noUI := peelNoUI([]string{"--no-ui", "install"})
	if !noUI {
		t.Fatal("expected noUI")
	}
	if len(rest) != 1 || rest[0] != "install" {
		t.Fatalf("rest = %v", rest)
	}

	rest, noUI = peelNoUI([]string{"start"})
	if noUI {
		t.Fatal("expected noUI=false")
	}
	if len(rest) != 1 || rest[0] != "start" {
		t.Fatalf("rest = %v", rest)
	}

	rest, noUI = peelNoUI([]string{"--help"})
	if noUI {
		t.Fatal("expected noUI=false")
	}
	if len(rest) != 1 || rest[0] != "--help" {
		t.Fatalf("rest = %v", rest)
	}
}

func TestUpgradeCLIHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := updater.RunCLI("aelion-panel", []string{"--help"}, "0.8.0", &stdout, &stderr); err != nil {
		t.Fatalf("upgrade --help returned error: %v", err)
	}
	if !strings.Contains(stderr.String(), "allow-unsigned") || !strings.Contains(stderr.String(), "health-url") {
		t.Fatalf("expected upgrade flags in help output, got %q", stderr.String())
	}
}

func TestHandleInfoCommandVersionAndHelp(t *testing.T) {
	for _, flag := range []string{"--version", "-v", "version"} {
		var out bytes.Buffer
		if !handleInfoCommand("aelion-panel", []string{flag}, &out) {
			t.Fatalf("expected %q to be handled", flag)
		}
		if !strings.HasPrefix(out.String(), "aelion-panel ") {
			t.Fatalf("%q output = %q, want binary name + version", flag, out.String())
		}
	}

	var helpOut bytes.Buffer
	if !handleInfoCommand("aelion-panel", []string{"--help"}, &helpOut) {
		t.Fatal("expected --help to be handled")
	}
	if !strings.Contains(helpOut.String(), "--version") {
		t.Fatalf("help output missing --version: %q", helpOut.String())
	}

	var noneOut bytes.Buffer
	if handleInfoCommand("aelion-panel", []string{"install"}, &noneOut) {
		t.Fatal("install must not be handled as info command")
	}
	if handleInfoCommand("aelion-panel", nil, &noneOut) {
		t.Fatal("empty args must not be handled as info command")
	}
}
