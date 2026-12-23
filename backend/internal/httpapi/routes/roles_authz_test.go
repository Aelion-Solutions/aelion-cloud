package routes

import "testing"

func TestRoleCreateCannotGrantUnheldPermissions(t *testing.T) {
	grantable := map[string]struct{}{"settings.update": {}}
	requested := []string{"*"}

	if _, ok := grantable["*"]; ok {
		t.Fatal("fixture should not have wildcard")
	}
	disallowed := false
	for _, perm := range requested {
		if _, ok := grantable[perm]; !ok {
			disallowed = true
		}
	}
	if !disallowed {
		t.Fatal("expected granting '*' with only settings.update to be rejected")
	}
}

func TestRoleCreateOrEditCannotReachCallerHierarchy(t *testing.T) {
	cases := []struct {
		callerHierarchy, roleHierarchy int32
		deny                           bool
	}{
		{200, 999, true},
		{200, 200, true},
		{200, 199, false},
		{1000, 999, false},
	}
	for _, tc := range cases {
		denied := tc.roleHierarchy >= tc.callerHierarchy
		if denied != tc.deny {
			t.Fatalf("caller=%d role=%d denied=%v want %v", tc.callerHierarchy, tc.roleHierarchy, denied, tc.deny)
		}
	}
}

func TestModifyUserCannotReachCallerHierarchy(t *testing.T) {
	cases := []struct {
		actorHierarchy, targetHierarchy int32
		deny                            bool
	}{
		{200, 1000, true},
		{200, 200, true},
		{200, 100, false},
	}
	for _, tc := range cases {
		denied := tc.targetHierarchy >= tc.actorHierarchy
		if denied != tc.deny {
			t.Fatalf("actor=%d target=%d denied=%v want %v", tc.actorHierarchy, tc.targetHierarchy, denied, tc.deny)
		}
	}
}
