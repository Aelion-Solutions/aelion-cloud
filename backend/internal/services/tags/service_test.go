package tags

import "testing"

func TestNormalizeColor(t *testing.T) {
	color, err := normalizeColor("#D73A4A")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if color != "#d73a4a" {
		t.Fatalf("color = %q, want #d73a4a", color)
	}
	if _, err := normalizeColor("red"); err == nil {
		t.Fatal("expected validation error for non-hex color")
	}
}

func TestNormalizeName(t *testing.T) {
	name, err := normalizeName("  Lobby  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "Lobby" {
		t.Fatalf("name = %q, want Lobby", name)
	}
	if _, err := normalizeName(""); err == nil {
		t.Fatal("expected validation error for empty name")
	}
}
