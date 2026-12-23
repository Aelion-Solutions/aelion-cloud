package clienthealth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"sort"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

var allowedEventTypes = map[string]bool{
	"error": true, "warning": true, "performance": true, "network": true,
}

// Service ports client-health ingest and stats.
type Service struct {
	q *db.Queries
}

func New(q *db.Queries) *Service { return &Service{q: q} }

type EventInput struct {
	EventType, Endpoint, ErrorCode, ErrorMessage, PageURL, SessionID string
	StatusCode, Duration                                             *int32
}

type ClientMeta struct {
	UserAgent, ClientID, UserID, IPAddress string
}

func AnonymizeIP(ip string) string {
	if ip == "" {
		return ""
	}
	if strings.Contains(ip, ".") {
		parts := strings.Split(ip, ".")
		if len(parts) >= 2 {
			return parts[0] + "." + parts[1] + ".xxx.xxx"
		}
	}
	if strings.Contains(ip, ":") {
		parts := strings.Split(ip, ":")
		if len(parts) >= 4 {
			return strings.Join(parts[:4], ":") + ":xxxx:xxxx:xxxx:xxxx"
		}
	}
	return ""
}

func HashClientID(userAgent, ip string) string {
	h := sha256.Sum256([]byte(userAgent + "-" + ip))
	return hex.EncodeToString(h[:])[:16]
}

func Clip(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

func MetaFromRequest(userAgent, userID, remoteAddr string) ClientMeta {
	host, _, _ := net.SplitHostPort(remoteAddr)
	if host == "" {
		host = remoteAddr
	}
	ua := Clip(userAgent, 500)
	return ClientMeta{
		UserAgent: ua, ClientID: HashClientID(ua, host), UserID: userID, IPAddress: AnonymizeIP(host),
	}
}

func (s *Service) RecordEvent(ctx context.Context, in EventInput, meta ClientMeta) *common.ServiceError {
	if !allowedEventTypes[in.EventType] {
		return common.Err("Invalid event type", "VALIDATION_ERROR")
	}
	id := store.NewID()
	var status, duration *int32
	if in.StatusCode != nil {
		status = in.StatusCode
	}
	if in.Duration != nil {
		duration = in.Duration
	}
	err := s.q.InsertClientHealthEvent(ctx, db.InsertClientHealthEventParams{
		ID: id, EventType: in.EventType, StatusCode: status,
		Endpoint: ptr(Clip(in.Endpoint, 500)), ErrorCode: ptr(Clip(in.ErrorCode, 100)),
		ErrorMessage: ptr(Clip(in.ErrorMessage, 1000)), UserAgent: ptr(meta.UserAgent),
		ClientID: ptr(meta.ClientID), UserID: ptr(meta.UserID), SessionID: ptr(Clip(in.SessionID, 100)),
		PageUrl: ptr(Clip(in.PageURL, 500)), Duration: duration, IpAddress: ptr(meta.IPAddress),
	})
	if err != nil {
		return common.Err("Failed to record event", "HEALTH_EVENT_ERROR")
	}
	return nil
}

func (s *Service) Stats(ctx context.Context, period string) (map[string]any, error) {
	start := periodStart(period)
	total, _ := s.q.CountClientHealthEventsSince(ctx, start)
	errors, _ := s.q.CountClientHealthEventsSinceByType(ctx, db.CountClientHealthEventsSinceByTypeParams{
		Timestamp: start, EventType: "error",
	})
	warnings, _ := s.q.CountClientHealthEventsSinceByType(ctx, db.CountClientHealthEventsSinceByTypeParams{
		Timestamp: start, EventType: "warning",
	})
	unique, _ := s.q.CountDistinctClientHealthClientsSince(ctx, start)
	breakdown, _ := s.q.ClientHealthStatusCodeBreakdown(ctx, start)
	topEndpoints, _ := s.q.ClientHealthTopErrorEndpoints(ctx, start)
	recent, _ := s.q.ListRecentClientHealthEvents(ctx, start)
	trendRows, _ := s.q.ListClientHealthEventsForTrend(ctx, start)

	serverErrors, clientErrors := 0, 0
	for _, row := range breakdown {
		if row.StatusCode == nil {
			continue
		}
		code := int(*row.StatusCode)
		if code >= 500 {
			serverErrors += int(row.Count)
		} else if code >= 400 {
			clientErrors += int(row.Count)
		}
	}
	errorRate := 0.0
	serverErrorRate := 0.0
	if total > 0 {
		errorRate = float64(errors) / float64(total) * 100
		serverErrorRate = float64(serverErrors) / float64(total) * 100
	}

	recentOut := make([]map[string]any, 0, len(recent))
	for _, row := range recent {
		recentOut = append(recentOut, map[string]any{
			"id": row.ID, "eventType": row.EventType, "statusCode": row.StatusCode,
			"endpoint": row.Endpoint, "errorCode": row.ErrorCode, "errorMessage": row.ErrorMessage,
			"pageUrl": row.PageUrl, "duration": row.Duration,
			"timestamp": row.Timestamp.UTC().Format(time.RFC3339Nano),
		})
	}

	breakdownOut := make([]map[string]any, 0, len(breakdown))
	for _, row := range breakdown {
		breakdownOut = append(breakdownOut, map[string]any{
			"statusCode": row.StatusCode,
			"count":      row.Count,
		})
	}
	topOut := make([]map[string]any, 0, len(topEndpoints))
	for _, row := range topEndpoints {
		topOut = append(topOut, map[string]any{
			"endpoint": row.Endpoint,
			"count":    row.Count,
		})
	}

	return map[string]any{
		"period": defaultPeriod(period),
		"summary": map[string]any{
			"totalEvents": total, "errorEvents": errors, "warningEvents": warnings,
			"uniqueClients": unique, "serverErrors": serverErrors, "clientErrors": clientErrors,
			"errorRate": errorRate, "serverErrorRate": serverErrorRate,
		},
		"statusCodeBreakdown": breakdownOut,
		"topErrorEndpoints":   topOut,
		"recentEvents":        recentOut,
		"hourlyTrend":         hourlyTrend(trendRows),
	}, nil
}

func (s *Service) Cleanup(ctx context.Context, olderThan string) (int64, error) {
	cutoff := time.Now().AddDate(0, 0, -30)
	switch olderThan {
	case "7d":
		cutoff = time.Now().AddDate(0, 0, -7)
	case "90d":
		cutoff = time.Now().AddDate(0, 0, -90)
	}
	return s.q.DeleteClientHealthEventsBefore(ctx, cutoff)
}

func periodStart(period string) time.Time {
	now := time.Now()
	switch period {
	case "1h":
		return now.Add(-time.Hour)
	case "7d":
		return now.AddDate(0, 0, -7)
	case "30d":
		return now.AddDate(0, 0, -30)
	default:
		return now.Add(-24 * time.Hour)
	}
}

func hourlyTrend(rows []db.ListClientHealthEventsForTrendRow) []map[string]any {
	buckets := map[string]map[string]int{}
	for _, row := range rows {
		hour := row.Timestamp.UTC().Truncate(time.Hour).Format(time.RFC3339)
		if buckets[hour] == nil {
			buckets[hour] = map[string]int{"total": 0, "errors": 0}
		}
		buckets[hour]["total"]++
		if row.EventType == "error" {
			buckets[hour]["errors"]++
		}
	}
	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, map[string]any{"hour": k, "total": buckets[k]["total"], "errors": buckets[k]["errors"]})
	}
	return out
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func defaultPeriod(period string) string {
	if period == "" {
		return "24h"
	}
	return period
}
