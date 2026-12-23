package jobs

import (
	"context"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// UpdateJobProgress updates the tracking row and emits a jobUpdated panel
// event to the creating user (ports queue.ts updateActiveJobProgressByResource
// + publishJobUpdated).
func UpdateJobProgress(ctx context.Context, q *db.Queries, pub events.Publisher, arg db.UpdateJobProgressParams) error {
	if err := q.UpdateJobProgress(ctx, arg); err != nil {
		return err
	}
	EmitJobUpdated(ctx, q, pub, arg.ID)
	return nil
}
