package store

import (
	"context"
	"encoding/json"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// LogPublisher decouples the log-persist path from the RPC layer (ports
// publishSystemLogToRpc: "hook for system log creation - call after
// persisting a log row"). Defined here (rather than accepting an
// internal/rpc/eventbus.Publisher directly) to avoid store <-> rpc import
// cycle; internal/rpc/eventbus.Publisher implements this interface.
type LogPublisher interface {
	PublishSystemLog(rec SystemLogRecord)
}

// SystemLogRecord mirrors the system_logs row shape systemLogRecordToLogEntry
// (TS) maps into a LogEntry proto.
type SystemLogRecord struct {
	ID        string
	Source    db.LogSource
	Level     db.LogLevel
	Message   string
	Context   []byte
	NodeID    *string
	ServerID  *string
	UserID    *string
	Timestamp time.Time
}

// LogSink buffers slog records and flushes them into system_logs in batches,
// replacing the TS Winston DB transport. Records are dropped (never block the
// app) when the buffer is full.
type LogSink struct {
	store     *Store
	ch        chan applog.Record
	cancel    context.CancelFunc
	done      chan struct{}
	publisher LogPublisher
}

// NewLogSink starts the async writer and registers it with the log package.
// publisher may be nil (e.g. during early startup before the event bus
// wiring runs); logs are simply not fanned out to SubscribeLogs in that case.
func NewLogSink(s *Store, publisher LogPublisher) *LogSink {
	ctx, cancel := context.WithCancel(context.Background())
	sink := &LogSink{
		store:     s,
		ch:        make(chan applog.Record, 1024),
		cancel:    cancel,
		done:      make(chan struct{}),
		publisher: publisher,
	}
	go sink.run(ctx)
	applog.SetSink(sink)
	return sink
}

func (l *LogSink) Write(rec applog.Record) {
	select {
	case l.ch <- rec:
	default: // full buffer: drop rather than block hot paths
	}
}

func (l *LogSink) drainRemaining(batch []applog.Record) []applog.Record {
	for {
		select {
		case rec := <-l.ch:
			batch = append(batch, rec)
		default:
			return batch
		}
	}
}

func (l *LogSink) run(ctx context.Context) {
	defer close(l.done)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var batch []applog.Record
	flush := func() {
		if len(batch) == 0 {
			return
		}
		for _, rec := range batch {
			l.insert(ctx, rec)
		}
		batch = batch[:0]
	}
	for {
		select {
		case <-ctx.Done():
			batch = l.drainRemaining(batch)
			flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			for _, rec := range batch {
				l.insert(flushCtx, rec)
			}
			cancel()
			return
		case rec := <-l.ch:
			batch = append(batch, rec)
			if len(batch) >= 100 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (l *LogSink) insert(ctx context.Context, rec applog.Record) {
	var contextJSON []byte
	if len(rec.Context) > 0 {
		contextJSON, _ = json.Marshal(rec.Context)
	}
	id := NewID()
	source := mapLogSource(rec.Source)
	level := db.LogLevel(rec.Level)
	now := time.Now()
	if err := l.store.Queries.InsertSystemLog(ctx, db.InsertSystemLogParams{
		ID:      id,
		Source:  source,
		Level:   level,
		Message: rec.Message,
		Context: contextJSON,
	}); err != nil {
		return
	}
	if l.publisher != nil {
		l.publisher.PublishSystemLog(SystemLogRecord{
			ID:        id,
			Source:    source,
			Level:     level,
			Message:   rec.Message,
			Context:   contextJSON,
			Timestamp: now,
		})
	}
}

// Close stops the writer, flushing pending records.
func (l *LogSink) Close() {
	l.cancel()
	<-l.done
}

func mapLogSource(source string) db.LogSource {
	switch source {
	case "rpc":
		return db.LogSourceRPC
	case "jobs":
		return db.LogSourceJOBS
	case "api", "http":
		return db.LogSourceAPI
	case "database", "store":
		return db.LogSourceDATABASE
	case "system":
		return db.LogSourceSYSTEM
	default:
		return db.LogSourceBACKEND
	}
}
