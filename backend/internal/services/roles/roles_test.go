package roles

import (
	"context"
	"testing"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

func TestNewStaticServiceLookups(t *testing.T) {
	applog.InitTest()
	svc := NewStaticService(
		Role{ID: "r-admin", Slug: "admin", Name: "Admin", Permissions: []string{"*"}, Hierarchy: 1000},
		Role{ID: "r-viewer", Slug: "viewer", Name: "Viewer", Permissions: []string{"servers.read"}, Hierarchy: 100, IsDefault: true},
	)
	ctx := context.Background()

	all, err := svc.All(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("All = (%v, %v)", all, err)
	}
	bySlug, err := svc.BySlug(ctx, "admin")
	if err != nil || bySlug == nil || bySlug.ID != "r-admin" {
		t.Fatalf("BySlug(admin) = (%v, %v)", bySlug, err)
	}
	byID, err := svc.ByID(ctx, "r-viewer")
	if err != nil || byID == nil || byID.Slug != "viewer" {
		t.Fatalf("ByID(r-viewer) = (%v, %v)", byID, err)
	}
	def, err := svc.Default(ctx)
	if err != nil || def == nil || def.Slug != "viewer" {
		t.Fatalf("Default = (%v, %v)", def, err)
	}
	perms, err := svc.PermissionsBySlug(ctx, "viewer")
	if err != nil || len(perms) != 1 || perms[0] != "servers.read" {
		t.Fatalf("PermissionsBySlug = (%v, %v)", perms, err)
	}
	eff, err := svc.EffectivePermissions(ctx, "r-viewer", []string{"servers.read", "nodes.read"})
	if err != nil || len(eff) != 2 {
		t.Fatalf("EffectivePermissions = (%v, %v)", eff, err)
	}
}
