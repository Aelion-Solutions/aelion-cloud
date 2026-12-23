// Ports shared/src/domain/software-resources.ts's resolution/override rules.
package servers

import (
	"testing"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

func TestStartingResourcesForSoftware_Builtins(t *testing.T) {
	cases := []struct {
		software types.ServerSoftware
		want     StartingResources
	}{
		{types.ServerSoftware_SERVER_SOFTWARE_PAPER, javaStarting},
		{types.ServerSoftware_SERVER_SOFTWARE_VELOCITY, proxyStarting},
		{types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD, proxyStarting},
		{types.ServerSoftware_SERVER_SOFTWARE_FORGE, moddedStarting},
		{types.ServerSoftware_SERVER_SOFTWARE_FABRIC, moddedStarting},
	}
	for _, c := range cases {
		got := StartingResourcesForSoftware(c.software, nil)
		if got != c.want {
			t.Errorf("StartingResourcesForSoftware(%v) = %+v, want %+v", c.software, got, c.want)
		}
	}
}

func TestResolveSoftwareStartingResourcesMap_ValidOverrideApplied(t *testing.T) {
	overrides := SoftwareStartingResourcesMap{
		"paper": {Memory: 4096, Disk: 20480, Cores: 4},
	}
	resolved := ResolveSoftwareStartingResourcesMap(overrides)
	if resolved["paper"] != (StartingResources{Memory: 4096, Disk: 20480, Cores: 4}) {
		t.Errorf("resolved[paper] = %+v, want override applied", resolved["paper"])
	}
	// Untouched keys keep builtins.
	if resolved["velocity"] != proxyStarting {
		t.Errorf("resolved[velocity] = %+v, want untouched builtin %+v", resolved["velocity"], proxyStarting)
	}
}

func TestResolveSoftwareStartingResourcesMap_InvalidOverrideIgnored(t *testing.T) {
	overrides := SoftwareStartingResourcesMap{
		"paper": {Memory: 100, Disk: 20480, Cores: 4}, // memory below the 512 floor
	}
	resolved := ResolveSoftwareStartingResourcesMap(overrides)
	if resolved["paper"] != javaStarting {
		t.Errorf("resolved[paper] = %+v, want builtin kept for invalid override", resolved["paper"])
	}
}

func TestResolveSoftwareStartingResourcesMap_NormalizesValidOverride(t *testing.T) {
	overrides := SoftwareStartingResourcesMap{
		"paper": {Memory: 600, Disk: 300, Cores: 1.9},
	}
	resolved := ResolveSoftwareStartingResourcesMap(overrides)
	got := resolved["paper"]
	if got.Memory != 600 || got.Disk != 300 || got.Cores != 1 {
		t.Errorf("normalizeStarting result = %+v, want memory/disk unchanged and cores floored to 1", got)
	}
}

func TestParseStartingResourcesOverrides_SkipsMalformedEntries(t *testing.T) {
	raw := map[string]any{
		"paper":   map[string]any{"memory": 4096.0, "disk": 20480.0, "cores": 4.0},
		"forge":   map[string]any{"memory": "not-a-number", "disk": 20480.0, "cores": 4.0},
		"bogus":   "not-an-object",
		"vanilla": map[string]any{"memory": 2048.0},
	}
	overrides := ParseStartingResourcesOverrides(raw)
	if len(overrides) != 1 {
		t.Fatalf("overrides = %v, want exactly the well-formed 'paper' entry", overrides)
	}
	if _, ok := overrides["paper"]; !ok {
		t.Errorf("expected 'paper' override to be parsed")
	}
}
