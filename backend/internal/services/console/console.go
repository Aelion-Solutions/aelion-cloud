// Package console ports backend/services/console.ts: console-message
// persistence, paginated history and clear-history for a server.
//
// Scope note (phase 3b): cleanupOldMessages's sample-tail archival to the
// system log store (createSystemLog) is out of scope - pruning still runs
// but does not archive a sample of the deleted lines. See the TODO below.
package console

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// HistoryLimit ports CONSOLE_HISTORY_LIMIT (max messages per server / page).
const HistoryLimit = 1000

// DefaultRetention is the default age after which persisted console_logs rows
// are pruned by the background cleanup loop.
const DefaultRetention = 7 * 24 * time.Hour

// Message mirrors StoredConsoleMessage.
type Message struct {
	ServerID  string
	Timestamp string
	Type      types.ConsoleLineType
	Content   string
}

// Service ports ConsoleService.
type Service struct {
	q *db.Queries
}

func New(q *db.Queries) *Service {
	return &Service{q: q}
}

// AddMessage ports addConsoleMessage: best-effort, logs (via the returned
// error) rather than propagating to daemon-event callers.
func (s *Service) AddMessage(ctx context.Context, serverID string, lineType types.ConsoleLineType, content string) error {
	return s.q.InsertConsoleLog(ctx, db.InsertConsoleLogParams{
		ServerID: serverID,
		Type:     mappers.ConsoleLineTypeToDb(lineType),
		Content:  content,
	})
}

// Line is one console line to store.
type Line struct {
	ServerID string
	Type     types.ConsoleLineType
	Content  string
}

// AddMessages stores lines in order with one statement. A single bad line fails
// the statement as a whole, so then every line is tried on its own and only the
// bad ones are lost.
func (s *Service) AddMessages(ctx context.Context, lines []Line) error {
	switch len(lines) {
	case 0:
		return nil
	case 1:
		return s.AddMessage(ctx, lines[0].ServerID, lines[0].Type, lines[0].Content)
	}
	params := db.InsertConsoleLogsParams{
		ServerIds: make([]string, len(lines)),
		Types:     make([]string, len(lines)),
		Contents:  make([]string, len(lines)),
	}
	for i, line := range lines {
		params.ServerIds[i] = line.ServerID
		params.Types[i] = string(mappers.ConsoleLineTypeToDb(line.Type))
		params.Contents[i] = line.Content
	}
	err := s.q.InsertConsoleLogs(ctx, params)
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err // no answer from the database: the lines may be stored already
	}
	var errs []error
	for _, line := range lines {
		if err := s.AddMessage(ctx, line.ServerID, line.Type, line.Content); err != nil {
			errs = append(errs, fmt.Errorf("server %s: %w", line.ServerID, err))
		}
	}
	return errors.Join(errs...)
}

// HistoryOptions mirrors getConsoleHistory's options bag.
type HistoryOptions struct {
	Limit    int32
	AfterID  *int64
	BeforeID *int64
}

func rowToMessage(row db.ConsoleLog) Message {
	return Message{
		ServerID:  row.ServerID,
		Timestamp: row.Timestamp.UTC().Format("2006-01-02T15:04:05.000Z"),
		Type:      mappers.ConsoleLineTypeFromDb(string(row.Type)),
		Content:   row.Content,
	}
}

// GetHistory ports getConsoleHistory.
func (s *Service) GetHistory(ctx context.Context, serverID string, opts HistoryOptions) ([]Message, error) {
	limit := opts.Limit
	if limit <= 0 || limit > HistoryLimit {
		limit = HistoryLimit
	}
	rows, err := s.q.ListConsoleHistory(ctx, db.ListConsoleHistoryParams{
		ServerID:   serverID,
		AfterID:    opts.AfterID,
		BeforeID:   opts.BeforeID,
		LimitCount: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]Message, 0, len(rows))
	for _, row := range rows {
		out = append(out, rowToMessage(row))
	}
	return out, nil
}

// LatestResult mirrors getLatestConsoleMessages's return shape.
type LatestResult struct {
	Messages []Message
	LatestID *int64
}

// GetLatestMessages ports getLatestConsoleMessages (reversed to chronological order).
func (s *Service) GetLatestMessages(ctx context.Context, serverID string, limit int32) (LatestResult, error) {
	if limit <= 0 {
		limit = 100
	}
	maxID, err := s.q.GetMaxConsoleLogID(ctx, serverID)
	var latestID *int64
	if err == nil {
		latestID = &maxID
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return LatestResult{}, err
	}

	rows, err := s.q.ListLatestConsoleMessages(ctx, db.ListLatestConsoleMessagesParams{ServerID: serverID, Limit: limit})
	if err != nil {
		return LatestResult{}, err
	}
	messages := make([]Message, len(rows))
	for i, row := range rows {
		// rows are DESC (newest first); reverse in place for chronological order.
		messages[len(rows)-1-i] = rowToMessage(row)
	}
	return LatestResult{Messages: messages, LatestID: latestID}, nil
}

// DeleteServerHistory ports deleteServerConsoleHistory.
func (s *Service) DeleteServerHistory(ctx context.Context, serverID string) error {
	return s.q.DeleteServerConsoleHistory(ctx, serverID)
}

// PruneOldMessages deletes persisted console_logs rows older than maxAge.
// Falls back to DefaultRetention when maxAge <= 0.
func (s *Service) PruneOldMessages(ctx context.Context, maxAge time.Duration) (int64, error) {
	if s == nil || s.q == nil {
		return 0, nil
	}
	if maxAge <= 0 {
		maxAge = DefaultRetention
	}
	return s.q.DeleteConsoleLogsBefore(ctx, time.Now().Add(-maxAge))
}
