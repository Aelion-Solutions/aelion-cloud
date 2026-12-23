package app

import "testing"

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
