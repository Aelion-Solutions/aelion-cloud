package users

import (
	"bytes"
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// CreateInput mirrors CreateUserInput.
type CreateInput struct {
	Username    string   `json:"username"`
	Email       string   `json:"email"`
	Password    string   `json:"password"`
	FirstName   string   `json:"firstName"`
	LastName    string   `json:"lastName"`
	RoleID      string   `json:"roleId"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

// UpdateInput mirrors UpdateUserInput. HasFirstName/HasLastName track the TS
// `'firstName' in input` presence checks.
type UpdateInput struct {
	Username     string
	Email        string
	Password     string
	FirstName    *string
	HasFirstName bool
	LastName     *string
	HasLastName  bool
	RoleID       string
	Role         string
	Permissions  []string
	IsActive     *bool
}

// FieldNames lists the updated field names for audit details (Object.keys).
func (in UpdateInput) FieldNames() []string {
	out := []string{}
	if in.Username != "" {
		out = append(out, "username")
	}
	if in.Email != "" {
		out = append(out, "email")
	}
	if in.Password != "" {
		out = append(out, "password")
	}
	if in.HasFirstName {
		out = append(out, "firstName")
	}
	if in.HasLastName {
		out = append(out, "lastName")
	}
	if in.RoleID != "" {
		out = append(out, "roleId")
	}
	if in.Role != "" {
		out = append(out, "role")
	}
	if in.Permissions != nil {
		out = append(out, "permissions")
	}
	if in.IsActive != nil {
		out = append(out, "isActive")
	}
	return out
}

func (s *Service) mapUserWithRole(ctx context.Context, user db.User, logOp, errMsg, errCode string) (*UserData, *common.ServiceError) {
	role, err := s.roleForUser(ctx, user.RoleID)
	if err != nil {
		s.log.Error(logOp, "error", err)
		return nil, common.Err(errMsg, errCode)
	}
	data := mapUser(user, role)
	return &data, nil
}

func (s *Service) fetchUserData(ctx context.Context, id, logOp, errMsg string) (*UserData, *common.ServiceError) {
	user, err := s.q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("User not found", "NOT_FOUND")
		}
		s.log.Error(logOp, "error", err)
		return nil, common.Err(errMsg, "FETCH_ERROR")
	}
	return s.mapUserWithRole(ctx, user, logOp, errMsg, "FETCH_ERROR")
}

func (s *Service) resolveInputRole(ctx context.Context, roleID, roleSlug string, useDefault bool, logOp, errMsg, errCode string) (*roles.Role, *common.ServiceError) {
	switch {
	case roleID != "":
		role, err := s.roles.ByID(ctx, roleID)
		if err != nil {
			s.log.Error(logOp, "error", err)
			return nil, common.Err(errMsg, errCode)
		}
		if role == nil {
			return nil, common.Err("Invalid role ID", "INVALID_ROLE")
		}
		return role, nil
	case roleSlug != "":
		role, err := s.roles.BySlug(ctx, roleSlug)
		if err != nil {
			s.log.Error(logOp, "error", err)
			return nil, common.Err(errMsg, errCode)
		}
		if role == nil {
			return nil, common.Err("Invalid role", "INVALID_ROLE")
		}
		return role, nil
	case useDefault:
		role, err := s.roles.Default(ctx)
		if err != nil {
			s.log.Error(logOp, "error", err)
			return nil, common.Err(errMsg, errCode)
		}
		return role, nil
	default:
		return nil, nil
	}
}

// CurrentUser ports getCurrentUser.
func (s *Service) CurrentUser(ctx context.Context, userID string) (*UserData, *common.ServiceError) {
	return s.fetchUserData(ctx, userID, "getCurrentUser error", "Failed to fetch user profile")
}

// UpdateCurrentUserEmail ports updateCurrentUserEmail.
func (s *Service) UpdateCurrentUserEmail(ctx context.Context, userID, email string) (*UserData, *common.ServiceError) {
	if v := common.ValidateEmail(email); !v.Valid {
		return nil, common.Err(v.Error, "INVALID_EMAIL")
	}

	inUse, err := s.q.EmailInUseByOther(ctx, db.EmailInUseByOtherParams{Email: email, ID: userID})
	if err != nil {
		s.log.Error("updateCurrentUserEmail error", "error", err)
		return nil, common.Err("Failed to update profile", "UPDATE_ERROR")
	}
	if inUse {
		return nil, common.Err("Email already in use", "CONFLICT")
	}

	if err := s.q.UpdateUserEmail(ctx, db.UpdateUserEmailParams{ID: userID, Email: email}); err != nil {
		s.log.Error("updateCurrentUserEmail error", "error", err)
		return nil, common.Err("Failed to update profile", "UPDATE_ERROR")
	}
	return s.CurrentUser(ctx, userID)
}

// FindAll ports findAll.
func (s *Service) FindAll(ctx context.Context) ([]UserData, *common.ServiceError) {
	rows, err := s.q.ListUsersWithRole(ctx)
	if err != nil {
		s.log.Error("findAll error", "error", err)
		return nil, common.Err("Failed to fetch users", "FETCH_ERROR")
	}
	allRoles, err := s.roles.All(ctx)
	if err != nil {
		s.log.Error("findAll error", "error", err)
		return nil, common.Err("Failed to fetch users", "FETCH_ERROR")
	}
	byID := make(map[string]roles.Role, len(allRoles))
	for _, r := range allRoles {
		byID[r.ID] = r
	}

	out := make([]UserData, 0, len(rows))
	for _, row := range rows {
		var role *roles.Role
		if row.RoleID != nil {
			if r, ok := byID[*row.RoleID]; ok {
				role = &r
			}
		}
		out = append(out, mapUser(db.User{
			ID:          row.ID,
			Username:    row.Username,
			Email:       row.Email,
			FirstName:   row.FirstName,
			LastName:    row.LastName,
			AvatarUrl:   row.AvatarUrl,
			RoleID:      row.RoleID,
			Permissions: row.Permissions,
			IsActive:    row.IsActive,
			LastLogin:   row.LastLogin,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		}, role))
	}
	return out, nil
}

// FindByID ports findById.
func (s *Service) FindByID(ctx context.Context, id string) (*UserData, *common.ServiceError) {
	return s.fetchUserData(ctx, id, "findById error", "Failed to fetch user")
}

// Create ports create.
func (s *Service) Create(ctx context.Context, input CreateInput, createdBy string) (*UserData, *common.ServiceError) {
	if v := common.ValidateUsername(input.Username); !v.Valid {
		return nil, common.Err(v.Error, "INVALID_USERNAME")
	}
	if v := common.ValidateEmail(input.Email); !v.Valid {
		return nil, common.Err(v.Error, "INVALID_EMAIL")
	}
	if v := common.ValidatePassword(input.Password); !v.Valid {
		return nil, common.Err(v.Error, "WEAK_PASSWORD")
	}

	resolvedRole, svcErr := s.resolveInputRole(ctx, input.RoleID, input.Role, true, "create error", "Failed to create user", "CREATE_ERROR")
	if svcErr != nil {
		return nil, svcErr
	}
	var resolvedRoleID *string
	resolvedRoleSlug := "viewer"
	if resolvedRole != nil {
		resolvedRoleID = &resolvedRole.ID
		resolvedRoleSlug = resolvedRole.Slug
	}

	s.log.Info("Creating new user", "username", input.Username, "email", input.Email, "role", resolvedRoleSlug, "createdBy", createdBy)

	exists, err := s.q.UsernameOrEmailExists(ctx, db.UsernameOrEmailExistsParams{Username: input.Username, Email: input.Email})
	if err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create user", "CREATE_ERROR")
	}
	if exists {
		s.log.Warn("User creation failed - duplicate username or email", "username", input.Username, "email", input.Email)
		return nil, common.Err("Username or email already exists", "CONFLICT")
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), s.cfg.Security.BcryptRounds)
	if err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create user", "CREATE_ERROR")
	}

	permissions := input.Permissions
	if permissions == nil {
		permissions = []string{}
	}
	var firstName, lastName *string
	if input.FirstName != "" {
		firstName = &input.FirstName
	}
	if input.LastName != "" {
		lastName = &input.LastName
	}

	user, err := s.q.CreateUser(ctx, db.CreateUserParams{
		ID:           store.NewID(),
		Username:     input.Username,
		Email:        input.Email,
		PasswordHash: string(passwordHash),
		FirstName:    firstName,
		LastName:     lastName,
		RoleID:       resolvedRoleID,
		Permissions:  common.StringsToJSON(permissions),
		IsActive:     true,
	})
	if err != nil {
		s.log.Error("create error", "error", err)
		return nil, common.Err("Failed to create user", "CREATE_ERROR")
	}

	data, svcErr := s.mapUserWithRole(ctx, user, "create error", "Failed to create user", "CREATE_ERROR")
	if svcErr != nil {
		return nil, svcErr
	}
	s.log.Info("User created successfully", "userId", user.ID, "username", user.Username, "role", resolvedRoleSlug, "createdBy", createdBy)
	return data, nil
}

func (s *Service) validateUserUpdate(ctx context.Context, id string, existing db.User, input UpdateInput) *common.ServiceError {
	if input.Username != "" {
		if v := common.ValidateUsername(input.Username); !v.Valid {
			return common.Err(v.Error, "INVALID_USERNAME")
		}
		if input.Username != existing.Username {
			conflict, err := s.q.UsernameInUseByOther(ctx, db.UsernameInUseByOtherParams{Username: input.Username, ID: id})
			if err != nil {
				s.log.Error("update error", "error", err)
				return common.Err("Failed to update user", "UPDATE_ERROR")
			}
			if conflict {
				return common.Err("Username already in use", "CONFLICT")
			}
		}
	}
	if input.Email != "" {
		if v := common.ValidateEmail(input.Email); !v.Valid {
			return common.Err(v.Error, "INVALID_EMAIL")
		}
		if input.Email != existing.Email {
			conflict, err := s.q.EmailInUseByOther(ctx, db.EmailInUseByOtherParams{Email: input.Email, ID: id})
			if err != nil {
				s.log.Error("update error", "error", err)
				return common.Err("Failed to update user", "UPDATE_ERROR")
			}
			if conflict {
				return common.Err("Email already in use", "CONFLICT")
			}
		}
	}
	if input.Password != "" {
		if v := common.ValidatePassword(input.Password); !v.Valid {
			return common.Err(v.Error, "WEAK_PASSWORD")
		}
	}
	return nil
}

// Update ports update.
func (s *Service) Update(ctx context.Context, id string, input UpdateInput) (*UserData, *common.ServiceError) {
	existing, err := s.q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("User not found", "NOT_FOUND")
		}
		s.log.Error("update error", "error", err)
		return nil, common.Err("Failed to update user", "UPDATE_ERROR")
	}

	if svcErr := s.validateUserUpdate(ctx, id, existing, input); svcErr != nil {
		return nil, svcErr
	}

	params := db.UpdateUserParams{ID: id}
	hasUpdates := false

	if input.Username != "" {
		params.Username = &input.Username
		hasUpdates = true
	}
	if input.Email != "" {
		params.Email = &input.Email
		hasUpdates = true
	}
	if input.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), s.cfg.Security.BcryptRounds)
		if err != nil {
			s.log.Error("update error", "error", err)
			return nil, common.Err("Failed to update user", "UPDATE_ERROR")
		}
		hashStr := string(hash)
		params.PasswordHash = &hashStr
		hasUpdates = true
	}
	if input.Permissions != nil {
		params.Permissions = common.StringsToJSON(input.Permissions)
		hasUpdates = true
	}
	if input.IsActive != nil {
		params.IsActive = input.IsActive
		hasUpdates = true
	}
	if input.HasFirstName {
		params.SetFirstName = true
		if input.FirstName != nil && *input.FirstName != "" {
			params.FirstName = input.FirstName
		}
		hasUpdates = true
	}
	if input.HasLastName {
		params.SetLastName = true
		if input.LastName != nil && *input.LastName != "" {
			params.LastName = input.LastName
		}
		hasUpdates = true
	}

	if role, svcErr := s.resolveInputRole(ctx, input.RoleID, input.Role, false, "update error", "Failed to update user", "UPDATE_ERROR"); svcErr != nil {
		return nil, svcErr
	} else if role != nil {
		params.RoleID = &role.ID
		hasUpdates = true
	}

	if !hasUpdates {
		return nil, common.Err("No updates provided", "NO_UPDATES")
	}

	user, err := s.q.UpdateUser(ctx, params)
	if err != nil {
		s.log.Error("update error", "error", err)
		return nil, common.Err("Failed to update user", "UPDATE_ERROR")
	}
	if shouldRevokeAfterUpdate(existing, input, params) {
		s.InvalidateUserAuth(ctx, id)
	}
	return s.mapUserWithRole(ctx, user, "update error", "Failed to update user", "UPDATE_ERROR")
}

func shouldRevokeAfterUpdate(existing db.User, input UpdateInput, params db.UpdateUserParams) bool {
	if input.IsActive != nil && !*input.IsActive {
		return true
	}
	if input.Password != "" {
		return true
	}
	if params.RoleID != nil && (existing.RoleID == nil || *existing.RoleID != *params.RoleID) {
		return true
	}
	if input.Permissions != nil && !bytes.Equal(existing.Permissions, params.Permissions) {
		return true
	}
	return false
}

// Delete ports deleteUser (self-delete + original-admin protection).
func (s *Service) Delete(ctx context.Context, id, currentUserID string) (string, *common.ServiceError) {
	if id == currentUserID {
		return "", common.Err("Cannot delete your own account", "SELF_DELETE")
	}

	user, err := s.q.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", common.Err("User not found", "NOT_FOUND")
		}
		s.log.Error("deleteUser error", "error", err)
		return "", common.Err("Failed to delete user", "DELETE_ERROR")
	}

	firstUserID, err := s.q.GetFirstUserID(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.log.Error("deleteUser error", "error", err)
		return "", common.Err("Failed to delete user", "DELETE_ERROR")
	}
	if firstUserID == id {
		return "", common.Err("Cannot delete the original administrator account", "PROTECTED_USER")
	}

	// Reassign the user's resources to the admin performing the deletion and
	// then delete the account, all in one transaction so a partial failure
	// neither orphans resources (owner_id is ON DELETE SET NULL) nor leaves
	// some reassigned while the account survives. s.pool is nil under test, so
	// fall back to the plain path there.
	if s.pool != nil {
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			s.log.Error("deleteUser error", "error", err)
			return "", common.Err("Failed to delete user", "DELETE_ERROR")
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if svcErr := s.reassignAndDeleteUser(ctx, s.q.WithTx(tx), id, currentUserID); svcErr != nil {
			return "", svcErr
		}
		if err := tx.Commit(ctx); err != nil {
			s.log.Error("deleteUser error", "error", err)
			return "", common.Err("Failed to delete user", "DELETE_ERROR")
		}
	} else if svcErr := s.reassignAndDeleteUser(ctx, s.q, id, currentUserID); svcErr != nil {
		return "", svcErr
	}

	s.InvalidateUserAuth(ctx, id)
	return user.Username, nil
}

// reassignAndDeleteUser reassigns every server and group owned by the user to
// newOwnerID, then deletes the user, using the given queries (a transaction in
// production). Templates also carry owner_id but have no owner-gated behavior,
// so they are intentionally left to ON DELETE SET NULL.
func (s *Service) reassignAndDeleteUser(ctx context.Context, q *db.Queries, id, newOwnerID string) *common.ServiceError {
	newOwner := &newOwnerID
	ownedServers, err := q.ListServersByOwnerForAero(ctx, &id)
	if err != nil {
		s.log.Error("deleteUser error", "error", err)
		return common.Err("Failed to delete user", "DELETE_ERROR")
	}
	for _, srv := range ownedServers {
		if err := q.SetServerOwner(ctx, db.SetServerOwnerParams{ID: srv.ID, OwnerID: newOwner}); err != nil {
			s.log.Error("deleteUser error", "error", err)
			return common.Err("Failed to delete user", "DELETE_ERROR")
		}
	}
	ownedGroups, err := q.ListServerGroupsByOwnerForAero(ctx, &id)
	if err != nil {
		s.log.Error("deleteUser error", "error", err)
		return common.Err("Failed to delete user", "DELETE_ERROR")
	}
	for _, g := range ownedGroups {
		if err := q.SetServerGroupOwner(ctx, db.SetServerGroupOwnerParams{ID: g.ID, OwnerID: newOwner}); err != nil {
			s.log.Error("deleteUser error", "error", err)
			return common.Err("Failed to delete user", "DELETE_ERROR")
		}
	}
	if _, err := q.DeleteUser(ctx, id); err != nil {
		s.log.Error("deleteUser error", "error", err)
		return common.Err("Failed to delete user", "DELETE_ERROR")
	}
	return nil
}

// ChangePassword ports changePassword.
func (s *Service) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) *common.ServiceError {
	if v := common.ValidatePassword(newPassword); !v.Valid {
		return common.Err(v.Error, "WEAK_PASSWORD")
	}

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return common.Err("User not found", "NOT_FOUND")
		}
		s.log.Error("changePassword error", "error", err)
		return common.Err("Failed to update password", "UPDATE_ERROR")
	}

	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)) != nil {
		return common.Err("Current password is incorrect", "INVALID_PASSWORD")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), s.cfg.Security.BcryptRounds)
	if err != nil {
		s.log.Error("changePassword error", "error", err)
		return common.Err("Failed to update password", "UPDATE_ERROR")
	}
	if err := s.q.UpdateUserPasswordHash(ctx, db.UpdateUserPasswordHashParams{ID: userID, PasswordHash: string(hash)}); err != nil {
		s.log.Error("changePassword error", "error", err)
		return common.Err("Failed to update password", "UPDATE_ERROR")
	}
	s.InvalidateUserAuth(ctx, userID)
	return nil
}
