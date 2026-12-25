// Package audit ports backend/utils/audit.ts: centralized audit logging
// into the audit_logs table. Writes are asynchronous and never break the
// request flow.
package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	defaultAuditQueueSize  = 512
	defaultAuditMaxWorkers = 4
	auditWriteTimeout      = 10 * time.Second
)

// Entry mirrors the TS AuditLogData shape.
type Entry struct {
	UserID     string
	Username   string
	Action     string
	Resource   string
	ResourceID string
	Details    map[string]any
	IPAddress  string
	UserAgent  string
}

// Logger writes audit entries asynchronously using a bounded on-demand worker
// pool so bursts never spawn unbounded goroutines and idle loggers leak none.
type Logger struct {
	q          *db.Queries
	log        *slog.Logger
	queue      chan Entry
	maxWorkers int

	mu      sync.Mutex
	workers int
	closed  bool
	wg      sync.WaitGroup
}

func New(st *store.Store) *Logger {
	var q *db.Queries
	if st != nil {
		q = st.Queries
	}
	return newWithLimits(q, defaultAuditQueueSize, defaultAuditMaxWorkers)
}

func newWithLimits(q *db.Queries, queueSize, maxWorkers int) *Logger {
	if queueSize <= 0 {
		queueSize = defaultAuditQueueSize
	}
	if maxWorkers <= 0 {
		maxWorkers = defaultAuditMaxWorkers
	}
	return &Logger{
		q:          q,
		log:        applog.With("audit"),
		queue:      make(chan Entry, queueSize),
		maxWorkers: maxWorkers,
	}
}

// Log records an entry in the background (non-blocking, bounded concurrency,
// errors and backpressure drops are logged).
func (l *Logger) Log(entry Entry) {
	if l == nil || l.q == nil {
		return
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	if l.queue == nil {
		l.queue = make(chan Entry, defaultAuditQueueSize)
	}
	if l.maxWorkers <= 0 {
		l.maxWorkers = defaultAuditMaxWorkers
	}
	select {
	case l.queue <- entry:
	default:
		l.mu.Unlock()
		safeAction := strings.ReplaceAll(strings.ReplaceAll(entry.Action, "\r", ""), "\n", "")
		safeResource := strings.ReplaceAll(strings.ReplaceAll(entry.Resource, "\r", ""), "\n", "")
		l.log.Warn("Audit log queue full, dropping event", "action", safeAction, "resource", safeResource)
		return
	}
	if l.workers < l.maxWorkers {
		l.workers++
		l.wg.Add(1)
		go l.worker()
	}
	l.mu.Unlock()
}

// Close stops accepting new audit entries and waits for queued writes to drain
// until ctx expires.
func (l *Logger) Close(ctx context.Context) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()

	done := make(chan struct{})
	go func() {
		l.wg.Wait()
		close(done)
	}()
	if ctx == nil {
		<-done
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *Logger) worker() {
	defer l.wg.Done()
	for {
		l.mu.Lock()
		select {
		case entry := <-l.queue:
			l.mu.Unlock()
			l.writeWithTimeout(entry)
		default:
			l.workers--
			l.mu.Unlock()
			return
		}
	}
}

func (l *Logger) writeWithTimeout(entry Entry) {
	safeAction := strings.ReplaceAll(strings.ReplaceAll(entry.Action, "\r", ""), "\n", "")
	safeResource := strings.ReplaceAll(strings.ReplaceAll(entry.Resource, "\r", ""), "\n", "")
	defer func() {
		if r := recover(); r != nil {
			l.log.Error("Panic while creating audit log", "error", r, "action", safeAction, "resource", safeResource)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), auditWriteTimeout)
	defer cancel()
	if err := l.write(ctx, entry); err != nil {
		l.log.Error("Failed to create audit log", "error", err, "action", safeAction, "resource", safeResource)
	}
}

func (l *Logger) write(ctx context.Context, entry Entry) error {
	details := entry.Details
	if details == nil {
		details = map[string]any{}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		raw = []byte("{}")
	}
	return l.q.InsertAuditLog(ctx, db.InsertAuditLogParams{
		ID:         store.NewID(),
		UserID:     nilIfEmpty(entry.UserID),
		Username:   nilIfEmpty(entry.Username),
		Action:     entry.Action,
		Resource:   entry.Resource,
		ResourceID: nilIfEmpty(entry.ResourceID),
		Details:    raw,
		IpAddress:  nilIfEmpty(entry.IPAddress),
		UserAgent:  nilIfEmpty(entry.UserAgent),
	})
}

// FromRequest ports auditFromRequest: fills user + request metadata.
func (l *Logger) FromRequest(r *http.Request, userID, username, action, resource, resourceID string, details map[string]any) {
	if userID == "" {
		l.log.Warn("Attempted to create audit log without user context", "action", action, "resource", resource)
		return
	}
	l.Log(Entry{
		UserID:     userID,
		Username:   username,
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		Details:    details,
		IPAddress:  ClientIP(r),
		UserAgent:  r.UserAgent(),
	})
}

// ClientIP extracts the remote host (mirrors Express req.ip resolution).
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
