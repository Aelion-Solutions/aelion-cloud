package log

import (
	"strings"
	"testing"
)

func TestParseLine_slogText(t *testing.T) {
	line := `time=2026-06-25T20:36:21.895+02:00 level=INFO msg="opening daemon RPC session" rpcUrl=http://localhost:3002/rpc transport="HTTP/2 h2c"`
	entry, ok := ParseLine(line)
	if !ok {
		t.Fatal("expected parse ok")
	}
	if entry.Level != "INFO" {
		t.Fatalf("level = %q", entry.Level)
	}
	if entry.Message != "opening daemon RPC session" {
		t.Fatalf("message = %q", entry.Message)
	}
	if entry.Attrs["rpcUrl"] != "http://localhost:3002/rpc" {
		t.Fatalf("rpcUrl = %q", entry.Attrs["rpcUrl"])
	}
	if entry.Attrs["transport"] != "HTTP/2 h2c" {
		t.Fatalf("transport = %q", entry.Attrs["transport"])
	}
}

func TestParseLine_plainPassthrough(t *testing.T) {
	_, ok := ParseLine("Connecting to backend...")
	if ok {
		t.Fatal("expected non-slog line")
	}
}

func TestFormatLine_noColor(t *testing.T) {
	line := `time=2026-06-25T20:36:21.832+02:00 level=WARN msg="disconnected from backend RPC" reason=locked`
	got := FormatLine(line, false)
	if got == line {
		t.Fatal("expected reformatted line")
	}
	if !containsAll(got, "WARN", "disconnected from backend RPC", "reason=locked") {
		t.Fatalf("unexpected format: %q", got)
	}
}

func TestFormatLine_color(t *testing.T) {
	line := `time=2026-06-25T20:36:21.832+02:00 level=ERROR msg="connection error" error="dial failed"`
	got := FormatLine(line, true)
	if !strings.Contains(got, ansiRed) || !strings.Contains(got, "connection error") {
		t.Fatalf("expected color codes in output: %q", got)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
