package softwareversions

import (
	"sort"
	"testing"
)

func TestCompareMinecraftVersionsNewestFirst(t *testing.T) {
	t.Parallel()

	versions := []string{"1.0.10", "3.4.0", "1.21.4", "1.7.10"}
	sort.Slice(versions, func(i, j int) bool {
		return CompareMinecraftVersions(versions[i], versions[j]) < 0
	})

	if versions[0] != "3.4.0" {
		t.Fatalf("newest first: got %q want 3.4.0, order=%v", versions[0], versions)
	}
	if versions[len(versions)-1] != "1.0.10" {
		t.Fatalf("oldest last: got %q want 1.0.10, order=%v", versions[len(versions)-1], versions)
	}
}
