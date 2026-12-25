package log

import (
	"os"
	"path/filepath"
	"testing"
)

func TestW3LogParseEdgeBranches(t *testing.T) {
	// Quoted time & escaped quotes in nextToken and parseMsgValue + unterminated quote failures.
	e, ok := ParseLine(`time="2026-01-01T00:00:00Z" level="INFO" msg="hello \"world\"" k="a\"b" empty=`)
	if !ok || e.Level != "INFO" || e.Message != `hello "world"` || e.Attrs["k"] != `a"b` || e.Attrs["empty"] != "" {
		t.Fatalf("ParseLine quoted: ok=%v entry=%+v", ok, e)
	}

	// Non-RFC3339Nano fallback timestamp.
	if _, ok := ParseLine(`time=not-a-time level=WARN msg=ok`); !ok {
		t.Fatal("expected ok even with unparseable timestamp")
	}

	// Unterminated quoted token fails nextToken and parseMsgValue.
	if _, ok := ParseLine(`time="unterminated level=INFO msg=x`); ok {
		t.Fatal("expected false for unterminated quoted time")
	}
	if _, ok := ParseLine(`time=2026-01-01T00:00:00Z level=INFO msg="unterminated`); ok {
		t.Fatal("expected false for unterminated quoted msg")
	}
	if _, ok := ParseLine(`time=2026-01-01T00:00:00Z level=INFO msg=`); ok {
		t.Fatal("expected false for empty msg")
	}

	// parseAttrs with unterminated quoted value breaks cleanly.
	attrs := parseAttrs(`a="ok" b="unterminated`)
	if attrs["a"] != "ok" {
		t.Fatalf("parseAttrs partial = %+v", attrs)
	}

	// Init when logs dir is blocked by a regular file falls back cleanly to stderr.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_DATA_DIR", blocker)
	t.Setenv("AELION_LOG_CONSOLE", "0")
	t.Cleanup(func() {
		Close()
		InitTest()
	})
	Init()
	if logFile != nil {
		t.Fatal("expected nil logFile when logs dir blocked")
	}
}
