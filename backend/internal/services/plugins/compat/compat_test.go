package compat

import (
	"strings"
	"testing"
)

func TestParseVersionParts(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []int
	}{
		{name: "standard semver", raw: "1.21.4", want: []int{1, 21, 4}},
		{name: "leading v and spaces", raw: "  V1.20.6  ", want: []int{1, 20, 6}},
		{name: "strips build suffix", raw: "1.21.1-build.42", want: []int{1, 21, 1}},
		{name: "strips snapshot suffix", raw: "1.21_snapshot1", want: []int{1, 21}},
		{name: "strips rc pre beta alpha", raw: "3.3.0-RC2", want: []int{3, 3, 0}},
		{name: "zero component preserved", raw: "1.0.0", want: []int{1, 0, 0}},
		{name: "empty returns zero", raw: "", want: []int{0}},
		{name: "non-numeric returns zero", raw: "latest", want: []int{0}},
		{name: "velocity style", raw: "3.4.0-SNAPSHOT", want: []int{3, 4, 0}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseVersionParts(tc.raw)
			if len(got) != len(tc.want) {
				t.Fatalf("ParseVersionParts(%q) = %v, want %v", tc.raw, got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("ParseVersionParts(%q)[%d] = %d, want %d", tc.raw, i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestIsComparableVersion(t *testing.T) {
	tests := []struct {
		version string
		want    bool
	}{
		{"1.21.4", true},
		{"3.3.0-SNAPSHOT", true},
		{"", false},
		{"   ", false},
		{"latest", false},
		{"STABLE", false},
		{"snapshot", false},
		{"Recommended", false},
		{"abc", false},
	}

	for _, tc := range tests {
		if got := IsComparableVersion(tc.version); got != tc.want {
			t.Errorf("IsComparableVersion(%q) = %v, want %v", tc.version, got, tc.want)
		}
	}
}

func TestCompareVersionsAndRange(t *testing.T) {
	cmpTests := []struct {
		a, b string
		want int
	}{
		{"1.20", "1.20.0", 0},
		{"1.20.4", "1.21.0", -1},
		{"1.21.4", "1.21.1", 1},
		{"v1.21.1-beta1", "1.21.1", 0},
		{"2.0", "1.99.99", 1},
		{"1.19", "1.19.4", -1},
	}
	for _, tc := range cmpTests {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}

	if !VersionInRange("1.21.1", "1.21", "1.21.4") {
		t.Fatal("expected 1.21.1 in [1.21, 1.21.4]")
	}
	if !VersionInRange("1.21", "1.21.0", "1.21.4") {
		t.Fatal("expected lower boundary inclusive")
	}
	if !VersionInRange("1.21.4", "1.21.0", "1.21.4") {
		t.Fatal("expected upper boundary inclusive")
	}
	if VersionInRange("1.20.6", "1.21.0", "1.21.4") {
		t.Fatal("expected 1.20.6 below range")
	}
	if VersionInRange("1.21.5", "1.21.0", "1.21.4") {
		t.Fatal("expected 1.21.5 above range")
	}
}

func TestNormalizeSoftwareAndAliases(t *testing.T) {
	if got := NormalizeSoftware("  Bungee_Cord "); got != "bungeecord" {
		t.Fatalf("NormalizeSoftware = %q, want bungeecord", got)
	}

	tests := []struct {
		in   string
		want []string
	}{
		{"paper", []string{"paper", "purpur"}},
		{"Spigot", []string{"spigot", "craftbukkit", "paper"}},
		{"purpur", []string{"purpur", "paper"}},
		{"Velocity", []string{"velocity"}},
		{"bungee_cord", []string{"bungeecord", "waterfall"}},
		{"waterfall", []string{"bungeecord", "waterfall"}},
		{"folia", []string{"folia"}},
		{"   ", nil},
	}

	for _, tc := range tests {
		got := SoftwareAliases(tc.in)
		if len(got) != len(tc.want) {
			t.Fatalf("SoftwareAliases(%q) = %v, want %v", tc.in, got, tc.want)
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("SoftwareAliases(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
}

func TestParseCompatMatrix(t *testing.T) {
	validYAML := `
product: " aero "
schemaVersion: 1
backends:
  - artifact: " aero-paper-1_21 "
    software: [" paper ", "purpur"]
    mcMin: " 1.21 "
    mcMax: " 1.21.4 "
proxies:
  - artifact: " aero-velocity "
    software: ["velocity"]
    apiMin: " 3.3.0 "
  - artifact: "aero-bungee"
    software: ["bungeecord"]
`
	matrix, err := ParseCompatMatrix(validYAML, "aero")
	if err != nil {
		t.Fatalf("ParseCompatMatrix valid YAML failed: %v", err)
	}
	if matrix.Product != "aero" || matrix.SchemaVersion != 1 {
		t.Fatalf("unexpected header: %+v", matrix)
	}
	if len(matrix.Backends) != 1 || matrix.Backends[0].Artifact != "aero-paper-1_21" || matrix.Backends[0].McMin != "1.21" || matrix.Backends[0].McMax != "1.21.4" {
		t.Fatalf("unexpected backends: %+v", matrix.Backends)
	}
	if len(matrix.Proxies) != 2 || matrix.Proxies[0].APIMin != "3.3.0" || matrix.Proxies[1].APIMin != "" {
		t.Fatalf("unexpected proxies: %+v", matrix.Proxies)
	}

	// Float schemaVersion (1.0) should also parse.
	floatSchemaYAML := `
product: signs
schemaVersion: 1.0
backends: []
proxies: []
`
	if m, err := ParseCompatMatrix(floatSchemaYAML, "signs"); err != nil || m.SchemaVersion != 1 {
		t.Fatalf("float schemaVersion failed: m=%+v err=%v", m, err)
	}

	invalidCases := []struct {
		name    string
		raw     string
		product string
		wantSub string
	}{
		{"malformed yaml", ":\n\tbad: [", "aero", "Invalid compat YAML"},
		{"non-object root", "- item1\n- item2", "aero", "must be a YAML object"},
		{"missing product", "schemaVersion: 1\nbackends: []\nproxies: []", "aero", "requires product"},
		{"blank product", "product: \"  \"\nschemaVersion: 1\nbackends: []\nproxies: []", "aero", "requires product"},
		{"product mismatch", "product: signs\nschemaVersion: 1\nbackends: []\nproxies: []", "aero", "product mismatch"},
		{"unsupported schemaVersion", "product: aero\nschemaVersion: 2\nbackends: []\nproxies: []", "aero", "Unsupported compat schemaVersion"},
		{"missing backends", "product: aero\nschemaVersion: 1\nproxies: []", "aero", "requires backends array"},
		{"missing proxies", "product: aero\nschemaVersion: 1\nbackends: []", "aero", "requires proxies array"},
		{"backend not object", "product: aero\nschemaVersion: 1\nbackends: [\"x\"]\nproxies: []", "aero", "backends[0] must be an object"},
		{"backend missing artifact", "product: aero\nschemaVersion: 1\nbackends:\n  - software: [paper]\n    mcMin: '1.21'\n    mcMax: '1.21'\nproxies: []", "aero", "backends[0].artifact"},
		{"backend empty software", "product: aero\nschemaVersion: 1\nbackends:\n  - artifact: a\n    software: []\n    mcMin: '1.21'\n    mcMax: '1.21'\nproxies: []", "aero", "backends[0].software"},
		{"backend bad software element", "product: aero\nschemaVersion: 1\nbackends:\n  - artifact: a\n    software: [123]\n    mcMin: '1.21'\n    mcMax: '1.21'\nproxies: []", "aero", "backends[0].software"},
		{"backend missing mcMin/mcMax", "product: aero\nschemaVersion: 1\nbackends:\n  - artifact: a\n    software: [paper]\n    mcMin: '1.21'\nproxies: []", "aero", "requires mcMin and mcMax"},
		{"proxy not object", "product: aero\nschemaVersion: 1\nbackends: []\nproxies: [123]", "aero", "proxies[0] must be an object"},
		{"proxy missing artifact", "product: aero\nschemaVersion: 1\nbackends: []\nproxies:\n  - software: [velocity]", "aero", "proxies[0].artifact"},
		{"proxy invalid software", "product: aero\nschemaVersion: 1\nbackends: []\nproxies:\n  - artifact: v\n    software: ['']", "aero", "proxies[0].software"},
		{"proxy blank apiMin", "product: aero\nschemaVersion: 1\nbackends: []\nproxies:\n  - artifact: v\n    software: [velocity]\n    apiMin: '   '", "aero", "proxies[0].apiMin"},
		{"proxy non-string apiMin", "product: aero\nschemaVersion: 1\nbackends: []\nproxies:\n  - artifact: v\n    software: [velocity]\n    apiMin: 33", "aero", "proxies[0].apiMin"},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseCompatMatrix(tc.raw, tc.product)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestResolveAeroArtifact(t *testing.T) {
	matrix := CompatMatrix{
		Product:       "aero",
		SchemaVersion: 1,
		Backends: []CompatBackendRow{
			{Artifact: "aero-paper-1_20", Software: []string{"paper"}, McMin: "1.20", McMax: "1.20.6"},
			{Artifact: "aero-paper-1_21", Software: []string{"paper"}, McMin: "1.21", McMax: "1.21.4"},
			{Artifact: "aero-overlap-a", Software: []string{"folia"}, McMin: "1.21", McMax: "1.21.4"},
			{Artifact: "aero-overlap-b", Software: []string{"folia"}, McMin: "1.21.1", McMax: "1.21.5"},
		},
		Proxies: []CompatProxyRow{
			{Artifact: "aero-velocity-34", Software: []string{"velocity"}, APIMin: "3.4.0"},
			{Artifact: "aero-velocity-33", Software: []string{"velocity"}, APIMin: "3.3.0"},
		},
	}

	t.Run("unknown empty software", func(t *testing.T) {
		_, fail := ResolveAeroArtifact("   ", "1.21.1", matrix)
		if fail == nil || fail.Code != "COMPAT_SOFTWARE_UNKNOWN" {
			t.Fatalf("got fail=%+v, want COMPAT_SOFTWARE_UNKNOWN", fail)
		}
	})

	t.Run("proxy matched by apiMin fallback", func(t *testing.T) {
		res, fail := ResolveAeroArtifact("velocity", "3.3.0-SNAPSHOT", matrix)
		if fail != nil {
			t.Fatalf("unexpected fail: %+v", fail)
		}
		if res.Artifact != "aero-velocity-33" || res.AssetPrefix != "aero-velocity-33-" || res.Kind != "proxy" {
			t.Fatalf("unexpected resolution: %+v", res)
		}
	})

	t.Run("proxy floating version picks first matching row", func(t *testing.T) {
		res, fail := ResolveAeroArtifact("velocity", "latest", matrix)
		if fail != nil || res.Artifact != "aero-velocity-34" {
			t.Fatalf("res=%+v fail=%+v", res, fail)
		}
	})

	t.Run("proxy version too low", func(t *testing.T) {
		_, fail := ResolveAeroArtifact("velocity", "3.2.0", matrix)
		if fail == nil || fail.Code != "COMPAT_PROXY_VERSION" {
			t.Fatalf("got fail=%+v, want COMPAT_PROXY_VERSION", fail)
		}
	})

	t.Run("proxy no matching software", func(t *testing.T) {
		_, fail := ResolveAeroArtifact("bungeecord", "1.21", matrix)
		if fail == nil || fail.Code != "COMPAT_NO_PROXY" {
			t.Fatalf("got fail=%+v, want COMPAT_NO_PROXY", fail)
		}
	})

	t.Run("backend match via purpur alias", func(t *testing.T) {
		res, fail := ResolveAeroArtifact("purpur", "1.21.4", matrix)
		if fail != nil {
			t.Fatalf("unexpected fail: %+v", fail)
		}
		if res.Artifact != "aero-paper-1_21" || res.AssetPrefix != "aero-paper-1_21-" || res.Kind != "backend" {
			t.Fatalf("unexpected resolution: %+v", res)
		}
	})

	t.Run("backend no software match", func(t *testing.T) {
		_, fail := ResolveAeroArtifact("fabric", "1.21.4", matrix)
		if fail == nil || fail.Code != "COMPAT_NO_BACKEND" {
			t.Fatalf("got fail=%+v, want COMPAT_NO_BACKEND", fail)
		}
	})

	t.Run("backend missing version", func(t *testing.T) {
		_, fail := ResolveAeroArtifact("paper", "  ", matrix)
		if fail == nil || fail.Code != "COMPAT_VERSION_REQUIRED" {
			t.Fatalf("got fail=%+v, want COMPAT_VERSION_REQUIRED", fail)
		}
	})

	t.Run("backend out of band", func(t *testing.T) {
		_, fail := ResolveAeroArtifact("paper", "1.19.4", matrix)
		if fail == nil || fail.Code != "COMPAT_NO_BAND" {
			t.Fatalf("got fail=%+v, want COMPAT_NO_BAND", fail)
		}
	})

	t.Run("backend ambiguous bands", func(t *testing.T) {
		_, fail := ResolveAeroArtifact("folia", "1.21.2", matrix)
		if fail == nil || fail.Code != "COMPAT_AMBIGUOUS" {
			t.Fatalf("got fail=%+v, want COMPAT_AMBIGUOUS", fail)
		}
	})
}

func TestResolveSignsArtifact(t *testing.T) {
	matrix := CompatMatrix{
		Product:       "signs",
		SchemaVersion: 1,
		Backends: []CompatBackendRow{
			{Artifact: "signs-paper-1_21", Software: []string{"paper"}, McMin: "1.21", McMax: "1.21.4"},
			{Artifact: "signs-overlap-1", Software: []string{"folia"}, McMin: "1.21", McMax: "1.21.4"},
			{Artifact: "signs-overlap-2", Software: []string{"folia"}, McMin: "1.21", McMax: "1.21.4"},
		},
	}

	if _, fail := ResolveSignsArtifact("velocity", "3.3.0", matrix); fail == nil || fail.Code != "COMPAT_SIGNS_PROXY" {
		t.Fatalf("velocity fail=%+v, want COMPAT_SIGNS_PROXY", fail)
	}
	if _, fail := ResolveSignsArtifact("waterfall", "1.21", matrix); fail == nil || fail.Code != "COMPAT_SIGNS_PROXY" {
		t.Fatalf("waterfall fail=%+v, want COMPAT_SIGNS_PROXY", fail)
	}
	if _, fail := ResolveSignsArtifact("fabric", "1.21.1", matrix); fail == nil || fail.Code != "COMPAT_NO_BACKEND" {
		t.Fatalf("fabric fail=%+v, want COMPAT_NO_BACKEND", fail)
	}
	if _, fail := ResolveSignsArtifact("paper", "", matrix); fail == nil || fail.Code != "COMPAT_VERSION_REQUIRED" {
		t.Fatalf("empty version fail=%+v, want COMPAT_VERSION_REQUIRED", fail)
	}
	if _, fail := ResolveSignsArtifact("paper", "1.19.4", matrix); fail == nil || fail.Code != "COMPAT_NO_BAND" {
		t.Fatalf("out of range fail=%+v, want COMPAT_NO_BAND", fail)
	}
	if _, fail := ResolveSignsArtifact("folia", "1.21.2", matrix); fail == nil || fail.Code != "COMPAT_AMBIGUOUS" {
		t.Fatalf("ambiguous fail=%+v, want COMPAT_AMBIGUOUS", fail)
	}
	res, fail := ResolveSignsArtifact("spigot", "1.21.1", matrix)
	if fail != nil || res.Artifact != "signs-paper-1_21" || res.AssetPrefix != "signs-paper-1_21-" || res.Kind != "backend" {
		t.Fatalf("spigot resolution=%+v fail=%+v", res, fail)
	}
}
