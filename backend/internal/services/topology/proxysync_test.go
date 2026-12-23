package topology

import "testing"

func TestBuildProxyBackendList(t *testing.T) {
	gid := "grp-lobby"
	children := []Relation{
		{
			RegistryName: "lobby-1", ChildName: "Lobby 1", Address: "10.0.0.1:25566",
			Role: "lobby", ChildStatus: "running", ChildGroupID: &gid,
			ChildPlayerDistribution: "round_robin", ChildMaxPlayers: 20, ChildCurrentPlayers: 3,
		},
		{RegistryName: "", ChildName: "Survival #2!", Address: "10.0.0.2:25567", Role: "backend", ChildStatus: "starting"},
		{RegistryName: "creative", ChildName: "Creative", Address: "10.0.0.3:25568", Role: "try", ChildStatus: "stopped"},
		{RegistryName: "", ChildName: "Crashed Server", Address: "10.0.0.4:25569", Role: "lobby", ChildStatus: "crashed"},
	}

	backends, activeCount := buildProxyBackendList(children)

	if len(backends) != 4 {
		t.Fatalf("expected 4 backends, got %d", len(backends))
	}
	if activeCount != 2 {
		t.Fatalf("expected activeCount 2 (RUNNING + STARTING), got %d", activeCount)
	}

	// Active children keep their configured role.
	if backends[0].Name != "lobby-1" || backends[0].Address != "10.0.0.1:25566" {
		t.Errorf("unexpected active backend[0]: %+v", backends[0])
	}
	if backends[0].GetGroupId() != "grp-lobby" {
		t.Errorf("expected group id, got %q", backends[0].GetGroupId())
	}
	if backends[0].GetPlayerDistribution() != "round_robin" {
		t.Errorf("expected round_robin, got %q", backends[0].GetPlayerDistribution())
	}
	if !backends[0].GetJoinable() {
		t.Errorf("running under-capacity lobby should be joinable")
	}

	// Missing registry name falls back to the sanitized child name.
	if backends[1].Name != "Survival_2" {
		t.Errorf("expected sanitized fallback name, got %q", backends[1].Name)
	}

	// Inactive children are demoted to "backend" regardless of their
	// configured role, but stay listed (matches TS: role = active ? c.role : 'backend').
	for _, idx := range []int{2, 3} {
		if backends[idx].Address == "" {
			t.Errorf("inactive backend[%d] should still be listed with an address", idx)
		}
	}
}

func TestBuildProxyBackendList_Empty(t *testing.T) {
	backends, activeCount := buildProxyBackendList(nil)
	if len(backends) != 0 || activeCount != 0 {
		t.Fatalf("expected empty result for no children, got backends=%d activeCount=%d", len(backends), activeCount)
	}
}

func TestIsChildBackendActive(t *testing.T) {
	cases := map[string]bool{
		"running":  true,
		"starting": true,
		"stopped":  false,
		"crashed":  false,
		"error":    false,
		"stopping": false,
	}
	for status, want := range cases {
		if got := isChildBackendActive(status); got != want {
			t.Errorf("isChildBackendActive(%q) = %v, want %v", status, got, want)
		}
	}
}
