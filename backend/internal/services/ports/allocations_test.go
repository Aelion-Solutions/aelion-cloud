// Ports backend/services/ports/allocations.ts's findAvailablePortInTx
// selection loop.
package ports

import "testing"

func TestFindAvailablePort_PicksFirstFree(t *testing.T) {
	used := map[int32]struct{}{25565: {}, 25566: {}}
	port, ok := FindAvailablePort(25565, 25575, used)
	if !ok {
		t.Fatal("expected a port to be found")
	}
	if port != 25567 {
		t.Errorf("port = %d, want 25567", port)
	}
}

func TestFindAvailablePort_NoneAvailable(t *testing.T) {
	used := map[int32]struct{}{25565: {}, 25566: {}, 25567: {}}
	_, ok := FindAvailablePort(25565, 25567, used)
	if ok {
		t.Fatal("expected no available port in a fully-used range")
	}
}

func TestFindAvailablePort_EmptyUsedSet(t *testing.T) {
	port, ok := FindAvailablePort(25565, 25575, map[int32]struct{}{})
	if !ok || port != 25565 {
		t.Errorf("FindAvailablePort = (%d, %v), want (25565, true)", port, ok)
	}
}

func TestFindAvailablePort_ExtraUsedIsAlsoExcluded(t *testing.T) {
	used := map[int32]struct{}{25565: {}}
	port, ok := FindAvailablePort(25565, 25575, used, 25566, 25567)
	if !ok {
		t.Fatal("expected a port to be found")
	}
	if port != 25568 {
		t.Errorf("port = %d, want 25568 (25565-25567 all excluded)", port)
	}
}

func TestFindAvailablePort_ExtraUsedDoesNotMutateOriginalMap(t *testing.T) {
	used := map[int32]struct{}{25565: {}}
	_, _ = FindAvailablePort(25565, 25575, used, 25566)
	if _, taken := used[25566]; taken {
		t.Error("FindAvailablePort must not mutate the caller's used-ports map")
	}
}

func TestFindAvailablePort_SingleSlotRange(t *testing.T) {
	port, ok := FindAvailablePort(25565, 25565, map[int32]struct{}{})
	if !ok || port != 25565 {
		t.Errorf("FindAvailablePort = (%d, %v), want (25565, true)", port, ok)
	}
	_, ok = FindAvailablePort(25565, 25565, map[int32]struct{}{25565: {}})
	if ok {
		t.Error("expected no port available when the single slot is used")
	}
}
