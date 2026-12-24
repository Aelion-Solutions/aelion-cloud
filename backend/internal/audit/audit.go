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
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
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

// Logger writes audit entries asynchronously.
type Logger struct {
	q   *db.Queries
	log *slog.Logger
}

func New(st *store.Store) *Logger {
	return &Logger{q: st.Queries, log: applog.With("audit")}
}

// Log records an entry in the background (non-blocking, errors are logged).
func (l *Logger) Log(entry Entry) {
	if l == nil || l.q == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := l.write(ctx, entry); err != nil {
			l.log.Error("Failed to create audit log", "error", err, "action", entry.Action, "resource", entry.Resource)
		}
	}()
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
