package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// JobFilter mirrors shared JobFilterInput.
type JobFilter struct {
	Type, Status  []string
	CreatedBy     string
	ResourceType  string
	ResourceID    string
	Limit, Offset int
}

// RestRecord mirrors jobDataToRestRecord.
type RestRecord map[string]any

func jobToRest(row db.Job) RestRecord {
	var payload, result any
	_ = json.Unmarshal(row.Payload, &payload)
	if len(row.Result) > 0 {
		_ = json.Unmarshal(row.Result, &result)
	}
	rec := RestRecord{
		"id": row.ID, "type": jobTypeToWire(row.Type), "status": jobStatusToWire(row.Status),
		"priority": row.Priority, "payload": payload, "progress": row.Progress,
		"createdAt": row.CreatedAt.UTC().Format(time.RFC3339Nano),
		"attempts":  row.Attempts, "maxAttempts": row.MaxAttempts, "queueName": "default",
	}
	if len(row.Result) > 0 {
		rec["result"] = result
	}
	if row.Error != nil {
		rec["error"] = *row.Error
	}
	if row.ResourceType != nil {
		rec["resourceType"] = *row.ResourceType
	}
	if row.ResourceID != nil {
		rec["resourceId"] = *row.ResourceID
	}
	if row.StartedAt != nil {
		rec["startedAt"] = row.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	if row.CompletedAt != nil {
		rec["completedAt"] = row.CompletedAt.UTC().Format(time.RFC3339Nano)
	}
	if row.CreatedBy != nil {
		rec["createdBy"] = *row.CreatedBy
	}
	if row.CancelRequestedAt != nil {
		rec["cancelRequestedAt"] = row.CancelRequestedAt.UTC().Format(time.RFC3339Nano)
	}
	if row.CancelRequestedBy != nil {
		rec["cancelRequestedBy"] = *row.CancelRequestedBy
	}
	return rec
}

func jobTypeToWire(t db.JobType) string {
	return strings.ToLower(strings.ReplaceAll(string(t), "_", "."))
}

func jobStatusToWire(s db.JobStatus) string {
	return strings.ToLower(string(s))
}

func parseJobTypes(in []string) []db.JobType {
	if len(in) == 0 {
		return nil
	}
	out := make([]db.JobType, 0, len(in))
	for _, raw := range in {
		s := strings.ToUpper(strings.ReplaceAll(raw, ".", "_"))
		out = append(out, db.JobType(s))
	}
	return out
}

func parseJobStatuses(in []string) []db.JobStatus {
	if len(in) == 0 {
		return nil
	}
	out := make([]db.JobStatus, 0, len(in))
	for _, raw := range in {
		out = append(out, db.JobStatus(strings.ToUpper(raw)))
	}
	return out
}

// List returns jobs matching the filter.
func (d *Dispatcher) List(ctx context.Context, filter JobFilter) ([]RestRecord, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > math.MaxInt32 {
		offset = math.MaxInt32
	}
	rows, err := d.st.Queries.ListJobs(ctx, db.ListJobsParams{
		Types: parseJobTypes(filter.Type), Statuses: parseJobStatuses(filter.Status),
		CreatedBy: ptr(filter.CreatedBy), ResourceType: ptr(filter.ResourceType), ResourceID: ptr(filter.ResourceID),
		Limit: int32(limit), Offset: int32(offset),
	})
	if err != nil {
		return nil, err
	}
	out := make([]RestRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, jobToRest(row))
	}
	return out, nil
}

// Count returns the total number of jobs matching the filter.
func (d *Dispatcher) Count(ctx context.Context, filter JobFilter) (int, error) {
	total, err := d.st.Queries.CountJobs(ctx, db.CountJobsParams{
		Types: parseJobTypes(filter.Type), Statuses: parseJobStatuses(filter.Status),
		CreatedBy: ptr(filter.CreatedBy), ResourceType: ptr(filter.ResourceType), ResourceID: ptr(filter.ResourceID),
	})
	if err != nil {
		return 0, err
	}
	return int(total), nil
}

// Get returns one job by id.
func (d *Dispatcher) Get(ctx context.Context, id string) (RestRecord, error) {
	row, err := d.st.Queries.GetJobByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return jobToRest(row), nil
}

// GetByMessageID ports getJobByMessageId (Idempotency-Key replay).
func (d *Dispatcher) GetByMessageID(ctx context.Context, messageID, createdBy string) (RestRecord, error) {
	msgID := messageID
	row, err := d.st.Queries.GetJobByMessageID(ctx, db.GetJobByMessageIDParams{
		MessageID: &msgID,
		CreatedBy: ptr(createdBy),
	})
	if err != nil {
		return nil, err
	}
	return jobToRest(row), nil
}

// Stats returns aggregate job counts.
func (d *Dispatcher) Stats(ctx context.Context) (map[string]any, error) {
	statuses, err := d.st.Queries.JobStatusCounts(ctx)
	if err != nil {
		return nil, err
	}
	types, err := d.st.Queries.JobTypeCounts(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"total": 0, "pending": 0, "processing": 0, "completed": 0, "failed": 0, "cancelled": 0,
		"byType": map[string]int{},
	}
	byType := out["byType"].(map[string]int)
	for _, row := range statuses {
		key := jobStatusToWire(row.Status)
		out[key] = int(row.Count)
		out["total"] = out["total"].(int) + int(row.Count)
	}
	for _, row := range types {
		byType[jobTypeToWire(row.Type)] = int(row.Count)
	}
	return out, nil
}

// Cleanup deletes old terminal jobs.
func (d *Dispatcher) Cleanup(ctx context.Context, olderThanDays int) (int64, error) {
	if olderThanDays <= 0 {
		olderThanDays = 30
	}
	cutoff := time.Now().AddDate(0, 0, -olderThanDays)
	return d.st.Queries.CleanupOldJobs(ctx, &cutoff)
}

// RecoverStaleTracking runs tracking-only recovery.
func (d *Dispatcher) RecoverStaleTracking(ctx context.Context, staleMinutes int) (int, error) {
	if staleMinutes <= 0 {
		staleMinutes = 3
	}
	cutoff := time.Now().Add(-time.Duration(staleMinutes) * time.Minute)
	stale, err := d.st.Queries.ListStaleTrackingOnlyJobs(ctx, cutoff)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, job := range stale {
		if d.resolveStaleTrackingJob(ctx, job, staleMinutes) {
			n++
		}
	}
	return n, nil
}

func (d *Dispatcher) resolveStaleTrackingJob(ctx context.Context, job db.Job, staleMinutes int) bool {
	if job.ResourceType != nil && *job.ResourceType == "server" && job.ResourceID != nil {
		server, err := d.st.Queries.GetServerByID(ctx, *job.ResourceID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				msg := fmt.Sprintf("[STALE_TRACKING] Deploy tracking expired after %d minute(s); server record was removed", staleMinutes)
				return d.failTrackingJob(ctx, job.ID, msg)
			}
			return false
		}
		switch server.Status {
		case db.ServerStatusPROVISIONING:
			return d.failTrackingJob(ctx, job.ID, fmt.Sprintf("[STALE_TRACKING] Provisioning did not finish within %d minute(s)", staleMinutes))
		case db.ServerStatusERROR:
			return d.failTrackingJob(ctx, job.ID, "[STALE_TRACKING] Server provisioning failed")
		default:
			result, _ := json.Marshal(map[string]any{"serverId": server.ID, "stage": "complete", "message": "Recovered from stale deploy tracking job"})
			return d.st.Queries.CompleteJobRow(ctx, db.CompleteJobRowParams{ID: job.ID, Result: result}) == nil
		}
	}
	if job.Progress >= 100 {
		result, _ := json.Marshal(map[string]any{"stage": "complete", "message": "Recovered stale tracking job at 100% progress"})
		return d.st.Queries.CompleteJobRow(ctx, db.CompleteJobRowParams{ID: job.ID, Result: result}) == nil
	}
	return d.failTrackingJob(ctx, job.ID, fmt.Sprintf("[STALE_TRACKING] Tracking job exceeded %d minute(s) without terminal status", staleMinutes))
}

func (d *Dispatcher) failTrackingJob(ctx context.Context, jobID, message string) bool {
	result, _ := json.Marshal(map[string]string{"reason": "STALE_TRACKING"})
	err := message
	return d.st.Queries.FailJobRowPermanently(ctx, db.FailJobRowPermanentlyParams{ID: jobID, Error: &err, Result: result}) == nil
}

// ClearTerminal deletes completed/failed/cancelled jobs.
func (d *Dispatcher) ClearTerminal(ctx context.Context) (int64, error) {
	return d.st.Queries.ClearTerminalJobs(ctx)
}

// ClearTracking deletes tracking rows (optionally including terminal).
func (d *Dispatcher) ClearTracking(ctx context.Context, includeTerminal bool) (int64, error) {
	return d.st.Queries.ClearAllTrackingJobs(ctx, includeTerminal)
}

// Cancel returns whether cancellation was requested for a running job.
func (d *Dispatcher) Cancel(ctx context.Context, id string, by *string) (bool, error) {
	row, err := d.st.Queries.GetJobByID(ctx, id)
	if err != nil {
		return false, err
	}
	if row.Status == db.JobStatusCOMPLETED || row.Status == db.JobStatusFAILED || row.Status == db.JobStatusCANCELLED {
		return false, pgx.ErrNoRows
	}
	wasProcessing := row.Status == db.JobStatusPROCESSING
	if err := d.CancelJob(ctx, id, by); err != nil {
		return false, err
	}
	return wasProcessing, nil
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
