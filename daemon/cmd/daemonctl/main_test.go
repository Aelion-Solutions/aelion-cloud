package main

import "testing"

func TestParseFlags(t *testing.T) {
	flags := parseFlags([]string{"--token", "abc", "-u", "https://x", "--force", "--lines", "20"})
	if flags["token"] != "abc" {
		t.Fatalf("token = %q", flags["token"])
	}
	if flags["u"] != "https://x" {
		t.Fatalf("u = %q", flags["u"])
	}
	if flags["force"] != "true" {
		t.Fatalf("force = %q, want true", flags["force"])
	}
	if flags["lines"] != "20" {
		t.Fatalf("lines = %q", flags["lines"])
	}
}

func TestParseFlagsBooleanShort(t *testing.T) {
	flags := parseFlags([]string{"-f", "-y"})
	if flags["f"] != "true" || flags["y"] != "true" {
		t.Fatalf("flags = %#v", flags)
	}
}

func TestFirst(t *testing.T) {
	flags := map[string]string{"token": "from-flag", "t": "short"}
	if got := first(flags, "missing", "token", "t"); got != "from-flag" {
		t.Fatalf("first = %q, want from-flag", got)
	}
	if got := first(flags, "missing", "also-missing"); got != "" {
		t.Fatalf("first empty = %q", got)
	}
	if got := first(flags, "t"); got != "short" {
		t.Fatalf("first short = %q", got)
	}
}
