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
	{Slug: "system", Name: "System", Description: "System observability and metrics", Icon: "Activity", SortOrder: 85},
}

func buildPermissionDefs(specs [][4]string) []permissionDef {
	out := make([]permissionDef, 0, len(specs))
	orderByCategory := make(map[string]int32)
	for _, s := range specs {
		resource, action, label, desc := s[0], s[1], s[2], s[3]
		key := resource + "." + action
		if resource == "jobs" && action == "read_all" {
			key = "jobs.read.all"
		}
		if resource == "system" && action == "metrics_read" {
			key = "system.metrics.read"
		}
		orderByCategory[resource] += 10
		out = append(out, permissionDef{
			Key:         key,
			Resource:    resource,
			Action:      action,
			Label:       label,
			Description: desc,
			Category:    resource,
			SortOrder:   orderByCategory[resource],
		})
	}
	return out
}

func appendCRUDSpecs(dst [][4]string, resource, plural, viewDesc, createDesc, editDesc, deleteDesc string) [][4]string {
	return append(dst,
		[4]string{resource, "read", "View " + plural, viewDesc},
		[4]string{resource, "create", "Create " + plural, createDesc},
		[4]string{resource, "update", "Edit " + plural, editDesc},
		[4]string{resource, "delete", "Delete " + plural, deleteDesc},
	)
}

func initPermissionDefs() []permissionDef {
	var specs [][4]string
	specs = appendCRUDSpecs(specs, "servers", "Servers", "View server list and details", "Create new servers", "Modify server settings", "Remove servers")
	specs = append(specs,
		[4]string{"servers", "execute", "Control Servers", "Start, stop, restart servers"},
		[4]string{"servers", "console", "Access Console", "View and send console commands"},
		[4]string{"servers", "files", "Manage Files", "Access server file manager"},
	)
	specs = appendCRUDSpecs(specs, "server_groups", "Groups", "View game server groups", "Create new groups", "Modify group settings", "Remove groups")
	specs = appendCRUDSpecs(specs, "tags", "Tags", "View organization tags", "Create organization tags", "Modify tags and assignments", "Remove organization tags")
	specs = appendCRUDSpecs(specs, "nodes", "Nodes", "View node list and status", "Register new nodes", "Modify node settings", "Remove nodes")
	specs = appendCRUDSpecs(specs, "templates", "Templates", "View template list", "Create new templates", "Modify templates", "Remove templates")
	specs = appendCRUDSpecs(specs, "users", "Users", "View user list", "Create new users", "Modify user settings", "Remove users")
	specs = append(specs,
		[4]string{"users", "roles", "Manage Roles", "Create, edit, and assign roles"},
		[4]string{"api_keys", "read", "View Own Keys", "View own personal API keys"},
		[4]string{"api_keys", "create", "Create Own Keys", "Generate own personal API keys"},
		[4]string{"api_keys", "delete", "Revoke Own Keys", "Delete own personal API keys"},
		[4]string{"api_keys", "manage_all", "Manage All Keys (Admin)", "View and manage ALL users' API keys"},
		[4]string{"jobs", "read", "View Own Jobs", "View background jobs and progress for accessible actions"},
		[4]string{"jobs", "read_all", "View All Jobs", "View background jobs created by all users"},
		[4]string{"jobs", "create", "Create Jobs", "Create background jobs directly through the jobs API"},
		[4]string{"jobs", "delete", "Manage Jobs", "Cancel, recover, and clear background jobs"},
		[4]string{"logs", "read", "View Logs", "Access system logs"},
		[4]string{"logs", "audit", "View Audit Trail", "View security audit logs"},
		[4]string{"logs", "export", "Export Logs", "Download and export logs"},
		[4]string{"settings", "read", "View Settings", "View system settings"},
		[4]string{"settings", "update", "Edit Settings", "Modify system settings"},
		[4]string{"settings", "branding", "Manage Branding", "Customize appearance"},
		[4]string{"settings", "backup", "Backup & Restore", "Create and restore backups"},
		[4]string{"system", "metrics_read", "Read System Metrics", "Access Prometheus and system observability metrics"},
	)
	return buildPermissionDefs(specs)
}

// permissionDefs ports PERMISSIONS from permission.ts exactly.
var permissionDefs = initPermissionDefs()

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
