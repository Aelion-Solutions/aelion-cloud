package log

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// consoleHandler renders compact human-readable lines for terminals,
// optionally with ANSI colors in development.
type consoleHandler struct {
	mu     *sync.Mutex
	out    io.Writer
	level  slog.Level
	color  bool
	prefix []slog.Attr
}

func newConsoleHandler(out io.Writer, level slog.Level, color bool) slog.Handler {
	return &consoleHandler{mu: &sync.Mutex{}, out: out, level: level, color: color}
}

func (c *consoleHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= c.level
}

func (c *consoleHandler) Handle(_ context.Context, rec slog.Record) error {
	var b strings.Builder
	b.WriteString(rec.Time.Format(time.TimeOnly))
	b.WriteByte(' ')
	b.WriteString(c.levelTag(rec.Level))
	b.WriteByte(' ')
	b.WriteString(rec.Message)

	write := func(a slog.Attr) {
		b.WriteByte(' ')
		b.WriteString(a.Key)
		b.WriteByte('=')
		fmt.Fprintf(&b, "%v", a.Value.Any())
	}
	for _, a := range c.prefix {
		write(a)
	}
	rec.Attrs(func(a slog.Attr) bool {
		write(a)
		return true
	})
	b.WriteByte('\n')

	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := io.WriteString(c.out, b.String())
	return err
}

func (c *consoleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &consoleHandler{
		mu:     c.mu,
		out:    c.out,
		level:  c.level,
		color:  c.color,
		prefix: append(append([]slog.Attr{}, c.prefix...), attrs...),
	}
}

func (c *consoleHandler) WithGroup(string) slog.Handler { return c }

func (c *consoleHandler) levelTag(l slog.Level) string {
	tag := levelString(l)
	if !c.color {
		return tag
	}
	var code string
	switch {
	case l >= slog.LevelError:
		code = "31" // red
	case l >= slog.LevelWarn:
		code = "33" // yellow
	case l >= slog.LevelInfo:
		code = "36" // cyan
	default:
		code = "90" // gray
	}
	return "\x1b[" + code + "m" + tag + "\x1b[0m"
}
