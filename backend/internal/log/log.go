// Package log configures the backend's structured slog stack:
// console + rotating file + an optional async database sink (system_logs).
// It mirrors the daemon's slog conventions (daemon/internal/log).
package log

import (
	"context"
	"log/slog"
	"os"
	"reflect"
	"sync"
	"sync/atomic"

	"gopkg.in/natefinch/lumberjack.v2"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
)

var Logger *slog.Logger = slog.Default()

// Record is the normalized shape handed to the database sink.
type Record struct {
	Level   string
	Source  string
	Message string
	Context map[string]any
}

// Sink receives log records asynchronously (implemented by the store layer;
// registered late to avoid an import cycle).
type Sink interface {
	Write(rec Record)
}

var dbSink atomic.Pointer[sinkBox]

type sinkBox struct{ s Sink }

// SetSink registers the database sink. Safe to call at any time.
func SetSink(s Sink) {
	dbSink.Store(&sinkBox{s: s})
}

// Init builds the logger from config. Call once at startup.
func Init(cfg config.Logging, env config.Environment) {
	level := parseLevel(cfg.Level)
	opts := &slog.HandlerOptions{Level: level}

	handlers := make([]slog.Handler, 0, 3)
	handlers = append(handlers, newConsoleHandler(os.Stdout, level, env != config.EnvProduction))

	if cfg.File {
		rotator := &lumberjack.Logger{
			Filename:   cfg.FilePath,
			MaxSize:    cfg.MaxFileSizeMB,
			MaxBackups: cfg.MaxFiles,
			Compress:   true,
		}
		handlers = append(handlers, slog.NewJSONHandler(rotator, opts))
	}

	handlers = append(handlers, &dbSinkHandler{level: slog.LevelInfo})

	Logger = slog.New(&fanoutHandler{handlers: handlers})
	slog.SetDefault(Logger)
}

// InitTest configures plain stdout logging for tests.
func InitTest() {
	Logger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	slog.SetDefault(Logger)
}

// With returns a child logger tagged with a source (matches the TS logger's
// `source` metadata convention, e.g. "rpc", "jobs", "auth").
func With(source string) *slog.Logger {
	return Logger.With(slog.String("source", source))
}

func parseLevel(v string) slog.Level {
	switch v {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// fanoutHandler forwards records to all child handlers.
type fanoutHandler struct {
	handlers []slog.Handler
}

func (f *fanoutHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range f.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (f *fanoutHandler) Handle(ctx context.Context, rec slog.Record) error {
	var firstErr error
	for _, h := range f.handlers {
		if !h.Enabled(ctx, rec.Level) {
			continue
		}
		if err := h.Handle(ctx, rec.Clone()); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (f *fanoutHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make([]slog.Handler, len(f.handlers))
	for i, h := range f.handlers {
		out[i] = h.WithAttrs(attrs)
	}
	return &fanoutHandler{handlers: out}
}

func (f *fanoutHandler) WithGroup(name string) slog.Handler {
	out := make([]slog.Handler, len(f.handlers))
	for i, h := range f.handlers {
		out[i] = h.WithGroup(name)
	}
	return &fanoutHandler{handlers: out}
}

// dbSinkHandler forwards info+ records to the registered database sink.
type dbSinkHandler struct {
	level slog.Level
	mu    sync.Mutex
	attrs []slog.Attr
}

func (d *dbSinkHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= d.level
}

func (d *dbSinkHandler) Handle(_ context.Context, rec slog.Record) error {
	box := dbSink.Load()
	if box == nil || box.s == nil {
		return nil
	}
	out := Record{
		Level:   levelString(rec.Level),
		Source:  "backend",
		Message: rec.Message,
		Context: map[string]any{},
	}
	collect := func(a slog.Attr) {
		if a.Key == "source" {
			out.Source = a.Value.String()
			return
		}
		out.Context[a.Key] = normalizeSinkAttrValue(a.Value)
	}
	d.mu.Lock()
	for _, a := range d.attrs {
		collect(a)
	}
	d.mu.Unlock()
	rec.Attrs(func(a slog.Attr) bool {
		collect(a)
		return true
	})
	box.s.Write(out)
	return nil
}

func (d *dbSinkHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	d.mu.Lock()
	merged := append(append([]slog.Attr{}, d.attrs...), attrs...)
	d.mu.Unlock()
	return &dbSinkHandler{level: d.level, attrs: merged}
}

func (d *dbSinkHandler) WithGroup(string) slog.Handler { return d }

func normalizeSinkAttrValue(v slog.Value) any {
	val := v.Resolve().Any()
	err, ok := val.(error)
	if !ok {
		return val
	}
	if err == nil {
		return nil
	}
	rv := reflect.ValueOf(err)
	if rv.Kind() == reflect.Ptr && rv.IsNil() {
		return nil
	}
	return err.Error()
}

func levelString(l slog.Level) string {
	switch {
	case l >= slog.LevelError:
		return "ERROR"
	case l >= slog.LevelWarn:
		return "WARN"
	case l >= slog.LevelInfo:
		return "INFO"
	default:
		return "DEBUG"
	}
}
