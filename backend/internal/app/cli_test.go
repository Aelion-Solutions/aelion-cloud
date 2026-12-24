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
