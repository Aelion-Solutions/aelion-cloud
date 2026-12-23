package nodes

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// LoadBundle fetches a node with its satellite rows for panel publish paths.
func LoadBundle(ctx context.Context, q *db.Queries, id string) (*Bundle, error) {
	node, err := q.GetNodeByID(ctx, id)
	if err != nil {
		return nil, err
	}
	bundle := &Bundle{Node: node}
	if res, err := q.GetNodeResourcesByNodeID(ctx, id); err == nil {
		bundle.Resources = &res
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if sec, err := q.GetNodeSecurityByNodeID(ctx, id); err == nil {
		bundle.Security = &sec
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if hw, err := q.GetNodeHardwareByNodeID(ctx, id); err == nil {
		bundle.Hardware = &hw
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if cfgRow, err := q.GetNodeConfigByNodeID(ctx, id); err == nil {
		bundle.Config = &cfgRow
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return bundle, nil
}
