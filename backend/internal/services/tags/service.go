// Package tags implements panel organization tags (GitHub-style labels).
package tags

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

var hexColorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// Service manages organization tags and resource assignments.
type Service struct {
	q *db.Queries
}

func NewService(st *store.Store) *Service {
	return &Service{q: st.Queries}
}

// Tag is the REST/JSON shape for an organization tag.
type Tag struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Color       string  `json:"color"`
	Description *string `json:"description,omitempty"`
	CreatedAt   string  `json:"createdAt,omitempty"`
	UpdatedAt   string  `json:"updatedAt,omitempty"`
}

func toTag(row db.Tag) Tag {
	return Tag{
		ID:          row.ID,
		Name:        row.Name,
		Color:       row.Color,
		Description: row.Description,
		CreatedAt:   row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func normalizeColor(color string) (string, *common.ServiceError) {
	c := strings.TrimSpace(color)
	if !hexColorRe.MatchString(c) {
		return "", common.Err("color must be a hex value like #d73a4a", "VALIDATION_ERROR")
	}
	return strings.ToLower(c), nil
}

func normalizeName(name string) (string, *common.ServiceError) {
	n := strings.TrimSpace(name)
	if n == "" || len(n) > 50 {
		return "", common.Err("name is required (max 50 characters)", "VALIDATION_ERROR")
	}
	return n, nil
}

func (s *Service) List(ctx context.Context) ([]Tag, error) {
	rows, err := s.q.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Tag, 0, len(rows))
	for _, row := range rows {
		out = append(out, toTag(row))
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id string) (Tag, *common.ServiceError) {
	row, err := s.q.GetTagByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tag{}, common.Err("Tag not found", "NOT_FOUND")
	}
	if err != nil {
		return Tag{}, common.Err(err.Error(), "FETCH_ERROR")
	}
	return toTag(row), nil
}

type CreateInput struct {
	Name        string
	Color       string
	Description *string
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Tag, *common.ServiceError) {
	name, svcErr := normalizeName(in.Name)
	if svcErr != nil {
		return Tag{}, svcErr
	}
	color, svcErr := normalizeColor(in.Color)
	if svcErr != nil {
		return Tag{}, svcErr
	}
	if _, err := s.q.FindTagIDByNameLower(ctx, name); err == nil {
		return Tag{}, common.Err("Tag name already exists", "CONFLICT")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Tag{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	var desc *string
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if d != "" {
			desc = &d
		}
	}
	row, err := s.q.InsertTag(ctx, db.InsertTagParams{
		ID:          store.NewID(),
		Name:        name,
		Color:       color,
		Description: desc,
	})
	if err != nil {
		return Tag{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	return toTag(row), nil
}

type UpdateInput struct {
	Name        *string
	Color       *string
	Description *string
}

func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (Tag, *common.ServiceError) {
	if _, err := s.q.GetTagByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return Tag{}, common.Err("Tag not found", "NOT_FOUND")
	} else if err != nil {
		return Tag{}, common.Err(err.Error(), "UPDATE_ERROR")
	}
	params := db.UpdateTagParams{ID: id}
	if in.Name != nil {
		name, svcErr := normalizeName(*in.Name)
		if svcErr != nil {
			return Tag{}, svcErr
		}
		if existing, err := s.q.FindTagIDByNameLower(ctx, name); err == nil && existing != id {
			return Tag{}, common.Err("Tag name already exists", "CONFLICT")
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Tag{}, common.Err(err.Error(), "UPDATE_ERROR")
		}
		params.Name = &name
	}
	if in.Color != nil {
		color, svcErr := normalizeColor(*in.Color)
		if svcErr != nil {
			return Tag{}, svcErr
		}
		params.Color = &color
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		params.Description = &d
	}
	row, err := s.q.UpdateTag(ctx, params)
	if err != nil {
		return Tag{}, common.Err(err.Error(), "UPDATE_ERROR")
	}
	return toTag(row), nil
}

func (s *Service) Delete(ctx context.Context, id string) *common.ServiceError {
	if _, err := s.q.GetTagByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Tag not found", "NOT_FOUND")
	} else if err != nil {
		return common.Err(err.Error(), "DELETE_ERROR")
	}
	if err := s.q.DeleteTag(ctx, id); err != nil {
		return common.Err(err.Error(), "DELETE_ERROR")
	}
	return nil
}

func (s *Service) ListForServer(ctx context.Context, serverID string) ([]Tag, *common.ServiceError) {
	if _, err := s.q.GetServerByID(ctx, serverID); errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Server not found", "NOT_FOUND")
	} else if err != nil {
		return nil, common.Err(err.Error(), "FETCH_ERROR")
	}
	rows, err := s.q.ListTagsForServer(ctx, serverID)
	if err != nil {
		return nil, common.Err(err.Error(), "FETCH_ERROR")
	}
	out := make([]Tag, 0, len(rows))
	for _, row := range rows {
		out = append(out, toTag(row))
	}
	return out, nil
}

func (s *Service) ListForGroup(ctx context.Context, groupID string) ([]Tag, *common.ServiceError) {
	if _, err := s.q.GetServerGroupByID(ctx, groupID); errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Group not found", "NOT_FOUND")
	} else if err != nil {
		return nil, common.Err(err.Error(), "FETCH_ERROR")
	}
	rows, err := s.q.ListTagsForGroup(ctx, groupID)
	if err != nil {
		return nil, common.Err(err.Error(), "FETCH_ERROR")
	}
	out := make([]Tag, 0, len(rows))
	for _, row := range rows {
		out = append(out, toTag(row))
	}
	return out, nil
}

func (s *Service) SetForServer(ctx context.Context, serverID string, tagIDs []string) ([]Tag, *common.ServiceError) {
	if _, err := s.q.GetServerByID(ctx, serverID); errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Server not found", "NOT_FOUND")
	} else if err != nil {
		return nil, common.Err(err.Error(), "UPDATE_ERROR")
	}
	if svcErr := s.validateTagIDs(ctx, tagIDs); svcErr != nil {
		return nil, svcErr
	}
	if err := s.q.DeleteServerTags(ctx, serverID); err != nil {
		return nil, common.Err(err.Error(), "UPDATE_ERROR")
	}
	for _, tagID := range uniqueIDs(tagIDs) {
		if err := s.q.InsertServerTag(ctx, db.InsertServerTagParams{
			ID: store.NewID(), ServerID: serverID, TagID: tagID,
		}); err != nil {
			return nil, common.Err(err.Error(), "UPDATE_ERROR")
		}
	}
	return s.ListForServer(ctx, serverID)
}

func (s *Service) SetForGroup(ctx context.Context, groupID string, tagIDs []string) ([]Tag, *common.ServiceError) {
	if _, err := s.q.GetServerGroupByID(ctx, groupID); errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Group not found", "NOT_FOUND")
	} else if err != nil {
		return nil, common.Err(err.Error(), "UPDATE_ERROR")
	}
	if svcErr := s.validateTagIDs(ctx, tagIDs); svcErr != nil {
		return nil, svcErr
	}
	if err := s.q.DeleteGroupTags(ctx, groupID); err != nil {
		return nil, common.Err(err.Error(), "UPDATE_ERROR")
	}
	for _, tagID := range uniqueIDs(tagIDs) {
		if err := s.q.InsertGroupTag(ctx, db.InsertGroupTagParams{
			ID: store.NewID(), GroupID: groupID, TagID: tagID,
		}); err != nil {
			return nil, common.Err(err.Error(), "UPDATE_ERROR")
		}
	}
	return s.ListForGroup(ctx, groupID)
}

func (s *Service) validateTagIDs(ctx context.Context, tagIDs []string) *common.ServiceError {
	ids := uniqueIDs(tagIDs)
	if len(ids) == 0 {
		return nil
	}
	count, err := s.q.CountTagsByIDs(ctx, ids)
	if err != nil {
		return common.Err(err.Error(), "VALIDATION_ERROR")
	}
	if count != int64(len(ids)) {
		return common.Err("One or more tags were not found", "NOT_FOUND")
	}
	return nil
}

func uniqueIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
