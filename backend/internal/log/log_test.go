package log

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
)

type errWriter struct{ err error }

func (w errWriter) Write([]byte) (int, error) { return 0, w.err }

type stubHandler struct {
	enabled   bool
	err       error
	records   []slog.Record
	attrs     []slog.Attr
	groups    []string
	withCount int
}

func (h *stubHandler) Enabled(context.Context, slog.Level) bool { return h.enabled }
func (h *stubHandler) Handle(_ context.Context, r slog.Record) error {
	h.records = append(h.records, r)
	return h.err
}
func (h *stubHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	cp := *h
	cp.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	cp.withCount++
	return &cp
}
func (h *stubHandler) WithGroup(name string) slog.Handler {
	cp := *h
	cp.groups = append(append([]string{}, h.groups...), name)
	return &cp
}

type captureSink struct {
	mu      sync.Mutex
	records []Record
}

func (s *captureSink) Write(rec Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = append(s.records, rec)
}

func TestConsoleHandlerFormattingAndColors(t *testing.T) {
	t.Parallel()

	levels := []struct {
		level    slog.Level
		wantTag  string
		wantCode string
	}{
		{slog.LevelDebug, "DEBUG", "\x1b[90mDEBUG\x1b[0m"},
		{slog.LevelInfo, "INFO", "\x1b[36mINFO\x1b[0m"},
		{slog.LevelWarn, "WARN", "\x1b[33mWARN\x1b[0m"},
		{slog.LevelError, "ERROR", "\x1b[31mERROR\x1b[0m"},
	}

	ts := time.Date(2026, 7, 29, 14, 5, 9, 0, time.UTC)

	for _, tc := range levels {
		t.Run("plain_"+tc.wantTag, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			h := newConsoleHandler(&buf, slog.LevelDebug, false).
				WithGroup("ignored").
				WithAttrs([]slog.Attr{slog.String("source", "rpc")})

			if !h.Enabled(context.Background(), tc.level) {
				t.Fatalf("expected level %v enabled", tc.level)
			}
			rec := slog.NewRecord(ts, tc.level, "hello world", 0)
			rec.AddAttrs(slog.Int("code", 200))
			if err := h.Handle(context.Background(), rec); err != nil {
				t.Fatalf("Handle: %v", err)
			}
			got := buf.String()
			want := "14:05:09 " + tc.wantTag + " hello world source=rpc code=200\n"
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})

		t.Run("color_"+tc.wantTag, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			h := newConsoleHandler(&buf, slog.LevelDebug, true)
			rec := slog.NewRecord(ts, tc.level, "colored", 0)
			if err := h.Handle(context.Background(), rec); err != nil {
				t.Fatalf("Handle: %v", err)
			}
			if !strings.Contains(buf.String(), tc.wantCode) {
				t.Fatalf("expected ANSI tag %q in %q", tc.wantCode, buf.String())
			}
		})
	}

	t.Run("level threshold and writer error", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("write failed")
		h := newConsoleHandler(errWriter{err: boom}, slog.LevelWarn, false)
		if h.Enabled(context.Background(), slog.LevelInfo) {
			t.Fatal("info should be disabled when min level is warn")
		}
		if !h.Enabled(context.Background(), slog.LevelError) {
			t.Fatal("error should be enabled when min level is warn")
		}
		rec := slog.NewRecord(ts, slog.LevelError, "fail", 0)
		if err := h.Handle(context.Background(), rec); !errors.Is(err, boom) {
			t.Fatalf("expected write error %v, got %v", boom, err)
		}
	})
}

func TestParseLevelAndLevelString(t *testing.T) {
	t.Parallel()

	parseCases := []struct {
		in   string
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
	for _, tc := range parseCases {
		if got := parseLevel(tc.in); got != tc.want {
			t.Errorf("parseLevel(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	strCases := []struct {
		level slog.Level
		want  string
	}{
		{slog.LevelDebug - 1, "DEBUG"},
		{slog.LevelDebug, "DEBUG"},
		{slog.LevelInfo, "INFO"},
		{slog.LevelWarn, "WARN"},
		{slog.LevelError, "ERROR"},
		{slog.LevelError + 4, "ERROR"},
	}
	for _, tc := range strCases {
		if got := levelString(tc.level); got != tc.want {
			t.Errorf("levelString(%v) = %q, want %q", tc.level, got, tc.want)
		}
	}
}

func TestFanoutHandler(t *testing.T) {
	t.Parallel()

	errA := errors.New("handler a failed")
	errB := errors.New("handler b failed")

	hDisabled := &stubHandler{enabled: false}
	hErrA := &stubHandler{enabled: true, err: errA}
	hErrB := &stubHandler{enabled: true, err: errB}

	f := &fanoutHandler{handlers: []slog.Handler{hDisabled, hErrA, hErrB}}
	if !f.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("expected Enabled=true when at least one child is enabled")
	}

	allDisabled := &fanoutHandler{handlers: []slog.Handler{hDisabled}}
	if allDisabled.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("expected Enabled=false when no child is enabled")
	}

	rec := slog.NewRecord(time.Now(), slog.LevelInfo, "event", 0)
	if err := f.Handle(context.Background(), rec); !errors.Is(err, errA) {
		t.Fatalf("expected first error %v, got %v", errA, err)
	}
	if len(hDisabled.records) != 0 || len(hErrA.records) != 1 || len(hErrB.records) != 1 {
		t.Fatalf("unexpected record counts: disabled=%d a=%d b=%d", len(hDisabled.records), len(hErrA.records), len(hErrB.records))
	}

	withAttrs := f.WithAttrs([]slog.Attr{slog.String("k", "v")}).(*fanoutHandler)
	for i, child := range withAttrs.handlers {
		sh := child.(*stubHandler)
		if len(sh.attrs) != 1 || sh.attrs[0].Key != "k" {
			t.Fatalf("child %d missing attr: %+v", i, sh.attrs)
		}
	}

	withGroup := f.WithGroup("grp").(*fanoutHandler)
	for i, child := range withGroup.handlers {
		sh := child.(*stubHandler)
		if len(sh.groups) != 1 || sh.groups[0] != "grp" {
			t.Fatalf("child %d missing group: %+v", i, sh.groups)
		}
	}
}

func TestDBSinkHandlerAndSetSink(t *testing.T) {
	prev := dbSink.Load()
	t.Cleanup(func() { dbSink.Store(prev) })

	h := &dbSinkHandler{level: slog.LevelInfo}
	if h.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("debug should not be enabled for info dbSinkHandler")
	}
	if !h.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("info should be enabled")
	}
	if h.WithGroup("g") != h {
		t.Fatal("WithGroup should return receiver")
	}

	// Nil sink is a safe no-op.
	SetSink(nil)
	if err := h.Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelInfo, "noop", 0)); err != nil {
		t.Fatalf("nil sink handle error: %v", err)
	}

	sink := &captureSink{}
	SetSink(sink)

	// Default source is "backend".
	r1 := slog.NewRecord(time.Now(), slog.LevelWarn, "disk low", 0)
	r1.AddAttrs(slog.Int("freeMB", 42))
	if err := h.Handle(context.Background(), r1); err != nil {
		t.Fatalf("Handle r1: %v", err)
	}

	// WithAttrs merges prefix attrs and extracts "source".
	h2 := h.WithAttrs([]slog.Attr{slog.String("source", "jobs"), slog.String("worker", "w1")})
	r2 := slog.NewRecord(time.Now(), slog.LevelError, "job failed", 0)
	r2.AddAttrs(slog.String("jobId", "j-9"))
	if err := h2.Handle(context.Background(), r2); err != nil {
		t.Fatalf("Handle r2: %v", err)
	}

	if len(sink.records) != 2 {
		t.Fatalf("expected 2 sink records, got %d", len(sink.records))
	}
	if sink.records[0].Source != "backend" || sink.records[0].Level != "WARN" || sink.records[0].Context["freeMB"] != int64(42) {
		t.Fatalf("unexpected record 0: %+v", sink.records[0])
	}
	if sink.records[1].Source != "jobs" || sink.records[1].Level != "ERROR" ||
		sink.records[1].Context["worker"] != "w1" || sink.records[1].Context["jobId"] != "j-9" {
		t.Fatalf("unexpected record 1: %+v", sink.records[1])
	}
	if _, exists := sink.records[1].Context["source"]; exists {
		t.Fatal("source attr should not be duplicated into Context map")
	}

	// Error values in context must serialize as strings, never empty JSON objects {}.
	type customErr struct{ msg string }
	var typedNilErr *customErr
	_ = typedNilErr
	r3 := slog.NewRecord(time.Now(), slog.LevelError, "sync failed", 0)
	r3.AddAttrs(
		slog.Any("error", fmt.Errorf("timeout: %w", errors.New("deadline exceeded"))),
		slog.Any("nilErr", error(nil)),
	)
	if err := h.Handle(context.Background(), r3); err != nil {
		t.Fatalf("Handle r3: %v", err)
	}
	rawCtx, err := json.Marshal(sink.records[2].Context)
	if err != nil {
		t.Fatalf("marshal context: %v", err)
	}
	if !strings.Contains(string(rawCtx), `"error":"timeout: deadline exceeded"`) {
		t.Fatalf("expected stringified error in JSON context, got %s", string(rawCtx))
	}
	if got := normalizeSinkAttrValue(slog.AnyValue((*os.PathError)(nil))); got != nil {
		t.Fatalf("expected nil for typed-nil error pointer, got %#v", got)
	}
}

func TestInitInitTestAndWith(t *testing.T) {
	prevSink := dbSink.Load()
	t.Cleanup(func() {
		dbSink.Store(prevSink)
		InitTest()
	})

	sink := &captureSink{}
	SetSink(sink)

	// lumberjack holds the rotated file open without exposing Close through slog,
	// so avoid t.TempDir() strict RemoveAll failure on Windows.
	tmpDir, err := os.MkdirTemp("", "aelion-log-test-*")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmpDir) })
	logPath := filepath.Join(tmpDir, "panel.log")
	Init(config.Logging{
		Level:         "debug",
		File:          true,
		FilePath:      logPath,
		MaxFileSizeMB: 5,
		MaxFiles:      2,
	}, config.EnvProduction)

	With("startup").Info("panel boot", "port", 8080)

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read rotated log file: %v", err)
	}
	if !strings.Contains(string(raw), "panel boot") || !strings.Contains(string(raw), `"source":"startup"`) {
		t.Fatalf("unexpected json log file contents: %s", raw)
	}
	if len(sink.records) != 1 || sink.records[0].Source != "startup" || sink.records[0].Message != "panel boot" {
		t.Fatalf("unexpected sink records after Init: %+v", sink.records)
	}

	// Init without file output in development mode.
	Init(config.Logging{Level: "info", File: false}, config.EnvDevelopment)
	With("rpc").Warn("dev warn")
	if len(sink.records) != 2 || sink.records[1].Source != "rpc" {
		t.Fatalf("expected second sink record, got %+v", sink.records)
	}

	InitTest()
	if Logger == nil {
		t.Fatal("InitTest must initialize Logger")
	}
}
