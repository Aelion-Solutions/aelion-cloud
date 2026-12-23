package roles

import (
	"context"
	"fmt"
	"sync"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type permissionDef struct {
	Key         string
	Resource    string
	Action      string
	Label       string
	Description string
	Category    string
	SortOrder   int32
}

type permissionCategoryDef struct {
	Slug        string
	Name        string
	Description string
	Icon        string
	SortOrder   int32
}

// CatalogPermission is a permission entry inside a category.
type CatalogPermission struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// Category mirrors PermissionCategoryWithPermissions.
type Category struct {
	Slug        string              `json:"slug"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Icon        string              `json:"icon"`
	SortOrder   int32               `json:"sortOrder"`
	Permissions []CatalogPermission `json:"permissions"`
}

// ResourcePermissions is the legacy /roles/permissions format.
type ResourcePermissions struct {
	Resource    string   `json:"resource"`
	Actions     []string `json:"actions"`
	Description string   `json:"description"`
}

// permissionCategories ports PERMISSION_CATEGORIES from permission.ts exactly.
var permissionCategories = []permissionCategoryDef{
	{Slug: "servers", Name: "Servers", Description: "Manage Minecraft servers", Icon: "Server", SortOrder: 10},
	{Slug: "server_groups", Name: "Game Server Groups", Description: "Manage ephemeral game server groups and scaling", Icon: "Layers", SortOrder: 20},
	{Slug: "tags", Name: "Tags", Description: "Organize servers and groups with labels", Icon: "Tags", SortOrder: 25},
	{Slug: "nodes", Name: "Nodes", Description: "Manage daemon nodes", Icon: "Network", SortOrder: 30},
	{Slug: "templates", Name: "Templates", Description: "Manage server templates", Icon: "FileText", SortOrder: 40},
	{Slug: "users", Name: "Users", Description: "Manage user accounts", Icon: "Users", SortOrder: 50},
	{Slug: "api_keys", Name: "API Keys", Description: "Personal API key management", Icon: "Key", SortOrder: 60},
	{Slug: "jobs", Name: "Jobs", Description: "Track and manage background jobs", Icon: "Boxes", SortOrder: 65},
	{Slug: "logs", Name: "Logs & Audits", Description: "View system logs and audit trails", Icon: "ScrollText", SortOrder: 70},
	{Slug: "settings", Name: "Settings", Description: "System settings and configuration", Icon: "Settings", SortOrder: 80},
}

// permissionDefs ports PERMISSIONS from permission.ts exactly.
var permissionDefs = []permissionDef{
	// Servers
	{Key: "servers.read", Resource: "servers", Action: "read", Label: "View Servers", Description: "View server list and details", Category: "servers", SortOrder: 10},
	{Key: "servers.create", Resource: "servers", Action: "create", Label: "Create Servers", Description: "Create new servers", Category: "servers", SortOrder: 20},
	{Key: "servers.update", Resource: "servers", Action: "update", Label: "Edit Servers", Description: "Modify server settings", Category: "servers", SortOrder: 30},
	{Key: "servers.delete", Resource: "servers", Action: "delete", Label: "Delete Servers", Description: "Remove servers", Category: "servers", SortOrder: 40},
	{Key: "servers.execute", Resource: "servers", Action: "execute", Label: "Control Servers", Description: "Start, stop, restart servers", Category: "servers", SortOrder: 50},
	{Key: "servers.console", Resource: "servers", Action: "console", Label: "Access Console", Description: "View and send console commands", Category: "servers", SortOrder: 60},
	{Key: "servers.files", Resource: "servers", Action: "files", Label: "Manage Files", Description: "Access server file manager", Category: "servers", SortOrder: 70},

	// Server Groups
	{Key: "server_groups.read", Resource: "server_groups", Action: "read", Label: "View Groups", Description: "View game server groups", Category: "server_groups", SortOrder: 10},
	{Key: "server_groups.create", Resource: "server_groups", Action: "create", Label: "Create Groups", Description: "Create new groups", Category: "server_groups", SortOrder: 20},
	{Key: "server_groups.update", Resource: "server_groups", Action: "update", Label: "Edit Groups", Description: "Modify group settings", Category: "server_groups", SortOrder: 30},
	{Key: "server_groups.delete", Resource: "server_groups", Action: "delete", Label: "Delete Groups", Description: "Remove groups", Category: "server_groups", SortOrder: 40},

	// Tags
	{Key: "tags.read", Resource: "tags", Action: "read", Label: "View Tags", Description: "View organization tags", Category: "tags", SortOrder: 10},
	{Key: "tags.create", Resource: "tags", Action: "create", Label: "Create Tags", Description: "Create organization tags", Category: "tags", SortOrder: 20},
	{Key: "tags.update", Resource: "tags", Action: "update", Label: "Edit Tags", Description: "Modify tags and assignments", Category: "tags", SortOrder: 30},
	{Key: "tags.delete", Resource: "tags", Action: "delete", Label: "Delete Tags", Description: "Remove organization tags", Category: "tags", SortOrder: 40},

	// Nodes
	{Key: "nodes.read", Resource: "nodes", Action: "read", Label: "View Nodes", Description: "View node list and status", Category: "nodes", SortOrder: 10},
	{Key: "nodes.create", Resource: "nodes", Action: "create", Label: "Create Nodes", Description: "Register new nodes", Category: "nodes", SortOrder: 20},
	{Key: "nodes.update", Resource: "nodes", Action: "update", Label: "Edit Nodes", Description: "Modify node settings", Category: "nodes", SortOrder: 30},
	{Key: "nodes.delete", Resource: "nodes", Action: "delete", Label: "Delete Nodes", Description: "Remove nodes", Category: "nodes", SortOrder: 40},

	// Templates
	{Key: "templates.read", Resource: "templates", Action: "read", Label: "View Templates", Description: "View template list", Category: "templates", SortOrder: 10},
	{Key: "templates.create", Resource: "templates", Action: "create", Label: "Create Templates", Description: "Create new templates", Category: "templates", SortOrder: 20},
	{Key: "templates.update", Resource: "templates", Action: "update", Label: "Edit Templates", Description: "Modify templates", Category: "templates", SortOrder: 30},
	{Key: "templates.delete", Resource: "templates", Action: "delete", Label: "Delete Templates", Description: "Remove templates", Category: "templates", SortOrder: 40},

	// Users
	{Key: "users.read", Resource: "users", Action: "read", Label: "View Users", Description: "View user list", Category: "users", SortOrder: 10},
	{Key: "users.create", Resource: "users", Action: "create", Label: "Create Users", Description: "Create new users", Category: "users", SortOrder: 20},
	{Key: "users.update", Resource: "users", Action: "update", Label: "Edit Users", Description: "Modify user settings", Category: "users", SortOrder: 30},
	{Key: "users.delete", Resource: "users", Action: "delete", Label: "Delete Users", Description: "Remove users", Category: "users", SortOrder: 40},
	{Key: "users.roles", Resource: "users", Action: "roles", Label: "Manage Roles", Description: "Create, edit, and assign roles", Category: "users", SortOrder: 50},

	// API Keys
	{Key: "api_keys.read", Resource: "api_keys", Action: "read", Label: "View Own Keys", Description: "View own personal API keys", Category: "api_keys", SortOrder: 10},
	{Key: "api_keys.create", Resource: "api_keys", Action: "create", Label: "Create Own Keys", Description: "Generate own personal API keys", Category: "api_keys", SortOrder: 20},
	{Key: "api_keys.delete", Resource: "api_keys", Action: "delete", Label: "Revoke Own Keys", Description: "Delete own personal API keys", Category: "api_keys", SortOrder: 30},
	{Key: "api_keys.manage_all", Resource: "api_keys", Action: "manage_all", Label: "Manage All Keys (Admin)", Description: "View and manage ALL users' API keys", Category: "api_keys", SortOrder: 40},

	// Jobs
	{Key: "jobs.read", Resource: "jobs", Action: "read", Label: "View Own Jobs", Description: "View background jobs and progress for accessible actions", Category: "jobs", SortOrder: 10},
	{Key: "jobs.read.all", Resource: "jobs", Action: "read_all", Label: "View All Jobs", Description: "View background jobs created by all users", Category: "jobs", SortOrder: 20},
	{Key: "jobs.create", Resource: "jobs", Action: "create", Label: "Create Jobs", Description: "Create background jobs directly through the jobs API", Category: "jobs", SortOrder: 30},
	{Key: "jobs.delete", Resource: "jobs", Action: "delete", Label: "Manage Jobs", Description: "Cancel, recover, and clear background jobs", Category: "jobs", SortOrder: 40},

	// Logs
	{Key: "logs.read", Resource: "logs", Action: "read", Label: "View Logs", Description: "Access system logs", Category: "logs", SortOrder: 10},
	{Key: "logs.audit", Resource: "logs", Action: "audit", Label: "View Audit Trail", Description: "View security audit logs", Category: "logs", SortOrder: 20},
	{Key: "logs.export", Resource: "logs", Action: "export", Label: "Export Logs", Description: "Download and export logs", Category: "logs", SortOrder: 30},

	// Settings
	{Key: "settings.read", Resource: "settings", Action: "read", Label: "View Settings", Description: "View system settings", Category: "settings", SortOrder: 10},
	{Key: "settings.update", Resource: "settings", Action: "update", Label: "Edit Settings", Description: "Modify system settings", Category: "settings", SortOrder: 20},
	{Key: "settings.branding", Resource: "settings", Action: "branding", Label: "Manage Branding", Description: "Customize appearance", Category: "settings", SortOrder: 30},
	{Key: "settings.backup", Resource: "settings", Action: "backup", Label: "Backup & Restore", Description: "Create and restore backups", Category: "settings", SortOrder: 40},
}

var (
	categoriesCacheMu sync.Mutex
	categoriesCache   []Category
)

func invalidatePermissionsCache() {
	categoriesCacheMu.Lock()
	categoriesCache = nil
	categoriesCacheMu.Unlock()
}

// SeedPermissions ports seedPermissions: idempotent upserts plus cleanup of
// obsolete permissions and categories.
func (s *Service) SeedPermissions(ctx context.Context) error {
	s.log.Info("Seeding permission definitions...")
	for _, c := range permissionCategories {
		if err := s.q.UpsertPermissionCategory(ctx, db.UpsertPermissionCategoryParams{
			ID:          store.NewID(),
			Slug:        c.Slug,
			Name:        c.Name,
			Description: c.Description,
			Icon:        c.Icon,
			SortOrder:   c.SortOrder,
		}); err != nil {
			return fmt.Errorf("seed permission category %s: %w", c.Slug, err)
		}
	}
	for _, p := range permissionDefs {
		if err := s.q.UpsertPermission(ctx, db.UpsertPermissionParams{
			ID:          store.NewID(),
			Key:         p.Key,
			Resource:    p.Resource,
			Action:      p.Action,
			Label:       p.Label,
			Description: p.Description,
			Category:    p.Category,
			SortOrder:   p.SortOrder,
		}); err != nil {
			return fmt.Errorf("seed permission %s: %w", p.Key, err)
		}
	}
	validKeys := make([]string, len(permissionDefs))
	for i, p := range permissionDefs {
		validKeys[i] = p.Key
	}
	deleted, err := s.q.DeletePermissionsNotIn(ctx, validKeys)
	if err != nil {
		return err
	}
	if deleted > 0 {
		s.log.Info(fmt.Sprintf("Removed %d obsolete permissions", deleted))
	}
	validSlugs := make([]string, len(permissionCategories))
	for i, c := range permissionCategories {
		validSlugs[i] = c.Slug
	}
	deletedCategories, err := s.q.DeletePermissionCategoriesNotIn(ctx, validSlugs)
	if err != nil {
		return err
	}
	if deletedCategories > 0 {
		s.log.Info(fmt.Sprintf("Removed %d obsolete permission categories", deletedCategories))
	}
	invalidatePermissionsCache()
	s.log.Info("Permission definitions seeded")
	return nil
}

// PermissionCategoriesWithPermissions ports getPermissionCategories (cached).
func (s *Service) PermissionCategoriesWithPermissions(ctx context.Context) ([]Category, error) {
	categoriesCacheMu.Lock()
	if categoriesCache != nil {
		out := categoriesCache
		categoriesCacheMu.Unlock()
		return out, nil
	}
	categoriesCacheMu.Unlock()

	cats, err := s.q.ListPermissionCategories(ctx)
	if err != nil {
		return nil, err
	}
	perms, err := s.q.ListPermissionsBySort(ctx)
	if err != nil {
		return nil, err
	}
	byCategory := map[string][]CatalogPermission{}
	for _, p := range perms {
		byCategory[p.Category] = append(byCategory[p.Category], CatalogPermission{
			Key: p.Key, Label: p.Label, Description: p.Description,
		})
	}
	out := make([]Category, 0, len(cats))
	for _, c := range cats {
		items := byCategory[c.Slug]
		if items == nil {
			items = []CatalogPermission{}
		}
		out = append(out, Category{
			Slug:        c.Slug,
			Name:        c.Name,
			Description: c.Description,
			Icon:        c.Icon,
			SortOrder:   c.SortOrder,
			Permissions: items,
		})
	}
	categoriesCacheMu.Lock()
	categoriesCache = out
	categoriesCacheMu.Unlock()
	return out, nil
}

// AvailablePermissions ports getAvailablePermissions (legacy grouped format).
func (s *Service) AvailablePermissions(ctx context.Context) ([]ResourcePermissions, error) {
	perms, err := s.q.ListPermissionsByCategorySort(ctx)
	if err != nil {
		return nil, err
	}
	cats, err := s.q.ListPermissionCategories(ctx)
	if err != nil {
		return nil, err
	}
	catDescriptions := make(map[string]string, len(cats))
	for _, c := range cats {
		catDescriptions[c.Slug] = c.Description
	}
	order := []string{}
	byResource := map[string][]string{}
	for _, p := range perms {
		if _, ok := byResource[p.Resource]; !ok {
			order = append(order, p.Resource)
		}
		byResource[p.Resource] = append(byResource[p.Resource], p.Action)
	}
	out := make([]ResourcePermissions, 0, len(order))
	for _, resource := range order {
		desc, ok := catDescriptions[resource]
		if !ok {
			desc = resource
		}
		out = append(out, ResourcePermissions{Resource: resource, Actions: byResource[resource], Description: desc})
	}
	return out, nil
}
