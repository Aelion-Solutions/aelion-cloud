package log

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLevelColor(t *testing.T) {
	cases := []struct {
		level string
		want  string
	}{
		{"DEBUG", ansiGray},
		{"WARN", ansiYellow},
		{"WARNING", ansiYellow},
		{"ERROR", ansiRed},
		{"INFO", ansiGreen},
		{"OTHER", ansiGreen},
	}
	for _, tc := range cases {
		if got := levelColor(tc.level); got != tc.want {
			t.Errorf("levelColor(%q) = %q, want %q", tc.level, got, tc.want)
		}
	}
}

func TestStreamIsTTY(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "not-tty-*")
	if err != nil {
		t.Fatal(err)
	}
	if streamIsTTY(f) {
		t.Fatal("regular file should not be reported as TTY")
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	// Closed file triggers Stat() error -> returns false.
	if streamIsTTY(f) {
		t.Fatal("closed file should not be reported as TTY")
	}
	_ = StdoutIsTTY()
}

func TestFormatEntryAndFormatLines(t *testing.T) {
	ts := time.Date(2026, 6, 25, 14, 30, 5, 123000000, time.UTC)

	t.Run("zero time returns raw", func(t *testing.T) {
		got := FormatEntry(Entry{Raw: "raw-line"}, false)
		if got != "raw-line" {
			t.Fatalf("got %q, want raw-line", got)
		}
	})

	t.Run("empty level defaults to INFO no attrs", func(t *testing.T) {
		got := FormatEntry(Entry{Time: ts, Message: "started"}, false)
		if !strings.Contains(got, "INFO ") || !strings.Contains(got, "started") {
			t.Fatalf("got %q", got)
		}
		gotColor := FormatEntry(Entry{Time: ts, Message: "started"}, true)
		if !strings.Contains(gotColor, ansiGreen) || !strings.Contains(gotColor, ansiBold) {
			t.Fatalf("got color %q", gotColor)
		}
	})

	t.Run("sorted attrs with whitespace quoting", func(t *testing.T) {
		got := FormatEntry(Entry{
			Time:    ts,
			Level:   "DEBUG",
			Message: "check",
			Attrs: map[string]string{
				"z": "plain",
				"a": "two words",
				"m": "has\ttab",
			},
		}, false)
		idxA := strings.Index(got, `a="two words"`)
		idxM := strings.Index(got, `m="has\ttab"`)
		idxZ := strings.Index(got, `z=plain`)
		if idxA < 0 || idxM < 0 || idxZ < 0 || idxA >= idxM || idxM >= idxZ {
			t.Fatalf("expected sorted quoted attrs, got %q", got)
		}
	})

	t.Run("FormatLines preserves empty and plain lines", func(t *testing.T) {
		input := strings.Join([]string{
			`time=2026-06-25T14:30:05Z level=INFO msg="hello" k=v`,
			"",
			"plain stdout line",
		}, "\n")
		got := FormatLines(input, false)
		parts := strings.Split(got, "\n")
		if len(parts) != 3 {
			t.Fatalf("expected 3 lines, got %d: %q", len(parts), got)
		}
		if !strings.Contains(parts[0], "hello") || !strings.Contains(parts[0], "k=v") {
			t.Fatalf("line 0 = %q", parts[0])
		}
		if parts[1] != "" {
			t.Fatalf("line 1 = %q, want empty", parts[1])
		}
		if parts[2] != "plain stdout line" {
			t.Fatalf("line 2 = %q", parts[2])
		}
	})
}

type stubHandler struct {
	enabled  bool
	records  []slog.Record
	err      error
	attrs    []slog.Attr
	groups   []string
	nextAttr slog.Handler
}

func (s *stubHandler) Enabled(_ context.Context, _ slog.Level) bool { return s.enabled }
func (s *stubHandler) Handle(_ context.Context, r slog.Record) error {
	s.records = append(s.records, r)
	return s.err
}
func (s *stubHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	s.attrs = append(s.attrs, attrs...)
	if s.nextAttr != nil {
		return s.nextAttr
	}
	return s
}
func (s *stubHandler) WithGroup(name string) slog.Handler {
	s.groups = append(s.groups, name)
	return s
}

func TestConsoleHandlerAndFanoutHandler(t *testing.T) {
	var buf bytes.Buffer
	ch := newConsoleHandler(&buf, slog.LevelWarn)

	if ch.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("expected INFO disabled at WARN level")
	}
	if !ch.Enabled(context.Background(), slog.LevelWarn) {
		t.Fatal("expected WARN enabled")
	}
	if ch.WithAttrs([]slog.Attr{slog.String("a", "b")}) != ch {
		t.Fatal("WithAttrs should return receiver")
	}
	if ch.WithGroup("g") != ch {
		t.Fatal("WithGroup should return receiver")
	}

	rec := slog.NewRecord(time.Now(), slog.LevelError, "boom", 0)
	rec.AddAttrs(slog.String("server", "lobby-1"))
	if err := ch.Handle(context.Background(), rec); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "boom") || !strings.Contains(out, "server=lobby-1") || !strings.HasSuffix(out, "\n") {
		t.Fatalf("unexpected console output: %q", out)
	}

	// Record with zero attrs.
	buf.Reset()
	recEmpty := slog.NewRecord(time.Now(), slog.LevelWarn, "quiet", 0)
	if err := ch.Handle(context.Background(), recEmpty); err != nil {
		t.Fatalf("Handle empty: %v", err)
	}
	if !strings.Contains(buf.String(), "quiet") {
		t.Fatalf("expected message in %q", buf.String())
	}

	// Fanout handler delegates Enabled, Handle, WithAttrs, WithGroup.
	fh := &stubHandler{enabled: false}
	con := &stubHandler{enabled: true}
	fan := &fanoutHandler{file: fh, console: con}
	if !fan.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("expected Enabled true when console enabled")
	}
	if err := fan.Handle(context.Background(), rec); err != nil {
		t.Fatalf("fanout Handle: %v", err)
	}
	if len(fh.records) != 1 || len(con.records) != 1 {
		t.Fatalf("expected both handlers to receive record: file=%d console=%d", len(fh.records), len(con.records))
	}
	_ = fan.WithAttrs([]slog.Attr{slog.String("k", "v")})
	_ = fan.WithGroup("grp")
	if len(fh.attrs) != 1 || len(con.attrs) != 1 || len(fh.groups) != 1 || len(con.groups) != 1 {
		t.Fatalf("WithAttrs/WithGroup not forwarded")
	}

	// Error from file handler short-circuits console handler.
	fhErr := &stubHandler{enabled: true, err: errors.New("disk full")}
	con2 := &stubHandler{enabled: true}
	fanErr := &fanoutHandler{file: fhErr, console: con2}
	if err := fanErr.Handle(context.Background(), rec); err == nil {
		t.Fatal("expected error from file handler")
	}
	if len(con2.records) != 0 {
		t.Fatal("console handler should not be called when file handler errors")
	}
}

func TestParseLevelAndLoggerLifecycle(t *testing.T) {
	t.Cleanup(func() {
		Close()
		InitTest()
	})

	levelCases := []struct {
		env  string
		want slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"warn", slog.LevelWarn},
		{"warning", slog.LevelWarn},
		{"error", slog.LevelError},
		{"info", slog.LevelInfo},
		{"", slog.LevelInfo},
		{"unknown", slog.LevelInfo},
	}
	for _, tc := range levelCases {
		t.Setenv("LOG_LEVEL", tc.env)
		if got := parseLevel(); got != tc.want {
			t.Errorf("parseLevel(%q) = %v, want %v", tc.env, got, tc.want)
		}
	}

	// Init with AELION_LOG_CONSOLE=0 writes to daemon.log under AELION_DATA_DIR.
	dataRoot := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dataRoot)
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("AELION_LOG_CONSOLE", "0")

	Init()
	Debug("dbg-msg", "k", 1)
	Info("info-msg", "k", 2)
	Warn("warn-msg", "k", 3)
	Error("err-msg", "k", 4)
	Close()
	Close() // idempotent

	logBytes, err := os.ReadFile(filepath.Join(dataRoot, "logs", "daemon.log"))
	if err != nil {
		t.Fatalf("read daemon.log: %v", err)
	}
	content := string(logBytes)
	for _, want := range []string{"dbg-msg", "info-msg", "warn-msg", "err-msg"} {
		if !strings.Contains(content, want) {
			t.Fatalf("daemon.log missing %q: %s", want, content)
		}
	}

	// Init with console mirroring enabled.
	t.Setenv("AELION_LOG_CONSOLE", "")
	Init()
	Info("mirrored-msg")
	Close()

	// InitCLI and InitTest.
	InitCLI()
	Info("cli-msg")
	InitTest()
	Info("test-msg")
}

func TestParseLine_EdgeCases(t *testing.T) {
	cases := []struct {
		name    string
		line    string
		wantOK  bool
		wantMsg string
		wantLvl string
	}{
		{"empty", "   ", false, "", ""},
		{"missing level", "time=2026-06-25T14:30:05Z foo=bar", false, "", ""},
		{"missing msg", "time=2026-06-25T14:30:05Z level=INFO foo=bar", false, "", ""},
		{"unclosed quote in msg", `time=2026-06-25T14:30:05Z level=INFO msg="unterminated`, false, "", ""},
		{"unclosed quote in time", `time="2026 level=INFO msg=hi`, false, "", ""},
		{"empty msg value", "time=2026-06-25T14:30:05Z level=INFO msg=", false, "", ""},
		{"unquoted msg with RFC3339", "time=2026-06-25T14:30:05Z level=warn msg=hello", true, "hello", "WARN"},
		{"quoted time and escaped msg", `time="2026-06-25T14:30:05Z" level="debug" msg="say \"hi\"\n\t\\ok" a="x \"y\"" b= c="unclosed`, true, "say \"hi\"\n\t\\ok", "DEBUG"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry, ok := ParseLine(tc.line)
			if ok != tc.wantOK {
				t.Fatalf("ParseLine(%q) ok=%v, want %v (entry=%+v)", tc.line, ok, tc.wantOK, entry)
			}
			if !ok {
				return
			}
			if entry.Message != tc.wantMsg {
				t.Fatalf("msg = %q, want %q", entry.Message, tc.wantMsg)
			}
			if entry.Level != tc.wantLvl {
				t.Fatalf("level = %q, want %q", entry.Level, tc.wantLvl)
			}
		})
	}

	// unquote passthrough for non-quoted string.
	if got, err := unquote("plain"); err != nil || got != "plain" {
		t.Fatalf("unquote(plain) = %q, %v", got, err)
	}
	// parseAttrs with non-key=val stops cleanly.
	if attrs := parseAttrs("noequals"); len(attrs) != 0 {
		t.Fatalf("expected empty attrs, got %v", attrs)
	}
	// parseAttrs with trailing key= sets empty value.
	if attrs := parseAttrs("k="); attrs["k"] != "" {
		t.Fatalf("expected empty value for k=, got %v", attrs)
	}
}
