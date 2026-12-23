package jobs

import (
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// JobToProto maps a sqlc job row to the panel Job proto message.
func JobToProto(row db.Job) *types.Job {
	job := &types.Job{
		Id:          row.ID,
		Type:        mappers.JobTypeFromDb(string(row.Type)),
		Status:      mappers.JobStatusFromDb(string(row.Status)),
		Priority:    row.Priority,
		Progress:    row.Progress,
		Attempts:    row.Attempts,
		MaxAttempts: row.MaxAttempts,
		QueueName:   "default",
		CreatedAt:   timestamppb.New(row.CreatedAt),
	}
	if row.Error != nil {
		job.Error = row.Error
	}
	if row.ResourceType != nil {
		job.ResourceType = row.ResourceType
	}
	if row.ResourceID != nil {
		job.ResourceId = row.ResourceID
	}
	if row.CreatedBy != nil {
		job.CreatedBy = row.CreatedBy
	}
	if row.StartedAt != nil {
		job.StartedAt = timestamppb.New(*row.StartedAt)
	}
	if row.CompletedAt != nil {
		job.CompletedAt = timestamppb.New(*row.CompletedAt)
	}
	if row.CancelRequestedAt != nil {
		job.CancelRequestedAt = timestamppb.New(*row.CancelRequestedAt)
	}
	if row.CancelRequestedBy != nil {
		job.CancelRequestedBy = row.CancelRequestedBy
	}
	if len(row.Result) > 0 {
		s := string(row.Result)
		job.Result = &s
	}
	return job
}
