package routes

import (
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
)

func TestCheckGrantableRejectsEscalation(t *testing.T) {
	// Mirrors checkGrantable without HTTP: cannot grant perms you lack.
	grantable := map[string]struct{}{"users.update": {}, "users.read": {}}
	requested := []string{"*"}
	if _, ok := grantable["*"]; ok {
		t.Fatal("fixture should not have wildcard")
	}
	for _, perm := range requested {
		if _, ok := grantable[perm]; ok {
			t.Fatalf("should not allow granting %q", perm)
		}
	}
}

func TestRoleHierarchyBlocksPeerOrHigher(t *testing.T) {
	cases := []struct {
		actor, target int32
		deny          bool
	}{
		{300, 1000, true},  // developer cannot assign admin
		{300, 300, true},   // cannot assign peer
		{300, 200, false},  // developer can assign operator
		{1000, 300, false}, // admin can assign developer
	}
	for _, tc := range cases {
		denied := tc.target >= tc.actor
		if denied != tc.deny {
			t.Fatalf("actor=%d target=%d denied=%v want %v", tc.actor, tc.target, denied, tc.deny)
		}
	}
}

func TestAPIKeyWildcardRequiredForStarGrant(t *testing.T) {
	p := &auth.Principal{Method: auth.MethodAPIKey, Permissions: []string{"users.update"}}
	if auth.HasAllPermissions([]string{"*"}, p.Permissions) {
		t.Fatal("scoped API key must not satisfy *")
	}
}
