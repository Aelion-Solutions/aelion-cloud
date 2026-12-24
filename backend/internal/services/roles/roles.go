// Package roles ports backend/services/role.ts and permission.ts:
// cached role lookups, system role seeding, role CRUD, user assignment and
// the permission catalog.
package roles

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ErrNotFound is returned when a role does not exist.
var ErrNotFound = errors.New("Role not found")

const cacheTTL = 5 * time.Minute

// Role mirrors the TS RoleData REST shape.
type Role struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	Description *string  `json:"description"`
	Color       string   `json:"color"`
	Permissions []string `json:"permissions"`
	Hierarchy   int32    `json:"hierarchy"`
	IsSystem    bool     `json:"isSystem"`
	IsDefault   bool     `json:"isDefault"`
	UserCount   int64    `json:"userCount"`
}

// CreateInput mirrors CreateRoleInput.
type CreateInput struct {
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	Description string   `json:"description"`
	Color       string   `json:"color"`
	Permissions []string `json:"permissions"`
	Hierarchy   *int32   `json:"hierarchy"`
	IsDefault   bool     `json:"isDefault"`
}

// UpdateInput mirrors UpdateRoleInput.
type UpdateInput struct {
	Name        *string  `json:"name"`
	Description *string  `json:"description"`
	Color       *string  `json:"color"`
	Permissions []string `json:"permissions"`
	Hierarchy   *int32   `json:"hierarchy"`
	IsDefault   *bool    `json:"isDefault"`
}

// FieldNames lists the provided fields (ports Object.keys(input) for audit).
func (in UpdateInput) FieldNames() []string {
	out := []string{}
	if in.Name != nil {
		out = append(out, "name")
	}
	if in.Description != nil {
		out = append(out, "description")
	}
	if in.Color != nil {
		out = append(out, "color")
	}
	if in.Permissions != nil {
		out = append(out, "permissions")
	}
	if in.Hierarchy != nil {
		out = append(out, "hierarchy")
	}
	if in.IsDefault != nil {
		out = append(out, "isDefault")
	}
	return out
}

// Service provides cached role data.
type Service struct {
	q   *db.Queries
	log *slog.Logger

	mu       sync.Mutex
	bySlug   map[string]Role
	byID     map[string]Role
	ordered  []string // slugs in hierarchy-desc order
	loadedAt time.Time
	valid    bool
}

func NewService(st *store.Store) *Service {
	return &Service{q: st.Queries, log: applog.With("roles")}
}

// NewStaticService returns a pre-cached in-memory role service for unit tests.
func NewStaticService(seed ...Role) *Service {
	bySlug := make(map[string]Role, len(seed))
	byID := make(map[string]Role, len(seed))
	ordered := make([]string, 0, len(seed))
	for _, r := range seed {
		bySlug[r.Slug] = r
		if r.ID != "" {
			byID[r.ID] = r
		}
		ordered = append(ordered, r.Slug)
	}
	return &Service{
		log:      applog.With("roles"),
		bySlug:   bySlug,
		byID:     byID,
		ordered:  ordered,
		loadedAt: time.Now(),
		valid:    true,
	}
}

type seedRole struct {
	Name        string
	Slug        string
	Description string
	Color       string
	Permissions []string
	Hierarchy   int32
	IsSystem    bool
	IsDefault   bool
}

// defaultRoles ports DEFAULT_ROLES from services/role.ts exactly.
var defaultRoles = []seedRole{
	{
		Name: "Administrator", Slug: "admin",
		Description: "Full system access. Cannot be modified or deleted.",
		Color:       "#ef4444",
		Permissions: []string{"*"},
		Hierarchy:   1000, IsSystem: true, IsDefault: false,
	},
	{
		Name: "Developer", Slug: "developer",
		Description: "Extended access for server and template management.",
		Color:       "#f97316",
		Permissions: []string{
			"servers.read", "servers.create", "servers.update", "servers.delete", "servers.execute",
			"server_groups.read", "server_groups.create", "server_groups.update",
			"tags.read", "tags.create", "tags.update", "tags.delete",
			"nodes.read", "nodes.create",
			"templates.read", "templates.create", "templates.update",
			"jobs.read",
			"api_keys.read", "api_keys.create", "api_keys.delete",
			"users.read",
		},
		Hierarchy: 300, IsSystem: true, IsDefault: false,
	},
	{
		Name: "Operator", Slug: "operator",
		Description: "Standard access for server operations.",
		Color:       "#eab308",
		Permissions: []string{
			"servers.read", "servers.update", "servers.execute",
			"server_groups.read",
			"tags.read", "tags.update",
			"nodes.read",
			"templates.read",
			"jobs.read",
			"api_keys.read", "api_keys.create", "api_keys.delete",
		},
		Hierarchy: 200, IsSystem: true, IsDefault: false,
	},
	{
		Name: "Viewer", Slug: "viewer",
		Description: "Read-only access to view resources.",
		Color:       "#22c55e",
		Permissions: []string{
			"servers.read",
			"server_groups.read",
			"tags.read",
			"nodes.read",
			"api_keys.read", "api_keys.create", "api_keys.delete",
		},
		Hierarchy: 100, IsSystem: true, IsDefault: true,
	},
}

// Initialize seeds the default system roles (idempotent) and refreshes system
// role defaults except for admin, mirroring initializeRoles.
func (s *Service) Initialize(ctx context.Context) error {
	for _, rd := range defaultRoles {
		existing, err := s.q.GetRoleBySlug(ctx, rd.Slug)
		if errors.Is(err, pgx.ErrNoRows) {
			desc := rd.Description
			_, err := s.q.CreateRole(ctx, db.CreateRoleParams{
				ID:          store.NewID(),
				Name:        rd.Name,
				Slug:        rd.Slug,
				Description: &desc,
				Color:       rd.Color,
				Permissions: common.StringsToJSON(rd.Permissions),
				Hierarchy:   rd.Hierarchy,
				IsSystem:    rd.IsSystem,
				IsDefault:   rd.IsDefault,
			})
			if err != nil {
				return fmt.Errorf("create default role %s: %w", rd.Slug, err)
			}
			s.log.Info("Created default role: " + rd.Name)
			continue
		}
		if err != nil {
			return err
		}
		if existing.IsSystem && existing.Slug != "admin" {
			desc := rd.Description
			if err := s.q.UpdateSystemRoleDefaults(ctx, db.UpdateSystemRoleDefaultsParams{
				ID:          existing.ID,
				Name:        rd.Name,
				Description: &desc,
				Color:       rd.Color,
				Permissions: common.StringsToJSON(rd.Permissions),
				Hierarchy:   rd.Hierarchy,
				IsDefault:   rd.IsDefault,
			}); err != nil {
				return err
			}
			s.log.Info("Updated system role defaults: " + rd.Name)
		}
	}
	s.Invalidate()
	s.log.Info("Roles initialized")
	return nil
}

// Invalidate clears the role cache (call after any role modification).
func (s *Service) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.valid = false
	s.bySlug = nil
	s.byID = nil
	s.ordered = nil
}

func (s *Service) refreshLocked(ctx context.Context) error {
	rows, err := s.q.ListRoles(ctx)
	if err != nil {
		return err
	}
	counts, err := s.q.CountUsersByRole(ctx)
	if err != nil {
		return err
	}
	countByRole := make(map[string]int64, len(counts))
	for _, c := range counts {
		if c.RoleID != nil {
			countByRole[*c.RoleID] = c.UserCount
		}
	}
	s.bySlug = make(map[string]Role, len(rows))
	s.byID = make(map[string]Role, len(rows))
	s.ordered = make([]string, 0, len(rows))
	for _, r := range rows {
		role := Role{
			ID:          r.ID,
			Name:        r.Name,
			Slug:        r.Slug,
			Description: r.Description,
			Color:       r.Color,
			Permissions: common.StringsFromJSON(r.Permissions),
			Hierarchy:   r.Hierarchy,
			IsSystem:    r.IsSystem,
			IsDefault:   r.IsDefault,
			UserCount:   countByRole[r.ID],
		}
		s.bySlug[role.Slug] = role
		s.byID[role.ID] = role
		s.ordered = append(s.ordered, role.Slug)
	}
	sort.Slice(s.ordered, func(i, j int) bool {
		return s.bySlug[s.ordered[i]].Hierarchy > s.bySlug[s.ordered[j]].Hierarchy
	})
	s.valid = true
	s.loadedAt = time.Now()
	return nil
}

func (s *Service) ensureFresh(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.valid && time.Since(s.loadedAt) <= cacheTTL {
		return nil
	}
	return s.refreshLocked(ctx)
}

// All returns roles sorted by hierarchy descending.
func (s *Service) All(ctx context.Context) ([]Role, error) {
	if err := s.ensureFresh(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Role, 0, len(s.ordered))
	for _, slug := range s.ordered {
		out = append(out, s.bySlug[slug])
	}
	return out, nil
}

// BySlug returns nil when the role does not exist.
func (s *Service) BySlug(ctx context.Context, slug string) (*Role, error) {
	if err := s.ensureFresh(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if role, ok := s.bySlug[slug]; ok {
		return &role, nil
	}
	return nil, nil
}

// ByID returns nil when the role does not exist.
func (s *Service) ByID(ctx context.Context, id string) (*Role, error) {
	if err := s.ensureFresh(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if role, ok := s.byID[id]; ok {
		return &role, nil
	}
	return nil, nil
}

// Default returns the default role (or nil).
func (s *Service) Default(ctx context.Context) (*Role, error) {
	if err := s.ensureFresh(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, role := range s.bySlug {
		if role.IsDefault {
			r := role
			return &r, nil
		}
	}
	return nil, nil
}

// PermissionsBySlug returns the role's permission list ([] when missing).
func (s *Service) PermissionsBySlug(ctx context.Context, slug string) ([]string, error) {
	role, err := s.BySlug(ctx, slug)
	if err != nil || role == nil {
		return []string{}, err
	}
	return role.Permissions, nil
}

// PermissionsByID returns the role's permission list ([] when missing).
func (s *Service) PermissionsByID(ctx context.Context, id string) ([]string, error) {
	role, err := s.ByID(ctx, id)
	if err != nil || role == nil {
		return []string{}, err
	}
	return role.Permissions, nil
}

// EffectivePermissions ports getEffectivePermissions: role permissions
// (looked up by slug first, then by id) merged with user permissions.
func (s *Service) EffectivePermissions(ctx context.Context, roleSlugOrID string, userPermissions []string) ([]string, error) {
	role, err := s.BySlug(ctx, roleSlugOrID)
	if err != nil {
		return nil, err
	}
	if role == nil {
		role, err = s.ByID(ctx, roleSlugOrID)
		if err != nil {
			return nil, err
		}
	}
	rolePerms := []string{}
	if role != nil {
		rolePerms = role.Permissions
	}
	out := make([]string, 0, len(rolePerms)+len(userPermissions))
	seen := map[string]struct{}{}
	for _, list := range [][]string{rolePerms, userPermissions} {
		for _, p := range list {
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out, nil
}

// HasPermission ports userHasPermission from backend/rpc/panel-service.ts:
// a fresh (not JWT-cached) DB lookup of the user's role + permissions,
// checking the exact permission, the '*' wildcard, or the permission's
// resource wildcard (`servers.console` matches `servers.*`).
func (s *Service) HasPermission(ctx context.Context, userID, permission string) (bool, error) {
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
	userPermissions := common.StringsFromJSON(row.Permissions)
	effective, err := s.EffectivePermissions(ctx, roleSlug, userPermissions)
	if err != nil {
		return false, err
	}
	resource := permission
	if idx := strings.IndexByte(permission, '.'); idx >= 0 {
		resource = permission[:idx]
	}
	for _, p := range effective {
		if p == "*" || p == permission || p == resource+".*" {
			return true, nil
		}
	}
	return false, nil
}

var slugCleanup = regexp.MustCompile(`[^a-z0-9-]`)

var reservedSlugs = map[string]bool{"admin": true, "developer": true, "operator": true, "viewer": true}

const DefaultHierarchy int32 = 50

// Create ports createRole (errors keep the TS messages).
func (s *Service) Create(ctx context.Context, input CreateInput) (*Role, error) {
	slug := input.Slug
	if slug == "" {
		slug = slugCleanup.ReplaceAllString(strings.ReplaceAll(strings.ToLower(input.Name), " ", "-"), "")
	}
	if reservedSlugs[slug] {
		return nil, fmt.Errorf("Role slug '%s' is reserved for system roles", slug)
	}
	if _, err := s.q.GetRoleBySlug(ctx, slug); err == nil {
		return nil, fmt.Errorf("Role with slug '%s' already exists", slug)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if input.IsDefault {
		if err := s.q.UnsetDefaultRoles(ctx); err != nil {
			return nil, err
		}
	}
	var desc *string
	if input.Description != "" {
		desc = &input.Description
	}
	color := input.Color
	if color == "" {
		color = "#6b7280"
	}
	hierarchy := DefaultHierarchy
	if input.Hierarchy != nil {
		hierarchy = *input.Hierarchy
	}
	row, err := s.q.CreateRole(ctx, db.CreateRoleParams{
		ID:          store.NewID(),
		Name:        input.Name,
		Slug:        slug,
		Description: desc,
		Color:       color,
		Permissions: common.StringsToJSON(input.Permissions),
		Hierarchy:   hierarchy,
		IsSystem:    false,
		IsDefault:   input.IsDefault,
	})
	if err != nil {
		return nil, err
	}
	s.Invalidate()
	s.log.Info(fmt.Sprintf("Created new role: %s (%s)", row.Name, row.Slug))
	return s.roleFromRow(ctx, row)
}

// Update ports updateRole. Admin role only allows description/color changes.
func (s *Service) Update(ctx context.Context, id string, input UpdateInput) (*Role, error) {
	existing, err := s.q.GetRoleByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if existing.Slug == "admin" {
		input = UpdateInput{Description: input.Description, Color: input.Color}
	}
	if input.IsDefault != nil && *input.IsDefault {
		if err := s.q.UnsetOtherDefaultRoles(ctx, id); err != nil {
			return nil, err
		}
	}
	var perms []byte
	if input.Permissions != nil {
		perms = common.StringsToJSON(input.Permissions)
	}
	row, err := s.q.UpdateRole(ctx, db.UpdateRoleParams{
		ID:          id,
		Name:        input.Name,
		Description: input.Description,
		Color:       input.Color,
		Permissions: perms,
		Hierarchy:   input.Hierarchy,
		IsDefault:   input.IsDefault,
	})
	if err != nil {
		return nil, err
	}
	s.Invalidate()
	s.log.Info(fmt.Sprintf("Updated role: %s (%s)", row.Name, row.Slug))
	return s.roleFromRow(ctx, row)
}

// Delete ports deleteRole.
func (s *Service) Delete(ctx context.Context, id string) error {
	existing, err := s.q.GetRoleByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if existing.IsSystem {
		return errors.New("system roles cannot be deleted")
	}
	count, err := s.q.CountUsersWithRoleID(ctx, &id)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("cannot delete role with %d assigned users; reassign users first", count)
	}
	if _, err := s.q.DeleteRole(ctx, id); err != nil {
		return err
	}
	s.Invalidate()
	s.log.Info(fmt.Sprintf("Deleted role: %s (%s)", existing.Name, existing.Slug))
	return nil
}

// RoleUser is the /roles/:id/users item shape.
type RoleUser struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	CreatedAt string `json:"createdAt"`
}

// Users ports getRoleUsers.
func (s *Service) Users(ctx context.Context, roleID string) ([]RoleUser, error) {
	if _, err := s.q.GetRoleByID(ctx, roleID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	rows, err := s.q.ListUsersByRoleID(ctx, &roleID)
	if err != nil {
		return nil, err
	}
	out := make([]RoleUser, 0, len(rows))
	for _, u := range rows {
		out = append(out, RoleUser{ID: u.ID, Username: u.Username, Email: u.Email, CreatedAt: common.ISO(u.CreatedAt)})
	}
	return out, nil
}

// AssignUsers ports assignUsersToRole; returns count + role name.
func (s *Service) AssignUsers(ctx context.Context, roleID string, userIDs []string) (int64, string, error) {
	role, err := s.q.GetRoleByID(ctx, roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	count, err := s.q.AssignUsersToRole(ctx, db.AssignUsersToRoleParams{RoleID: &roleID, Column2: userIDs})
	if err != nil {
		return 0, "", err
	}
	s.Invalidate()
	return count, role.Name, nil
}

// RemoveUsers ports removeUsersFromRole (moves users to the default role).
func (s *Service) RemoveUsers(ctx context.Context, roleID string, userIDs []string) (int64, string, error) {
	role, err := s.q.GetRoleByID(ctx, roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	defaultRole, err := s.Default(ctx)
	if err != nil {
		return 0, "", err
	}
	var newRoleID *string
	if defaultRole != nil {
		newRoleID = &defaultRole.ID
	}
	count, err := s.q.RemoveUsersFromRole(ctx, db.RemoveUsersFromRoleParams{
		NewRoleID: newRoleID,
		UserIds:   userIDs,
		RoleID:    &roleID,
	})
	if err != nil {
		return 0, "", err
	}
	s.Invalidate()
	return count, role.Name, nil
}

func (s *Service) roleFromRow(ctx context.Context, row db.Role) (*Role, error) {
	count, err := s.q.CountUsersWithRoleID(ctx, &row.ID)
	if err != nil {
		return nil, err
	}
	return &Role{
		ID:          row.ID,
		Name:        row.Name,
		Slug:        row.Slug,
		Description: row.Description,
		Color:       row.Color,
		Permissions: common.StringsFromJSON(row.Permissions),
		Hierarchy:   row.Hierarchy,
		IsSystem:    row.IsSystem,
		IsDefault:   row.IsDefault,
		UserCount:   count,
	}, nil
}
