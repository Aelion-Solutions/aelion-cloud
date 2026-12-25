package servers

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Access level aliases (ports the ServerAccessLevel ordering from
// backend/services/group-access.ts).
const (
	AccessViewer   = types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER
	AccessOperator = types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR
	AccessOwner    = types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OWNER
)

var accessOrder = map[types.ServerAccessLevel]int{
	types.ServerAccessLevel_SERVER_ACCESS_LEVEL_UNSPECIFIED: 0,
	AccessViewer:   1,
	AccessOperator: 2,
	AccessOwner:    3,
}

// MeetsLevel ports meetsLevel.
func MeetsLevel(actual, required types.ServerAccessLevel) bool {
	return accessOrder[actual] >= accessOrder[required]
}

// ParseAccessLevel ports parseAccessLevel: accepts REST wire (`viewer`) or DB
// SCREAMING (`VIEWER`) forms.
func ParseAccessLevel(value string) types.ServerAccessLevel {
	if fromWire := mappers.ServerAccessLevelFromJSON(value); fromWire != types.ServerAccessLevel_SERVER_ACCESS_LEVEL_UNSPECIFIED {
		return fromWire
	}
	return mappers.ServerAccessLevelFromDb(value)
}

func maxAccessLevel(levels ...types.ServerAccessLevel) types.ServerAccessLevel {
	max := AccessViewer
	for _, l := range levels {
		if accessOrder[l] > accessOrder[max] {
			max = l
		}
	}
	return max
}

// AccessService ports backend/services/server-access.ts.
type AccessService struct {
	st         *store.Store
	q          *db.Queries
	roles      *roles.Service
	sftpResync func(ctx context.Context, nodeID string)
}

func NewAccessService(st *store.Store, rolesSvc *roles.Service) *AccessService {
	return &AccessService{st: st, q: st.Queries, roles: rolesSvc}
}

func (s *AccessService) SetSftpResync(fn func(ctx context.Context, nodeID string)) {
	s.sftpResync = fn
}

func (s *AccessService) resyncSftp(ctx context.Context, nodeID string) {
	if s.sftpResync != nil && nodeID != "" {
		s.sftpResync(ctx, nodeID)
	}
}

// EffectiveLevel returns the user's ACL on a server. ok is false when they
// have no grant (admins still return OWNER, true).
func (s *AccessService) EffectiveLevel(ctx context.Context, userID, serverID string) (types.ServerAccessLevel, bool, error) {
	isAdmin, err := s.IsAdmin(ctx, userID)
	if err != nil {
		return AccessViewer, false, err
	}
	if isAdmin {
		return AccessOwner, true, nil
	}
	row, err := s.q.GetServerAccessContext(ctx, db.GetServerAccessContextParams{UserID: userID, ServerID: serverID})
	if errors.Is(err, pgx.ErrNoRows) {
		return AccessViewer, false, nil
	}
	if err != nil {
		return AccessViewer, false, err
	}
	effective := resolveEffectiveLevel(userID, row)
	if !hasServerGrant(userID, row) {
		return AccessViewer, false, nil
	}
	return effective, true, nil
}

// hasServerGrant reports whether userID holds an actual ownership or membership
// grant on the server or its parent group. Checking non-nil owner pointers
// without comparing to userID would grant viewer access to any owned server.
func hasServerGrant(userID string, row db.GetServerAccessContextRow) bool {
	if row.ServerOwnerID != nil && *row.ServerOwnerID == userID {
		return true
	}
	if row.GroupOwnerID != nil && *row.GroupOwnerID == userID {
		return true
	}
	return row.ServerMemberLevel != nil || row.GroupMemberLevel != nil
}

// IsAdmin ports resolveUserPermissions's isAdmin flag: role slug "admin" or
// an effective "*" permission.
func (s *AccessService) IsAdmin(ctx context.Context, userID string) (bool, error) {
	row, err := s.q.GetUserRoleAndPermissions(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	roleSlug := ""
	if row.RoleSlug != nil {
		roleSlug = *row.RoleSlug
	}
	if roleSlug == "admin" {
		return true, nil
	}
	userPermissions := common.StringsFromJSON(row.Permissions)
	effective, err := s.roles.EffectivePermissions(ctx, roleSlug, userPermissions)
	if err != nil {
		return false, err
	}
	for _, p := range effective {
		if p == "*" {
			return true, nil
		}
	}
	return false, nil
}

// resolveEffectiveLevel ports resolveEffectiveLevel.
func resolveEffectiveLevel(userID string, row db.GetServerAccessContextRow) types.ServerAccessLevel {
	var levels []types.ServerAccessLevel
	if row.ServerOwnerID != nil && *row.ServerOwnerID == userID {
		levels = append(levels, AccessOwner)
	}
	if row.ServerMemberLevel != nil {
		levels = append(levels, mappers.ServerAccessLevelFromDb(string(*row.ServerMemberLevel)))
	}
	if row.GroupOwnerID != nil && *row.GroupOwnerID == userID {
		levels = append(levels, AccessOwner)
	}
	if row.GroupMemberLevel != nil {
		levels = append(levels, mappers.ServerAccessLevelFromDb(string(*row.GroupMemberLevel)))
	}
	if len(levels) == 0 {
		return AccessViewer
	}
	return maxAccessLevel(levels...)
}

// CanAccessServer ports canAccessServer.
func (s *AccessService) CanAccessServer(ctx context.Context, userID, serverID string, required types.ServerAccessLevel) (bool, error) {
	isAdmin, err := s.IsAdmin(ctx, userID)
	if err != nil {
		return false, err
	}
	if isAdmin {
		return true, nil
	}

	row, err := s.q.GetServerAccessContext(ctx, db.GetServerAccessContextParams{UserID: userID, ServerID: serverID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	effective := resolveEffectiveLevel(userID, row)
	if !hasServerGrant(userID, row) {
		return false, nil
	}

	return MeetsLevel(effective, required), nil
}

// AccessibleServerIDs ports getAccessibleServerIds. all=true means the
// caller may see every server (admin bypass); ids is only meaningful when
// all=false.
func (s *AccessService) AccessibleServerIDs(ctx context.Context, userID string, required types.ServerAccessLevel) (all bool, ids []string, err error) {
	isAdmin, err := s.IsAdmin(ctx, userID)
	if err != nil {
		return false, nil, err
	}
	if isAdmin {
		return true, nil, nil
	}

	var allowedLevels []db.ServerAccessLevel
	for _, lvl := range []types.ServerAccessLevel{AccessViewer, AccessOperator, AccessOwner} {
		if MeetsLevel(lvl, required) {
			allowedLevels = append(allowedLevels, mappers.ServerAccessLevelToDb(lvl))
		}
	}

	rows, err := s.q.ListAccessibleServerIDs(ctx, db.ListAccessibleServerIDsParams{UserID: &userID, Levels: allowedLevels})
	if err != nil {
		return false, nil, err
	}
	if rows == nil {
		rows = []string{}
	}
	return false, rows, nil
}

// AccessibleGroupIDs ports getAccessibleGroupIds. all=true means the
// caller may see every group (admin bypass); ids is only meaningful when
// all=false.
func (s *AccessService) AccessibleGroupIDs(ctx context.Context, userID string, required types.ServerAccessLevel) (all bool, ids []string, err error) {
	isAdmin, err := s.IsAdmin(ctx, userID)
	if err != nil {
		return false, nil, err
	}
	if isAdmin {
		return true, nil, nil
	}

	var allowedLevels []db.ServerAccessLevel
	for _, lvl := range []types.ServerAccessLevel{AccessViewer, AccessOperator, AccessOwner} {
		if MeetsLevel(lvl, required) {
			allowedLevels = append(allowedLevels, mappers.ServerAccessLevelToDb(lvl))
		}
	}

	rows, err := s.q.ListAccessibleGroupIDs(ctx, db.ListAccessibleGroupIDsParams{UserID: userID, Levels: allowedLevels})
	if err != nil {
		return false, nil, err
	}
	if rows == nil {
		rows = []string{}
	}
	return false, rows, nil
}

// EnsureServerOwner ports ensureServerOwner: sets the server owner and
// upserts the matching OWNER membership row.
func (s *AccessService) EnsureServerOwner(ctx context.Context, serverID, userID string) error {
	if err := s.q.SetServerOwner(ctx, db.SetServerOwnerParams{ID: serverID, OwnerID: &userID}); err != nil {
		return err
	}
	return s.q.UpsertServerMember(ctx, db.UpsertServerMemberParams{
		ID:       store.NewID(),
		ServerID: serverID,
		UserID:   userID,
		Level:    db.ServerAccessLevelOWNER,
	})
}

// UpsertServerMember ports upsertServerMember.
func (s *AccessService) UpsertServerMember(ctx context.Context, serverID, userID string, level types.ServerAccessLevel) error {
	if err := s.q.UpsertServerMember(ctx, db.UpsertServerMemberParams{
		ID:       store.NewID(),
		ServerID: serverID,
		UserID:   userID,
		Level:    mappers.ServerAccessLevelToDb(level),
	}); err != nil {
		return err
	}
	if srv, lerr := s.q.GetServerByID(ctx, serverID); lerr == nil {
		s.resyncSftp(ctx, srv.NodeID)
	}
	return nil
}

// TransferServerOwnership promotes userID to owner and demotes the previous
// owner to operator inside a single transaction.
func (s *AccessService) TransferServerOwnership(ctx context.Context, serverID, userID string) *common.ServiceError {
	existing, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return common.Err(err.Error(), "UPDATE_ERROR")
	}
	if _, err := s.q.GetUserByID(ctx, userID); errors.Is(err, pgx.ErrNoRows) {
		return common.Err("User not found", "NOT_FOUND")
	} else if err != nil {
		return common.Err(err.Error(), "UPDATE_ERROR")
	}

	tx, err := s.st.Pool.Begin(ctx)
	if err != nil {
		return common.Err(err.Error(), "UPDATE_ERROR")
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := qtx.SetServerOwner(ctx, db.SetServerOwnerParams{ID: serverID, OwnerID: &userID}); err != nil {
		return common.Err(err.Error(), "UPDATE_ERROR")
	}
	if existing.OwnerID != nil && *existing.OwnerID != userID {
		if err := qtx.UpsertServerMember(ctx, db.UpsertServerMemberParams{
			ID: store.NewID(), ServerID: serverID, UserID: *existing.OwnerID, Level: db.ServerAccessLevelOPERATOR,
		}); err != nil {
			return common.Err(err.Error(), "UPDATE_ERROR")
		}
	}
	if err := qtx.UpsertServerMember(ctx, db.UpsertServerMemberParams{
		ID: store.NewID(), ServerID: serverID, UserID: userID, Level: db.ServerAccessLevelOWNER,
	}); err != nil {
		return common.Err(err.Error(), "UPDATE_ERROR")
	}
	if err := tx.Commit(ctx); err != nil {
		return common.Err(err.Error(), "UPDATE_ERROR")
	}
	s.resyncSftp(ctx, existing.NodeID)
	return nil
}

// RemoveServerMember deletes a membership row; refuses to remove the current owner.
func (s *AccessService) RemoveServerMember(ctx context.Context, serverID, userID string) *common.ServiceError {
	existing, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return common.Err(err.Error(), "DELETE_ERROR")
	}
	if existing.OwnerID != nil && *existing.OwnerID == userID {
		return common.Err("Cannot remove current server owner. Transfer ownership first.", "OWNER_REQUIRED")
	}
	if err := s.q.DeleteServerMember(ctx, db.DeleteServerMemberParams{ServerID: serverID, UserID: userID}); err != nil {
		return common.Err(err.Error(), "DELETE_ERROR")
	}
	s.resyncSftp(ctx, existing.NodeID)
	return nil
}

// CanAccessGroup ports canAccessGroup from backend/services/group-access.ts.
func (s *AccessService) CanAccessGroup(ctx context.Context, userID, groupID string, required types.ServerAccessLevel) (bool, error) {
	isAdmin, err := s.IsAdmin(ctx, userID)
	if err != nil {
		return false, err
	}
	if isAdmin {
		return true, nil
	}

	row, err := s.q.GetGroupAccessContext(ctx, db.GetGroupAccessContextParams{UserID: userID, GroupID: groupID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if row.OwnerID != nil && *row.OwnerID == userID {
		return true, nil
	}
	if row.MemberLevel == nil {
		return false, nil
	}
	actual := ParseAccessLevel(string(*row.MemberLevel))
	return MeetsLevel(actual, required), nil
}

// EnsureGroupOwner ports ensureGroupOwner.
func (s *AccessService) EnsureGroupOwner(ctx context.Context, groupID, userID string) error {
	if err := s.q.SetServerGroupOwner(ctx, db.SetServerGroupOwnerParams{ID: groupID, OwnerID: &userID}); err != nil {
		return err
	}
	return s.q.UpsertGroupMember(ctx, db.UpsertGroupMemberParams{
		ID:      store.NewID(),
		GroupID: groupID,
		UserID:  userID,
		Level:   db.ServerAccessLevelOWNER,
	})
}

// UpsertGroupMember ports upsertGroupMember.
func (s *AccessService) UpsertGroupMember(ctx context.Context, groupID, userID string, level types.ServerAccessLevel) error {
	return s.q.UpsertGroupMember(ctx, db.UpsertGroupMemberParams{
		ID:      store.NewID(),
		GroupID: groupID,
		UserID:  userID,
		Level:   mappers.ServerAccessLevelToDb(level),
	})
}
