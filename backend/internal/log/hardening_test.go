package log

import (
	"bytes"
	"log/slog"
	"testing"
)

func TestConsoleHandlerWithAttrsSharesMutexPointer(t *testing.T) {
	var buf bytes.Buffer
	base := newConsoleHandler(&buf, slog.LevelDebug, false).(*consoleHandler)
	child := base.WithAttrs([]slog.Attr{slog.String("component", "test")}).(*consoleHandler)

	if base.mu == nil || child.mu == nil {
		t.Fatal("expected non-nil mutex pointer")
	}
	if base.mu != child.mu {
		t.Fatal("expected WithAttrs child handler to share parent mutex pointer")
	}
}
