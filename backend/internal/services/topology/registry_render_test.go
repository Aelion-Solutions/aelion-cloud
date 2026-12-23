package topology

import (
	"strings"
	"testing"
)

func TestRenderVelocityServersFragment(t *testing.T) {
	fragment, err := RenderVelocityServersFragment([]RegistryEntry{
		{Name: "hub", Address: "127.0.0.1:25566", Role: "lobby"},
		{Name: "game-1", Address: "127.0.0.1:25567", Role: "backend"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fragment, `hub = "`) || !strings.Contains(fragment, "127.0.0.1:25566") {
		t.Fatalf("missing hub entry: %s", fragment)
	}
	if !strings.Contains(fragment, "game-1 = ") || !strings.Contains(fragment, "127.0.0.1:25567") {
		t.Fatalf("missing game entry: %s", fragment)
	}
	if !strings.Contains(fragment, "try = ") || !strings.Contains(fragment, "hub") {
		t.Fatalf("expected try to include hub: %s", fragment)
	}
}

func TestRenderVelocityServersFragment_Empty(t *testing.T) {
	fragment, err := RenderVelocityServersFragment(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fragment, "try = []") {
		t.Fatalf("expected empty try list: %s", fragment)
	}
}

func TestMergeVelocityRegistry(t *testing.T) {
	existing := strings.Join([]string{
		`bind = "0.0.0.0:25577"`,
		`online-mode = true`,
		``,
		`[servers]`,
		`old = "1.2.3.4:1"`,
		`try = ["old"]`,
		``,
		`[forced-hosts]`,
		``,
	}, "\n")
	merged, err := MergeVelocityRegistry(existing, []RegistryEntry{
		{Name: "hub", Address: "10.0.0.5:25566", Role: "lobby"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(merged, `bind = "0.0.0.0:25577"`) {
		t.Fatalf("lost bind: %s", merged)
	}
	if strings.Contains(merged, `old = "1.2.3.4:1"`) {
		t.Fatalf("old server not replaced: %s", merged)
	}
	if !strings.Contains(merged, `hub = `) || !strings.Contains(merged, "10.0.0.5:25566") {
		t.Fatalf("missing hub: %s", merged)
	}
	if !strings.Contains(merged, `[forced-hosts]`) {
		t.Fatalf("lost forced-hosts table: %s", merged)
	}
}

func TestMergeVelocityRegistry_ForcedHostsInline(t *testing.T) {
	existing := "bind = \"0.0.0.0:25577\"\nforced-hosts = {}\n\n[servers]\ntry = []\n"
	merged, err := MergeVelocityRegistry(existing, []RegistryEntry{
		{Name: "hub", Address: "127.0.0.1:25566", Role: "lobby"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(merged, "[forced-hosts]") {
		t.Fatalf("expected [forced-hosts] table, got:\n%s", merged)
	}
	if strings.Contains(merged, "forced-hosts = {}") {
		t.Fatalf("inline forced-hosts should be replaced:\n%s", merged)
	}
}

func TestMergeVelocityRegistry_ForcedHostsInlinePreservesFollowingRootKeys(t *testing.T) {
	// Mid-root empty map among other root keys (common Velocity layout).
	existing := strings.Join([]string{
		`forwarding-secret-file = "forwarding.secret"`,
		`forced-hosts = {}`,
		`force-key-authentication = true`,
		``,
		`[servers]`,
		`try = []`,
	}, "\n")
	merged, err := MergeVelocityRegistry(existing, []RegistryEntry{
		{Name: "hub", Address: "127.0.0.1:25566", Role: "lobby"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(merged, "[forced-hosts]") {
		t.Fatalf("expected [forced-hosts] table, got:\n%s", merged)
	}
	if strings.Contains(merged, "forced-hosts = {}") {
		t.Fatalf("inline forced-hosts should be stripped:\n%s", merged)
	}
	// force-key-authentication must remain a root key, not under [forced-hosts].
	fhIdx := strings.Index(merged, "[forced-hosts]")
	authIdx := strings.Index(merged, "force-key-authentication = true")
	if authIdx < 0 {
		t.Fatalf("lost force-key-authentication:\n%s", merged)
	}
	if fhIdx >= 0 && authIdx > fhIdx {
		// Only fail if auth sits inside the forced-hosts table (before next [table]).
		rest := merged[fhIdx:]
		nextTable := strings.Index(rest[len("[forced-hosts]"):], "\n[")
		end := len(rest)
		if nextTable >= 0 {
			end = len("[forced-hosts]") + nextTable
		}
		if strings.Contains(rest[:end], "force-key-authentication = true") {
			t.Fatalf("force-key-authentication nested under [forced-hosts]:\n%s", merged)
		}
	}
}

func TestMergeBungeeRegistry(t *testing.T) {
	existing := strings.Join([]string{
		"ip_forward: true",
		"online_mode: true",
		"servers: {}",
		"listeners:",
		"  - host: 0.0.0.0:25578",
		"    priorities:",
		"      - lobby",
	}, "\n")
	merged, err := MergeBungeeRegistry(existing, []RegistryEntry{
		{Name: "hub", Address: "127.0.0.1:25566", Role: "lobby"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(merged, "hub:") {
		t.Fatalf("missing hub server block: %s", merged)
	}
	if !strings.Contains(merged, "127.0.0.1:25566") {
		t.Fatalf("missing hub address: %s", merged)
	}
	if !strings.Contains(merged, "- hub") {
		t.Fatalf("missing hub in priorities: %s", merged)
	}
	if strings.Contains(merged, "servers: {}") {
		t.Fatalf("servers: {} should be replaced: %s", merged)
	}
}

func TestMergeBungeeRegistry_EmptyClearsServers(t *testing.T) {
	existing := strings.Join([]string{
		"ip_forward: true",
		"servers:",
		"  hub:",
		"    address: 127.0.0.1:25566",
		"listeners:",
		"  - host: 0.0.0.0:25578",
		"    priorities:",
		"      - hub",
	}, "\n")
	merged, err := MergeBungeeRegistry(existing, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(merged, "hub:") {
		t.Fatalf("expected hub removed: %s", merged)
	}
}

func TestSanitizeProxyName(t *testing.T) {
	cases := map[string]string{
		"hub":         "hub",
		"Lobby 1":     "Lobby_1",
		"Survival #2": "Survival__2",
		"":            "",
	}
	for in, want := range cases {
		if got := sanitizeProxyName(in); got != want {
			t.Errorf("sanitizeProxyName(%q) = %q, want %q", in, got, want)
		}
	}
}
