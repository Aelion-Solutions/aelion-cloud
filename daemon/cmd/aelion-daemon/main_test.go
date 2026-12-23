package main

import "testing"

func TestParseRegisterFlags(t *testing.T) {
	t.Setenv("AELION_TOKEN", "")
	t.Setenv("AELION_PANEL_URL", "")

	token, panelURL, force := parseRegisterFlags([]string{
		"--token", "tok-1",
		"--panel-url", "https://panel.example.com",
		"--force",
	})
	if token != "tok-1" {
		t.Fatalf("token = %q, want tok-1", token)
	}
	if panelURL != "https://panel.example.com" {
		t.Fatalf("panelURL = %q", panelURL)
	}
	if !force {
		t.Fatal("expected force=true")
	}

	token, panelURL, force = parseRegisterFlags([]string{"-t", "short", "-u", "http://x", "-f"})
	if token != "short" || panelURL != "http://x" || !force {
		t.Fatalf("short flags: token=%q panelURL=%q force=%v", token, panelURL, force)
	}
}

func TestParseRegisterFlagsFromEnv(t *testing.T) {
	t.Setenv("AELION_TOKEN", "env-token")
	t.Setenv("AELION_PANEL_URL", "https://env.example.com")

	token, panelURL, force := parseRegisterFlags(nil)
	if token != "env-token" {
		t.Fatalf("token = %q, want env-token", token)
	}
	if panelURL != "https://env.example.com" {
		t.Fatalf("panelURL = %q", panelURL)
	}
	if force {
		t.Fatal("expected force=false")
	}
}

func TestParseRegisterFlagsRejectsFlagAsValue(t *testing.T) {
	t.Setenv("AELION_TOKEN", "")
	t.Setenv("AELION_PANEL_URL", "")

	token, panelURL, _ := parseRegisterFlags([]string{"--token", "--panel-url"})
	if token != "" {
		t.Fatalf("token = %q, want empty (flag must not be consumed as value)", token)
	}
	if panelURL != "" {
		t.Fatalf("panelURL = %q, want empty", panelURL)
	}
}
