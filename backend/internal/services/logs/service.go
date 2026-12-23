package logs

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Service ports backend/services/logs/*.
type Service struct {
	q *db.Queries
}

func New(q *db.Queries) *Service { return &Service{q: q} }

type AuditFilters struct {
	UserID, Resource, ResourceID, Search, StartDate, EndDate string
	Actions                                                  []string
	Limit, Offset                                            int
	SortOrder                                                string
}

type PaginatedAudit struct {
	Logs    []map[string]any `json:"logs"`
	Total   int              `json:"total"`
	Limit   int              `json:"limit"`
	Offset  int              `json:"offset"`
	HasMore bool             `json:"hasMore"`
}

func (s *Service) GetAuditLogs(ctx context.Context, f AuditFilters) (PaginatedAudit, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	params := db.ListAuditLogsParams{
		UserID: ptrOrNil(f.UserID), Resource: ptrOrNil(f.Resource), ResourceID: ptrOrNil(f.ResourceID),
		Actions: f.Actions, Search: ptrOrNil(f.Search),
		StartDate: parseTimePtr(f.StartDate), EndDate: parseTimePtr(f.EndDate),
		SortAsc: f.SortOrder == "asc", Limit: int32(limit), Offset: int32(offset),
	}
	rows, err := s.q.ListAuditLogs(ctx, params)
	if err != nil {
		return PaginatedAudit{}, err
	}
	total, err := s.q.CountAuditLogs(ctx, db.CountAuditLogsParams{
		UserID: params.UserID, Resource: params.Resource, ResourceID: params.ResourceID,
		Actions: params.Actions, Search: params.Search, StartDate: params.StartDate, EndDate: params.EndDate,
	})
	if err != nil {
		return PaginatedAudit{}, err
	}
	logs := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		logs = append(logs, auditToMap(row))
	}
	return PaginatedAudit{Logs: logs, Total: int(total), Limit: limit, Offset: offset, HasMore: offset+limit < int(total)}, nil
}

func (s *Service) GetAuditStats(ctx context.Context) (map[string]any, *common.ServiceError) {
	last24 := time.Now().Add(-24 * time.Hour)
	total, err := s.q.CountAuditLogsTotal(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch audit statistics", "FETCH_ERROR")
	}
	recent, err := s.q.CountAuditLogsSince(ctx, last24)
	if err != nil {
		return nil, common.Err("Failed to fetch audit statistics", "FETCH_ERROR")
	}
	actions, err := s.q.AuditLogActionCounts(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch audit statistics", "FETCH_ERROR")
	}
	byAction := map[string]int{}
	for _, a := range actions {
		byAction[a.Action] = int(a.Count)
	}
	users, err := s.q.AuditLogUserCounts(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch audit statistics", "FETCH_ERROR")
	}
	byUser := make([]map[string]any, 0, len(users))
	for _, u := range users {
		uid, name := "", ""
		if u.UserID != nil {
			uid = *u.UserID
		}
		if u.Username != nil {
			name = *u.Username
		}
		byUser = append(byUser, map[string]any{"userId": uid, "username": name, "count": u.Count})
	}
	return map[string]any{"totalActions": total, "recentActions": recent, "byAction": byAction, "byUser": byUser}, nil
}

func (s *Service) DeleteOldAuditLogs(ctx context.Context, olderThan time.Time) (int64, error) {
	return s.q.DeleteAuditLogsBefore(ctx, olderThan)
}

type SystemFilters struct {
	Sources, Levels                              []string
	ServerID, NodeID, Search, StartDate, EndDate string
	Limit, Offset                                int
	SortOrder                                    string
}

type PaginatedSystem struct {
	Logs    []map[string]any `json:"logs"`
	Total   int              `json:"total"`
	Limit   int              `json:"limit"`
	Offset  int              `json:"offset"`
	HasMore bool             `json:"hasMore"`
}

func (s *Service) GetSystemLogs(ctx context.Context, f SystemFilters) (PaginatedSystem, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	params := db.ListSystemLogsParams{
		Sources: toDBSources(f.Sources), Levels: toDBLevels(f.Levels),
		ServerID: ptrOrNil(f.ServerID), NodeID: ptrOrNil(f.NodeID), Search: ptrOrNil(f.Search),
		StartDate: parseTimePtr(f.StartDate), EndDate: parseTimePtr(f.EndDate),
		SortAsc: f.SortOrder == "asc", Limit: int32(limit), Offset: int32(offset),
	}
	rows, err := s.q.ListSystemLogs(ctx, params)
	if err != nil {
		return PaginatedSystem{}, err
	}
	total, err := s.q.CountSystemLogs(ctx, db.CountSystemLogsParams{
		Sources: params.Sources, Levels: params.Levels, ServerID: params.ServerID, NodeID: params.NodeID,
		Search: params.Search, StartDate: params.StartDate, EndDate: params.EndDate,
	})
	if err != nil {
		return PaginatedSystem{}, err
	}
	logs := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		logs = append(logs, systemToMap(row))
	}
	return PaginatedSystem{Logs: logs, Total: int(total), Limit: limit, Offset: offset, HasMore: offset+limit < int(total)}, nil
}

func (s *Service) GetSystemLogStats(ctx context.Context) (map[string]any, *common.ServiceError) {
	last24 := time.Now().Add(-24 * time.Hour)
	total, err := s.q.CountSystemLogsTotal(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch system statistics", "FETCH_ERROR")
	}
	errors, err := s.q.CountSystemLogsSinceByLevel(ctx, db.CountSystemLogsSinceByLevelParams{Level: "ERROR", Timestamp: last24})
	if err != nil {
		return nil, common.Err("Failed to fetch system statistics", "FETCH_ERROR")
	}
	warns, err := s.q.CountSystemLogsSinceByLevel(ctx, db.CountSystemLogsSinceByLevelParams{Level: "WARN", Timestamp: last24})
	if err != nil {
		return nil, common.Err("Failed to fetch system statistics", "FETCH_ERROR")
	}
	levels, err := s.q.SystemLogLevelCounts(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch system statistics", "FETCH_ERROR")
	}
	sources, err := s.q.SystemLogSourceCounts(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch system statistics", "FETCH_ERROR")
	}
	byLevel := map[string]int{}
	for _, l := range levels {
		byLevel[mappers.LogLevelToJSON(mappers.LogLevelFromDb(string(l.Level)))] = int(l.Count)
	}
	bySource := map[string]int{}
	for _, src := range sources {
		raw := src.Source
		if raw == "socket" {
			raw = "RPC"
		}
		bySource[mappers.LogSourceToJSON(mappers.LogSourceFromDb(string(raw)))] = int(src.Count)
	}
	return map[string]any{
		"totalLogs": total, "recentErrors": errors, "recentWarnings": warns,
		"byLevel": byLevel, "bySource": bySource,
	}, nil
}

type CreateSystemLogInput struct {
	Source, Level, Message              string
	Context                             map[string]any
	StackTrace                          string
	NodeID, ServerID, UserID, SessionID string
}

func (s *Service) CreateSystemLog(ctx context.Context, in CreateSystemLogInput) (map[string]any, *common.ServiceError) {
	id := store.NewID()
	var ctxRaw []byte
	if in.Context != nil {
		ctxRaw, _ = json.Marshal(in.Context)
	}
	var stack, node, server, user, session *string
	if in.StackTrace != "" {
		stack = &in.StackTrace
	}
	if in.NodeID != "" {
		node = &in.NodeID
	}
	if in.ServerID != "" {
		server = &in.ServerID
	}
	if in.UserID != "" {
		user = &in.UserID
	}
	if in.SessionID != "" {
		session = &in.SessionID
	}
	if err := s.q.InsertSystemLog(ctx, db.InsertSystemLogParams{
		ID: id, Source: toDBSource(in.Source), Level: toDBLevel(in.Level), Message: in.Message,
		Context: ctxRaw, StackTrace: stack, NodeID: node, ServerID: server, UserID: user, SessionID: session,
	}); err != nil {
		return nil, common.Err("Failed to create system log", "CREATE_ERROR")
	}
	return systemToMap(db.SystemLog{
		ID: id, Source: toDBSource(in.Source), Level: toDBLevel(in.Level), Message: in.Message,
		Context: ctxRaw, StackTrace: stack, NodeID: node, ServerID: server, UserID: user, SessionID: session,
		Timestamp: time.Now(),
	}), nil
}

func (s *Service) CreateClientLog(ctx context.Context, level, message string, context map[string]any, stackTrace, userID, sessionID string) *common.ServiceError {
	_, err := s.CreateSystemLog(ctx, CreateSystemLogInput{
		Source: "client", Level: level, Message: message, Context: context,
		StackTrace: stackTrace, UserID: userID, SessionID: sessionID,
	})
	if err != nil {
		return common.Err("Failed to log client error", "LOG_ERROR")
	}
	return nil
}

func (s *Service) DeleteOldSystemLogs(ctx context.Context, olderThan time.Time) (int64, error) {
	return s.q.DeleteSystemLogsBefore(ctx, olderThan)
}

func auditToMap(row db.AuditLog) map[string]any {
	var details any
	if len(row.Details) > 0 {
		_ = json.Unmarshal(row.Details, &details)
	}
	return map[string]any{
		"id": row.ID, "userId": row.UserID, "username": row.Username, "action": row.Action,
		"resource": row.Resource, "resourceId": row.ResourceID, "details": details,
		"ipAddress": row.IpAddress, "userAgent": row.UserAgent,
		"createdAt": row.Timestamp.UTC().Format(time.RFC3339Nano),
		"timestamp": row.Timestamp.UTC().Format(time.RFC3339Nano),
	}
}

func systemToMap(row db.SystemLog) map[string]any {
	var context any
	if len(row.Context) > 0 {
		_ = json.Unmarshal(row.Context, &context)
	}
	rawSource := string(row.Source)
	if rawSource == "socket" {
		rawSource = "RPC"
	}
	out := map[string]any{
		"id":      row.ID,
		"source":  mappers.LogSourceToJSON(mappers.LogSourceFromDb(rawSource)),
		"level":   mappers.LogLevelToJSON(mappers.LogLevelFromDb(string(row.Level))),
		"message": row.Message, "context": context,
		"stackTrace": row.StackTrace, "nodeId": row.NodeID, "serverId": row.ServerID,
		"userId": row.UserID, "sessionId": row.SessionID,
		"timestamp": row.Timestamp.UTC().Format(time.RFC3339Nano),
	}
	if row.StackTrace != nil && *row.StackTrace != "" {
		out["stack"] = *row.StackTrace
	}
	return out
}

func ptrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func parseTimePtr(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t, err = time.Parse("2006-01-02T15:04:05Z07:00", s)
	}
	if err != nil {
		return nil
	}
	return &t
}

func toDBSource(s string) db.LogSource {
	switch s {
	case "backend":
		return "BACKEND"
	case "daemon":
		return "DAEMON"
	case "database":
		return "DATABASE"
	case "api":
		return "API"
	case "socket", "rpc":
		return "RPC"
	case "client":
		return "CLIENT"
	case "node":
		return "NODE"
	case "server":
		return "SERVER"
	case "jobs":
		return "JOBS"
	case "system":
		return "SYSTEM"
	default:
		return "BACKEND"
	}
}

func toDBLevel(s string) db.LogLevel {
	switch s {
	case "debug":
		return "DEBUG"
	case "info":
		return "INFO"
	case "warn":
		return "WARN"
	case "error":
		return "ERROR"
	case "fatal":
		return "FATAL"
	default:
		return "INFO"
	}
}

func toDBSources(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, string(toDBSource(s)))
	}
	return out
}

func toDBLevels(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, string(toDBLevel(s)))
	}
	return out
}
