package servers

import (
	"testing"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

func TestMeetsLevel_groupAccess(t *testing.T) {
	if !MeetsLevel(AccessOwner, AccessOperator) {
		t.Fatal("owner should meet operator")
	}
	if MeetsLevel(AccessViewer, AccessOperator) {
		t.Fatal("viewer should not meet operator")
	}
}

func TestParseAccessLevel_wireAndDb(t *testing.T) {
	if ParseAccessLevel("operator") != AccessOperator {
		t.Fatal("wire operator")
	}
	if ParseAccessLevel("OPERATOR") != AccessOperator {
		t.Fatal("db OPERATOR")
	}
	if ParseAccessLevel("bogus") == AccessOwner {
		t.Fatal("unknown should not map to owner")
	}
}

func TestAccessLevelOrdering(t *testing.T) {
	levels := []types.ServerAccessLevel{AccessViewer, AccessOperator, AccessOwner}
	for i := 0; i < len(levels)-1; i++ {
		if !MeetsLevel(levels[i+1], levels[i]) {
			t.Fatalf("higher level should meet lower: %v vs %v", levels[i+1], levels[i])
		}
	}
}
