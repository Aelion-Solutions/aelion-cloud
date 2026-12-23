package templates

import "testing"

func TestValidateTemplateCompatibility(t *testing.T) {
	if !ValidateTemplateCompatibility("velocity", "proxy").Valid {
		t.Fatal("velocity+proxy should be valid")
	}
	if ValidateTemplateCompatibility("paper", "proxy").Valid {
		t.Fatal("paper+proxy should be invalid")
	}
	if ValidateTemplateCompatibility("velocity", "game").Valid {
		t.Fatal("velocity+game should be invalid")
	}
}

func TestValidateTemplateDefaultConfig(t *testing.T) {
	if !ValidateTemplateDefaultConfig(map[string]any{"memory": float64(2048)}).Valid {
		t.Fatal("valid memory should pass")
	}
	if ValidateTemplateDefaultConfig(map[string]any{"memory": 0}).Valid {
		t.Fatal("zero memory should fail")
	}
	if ValidateTemplateDefaultConfig(map[string]any{
		"memory": float64(1024), "plugins": []any{"a", "a"},
	}).Valid {
		t.Fatal("duplicate plugins should fail")
	}
}

func TestNormalizeServerSoftwareWire(t *testing.T) {
	if got := NormalizeServerSoftwareWire("PAPER"); got != "paper" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeServerSoftwareWire("paper"); got != "paper" {
		t.Fatalf("got %q", got)
	}
}
