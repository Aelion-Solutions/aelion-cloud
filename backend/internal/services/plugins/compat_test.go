package plugins

import (
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins/compat"
)

func TestCompareVersions(t *testing.T) {
	if compat.CompareVersions("1.21.4", "1.20.4") <= 0 {
		t.Fatal("1.21.4 should be greater than 1.20.4")
	}
	if !compat.VersionInRange("1.21", "1.20", "1.21.4") {
		t.Fatal("1.21 should be in 1.20-1.21.4")
	}
}

func TestParseCompatMatrix(t *testing.T) {
	raw := `
product: aelion-aero
schemaVersion: 1
backends:
  - artifact: aero-paper-1_21
    software: [paper]
    mcMin: "1.21"
    mcMax: "1.21.4"
proxies: []
`
	matrix, err := compat.ParseCompatMatrix(raw, "aelion-aero")
	if err != nil {
		t.Fatal(err)
	}
	res, fail := compat.ResolveAeroArtifact("PAPER", "1.21.4", matrix)
	if fail != nil {
		t.Fatalf("resolve failed: %s", fail.Message)
	}
	if res.AssetPrefix != "aero-paper-1_21-" {
		t.Fatalf("unexpected prefix %s", res.AssetPrefix)
	}
}
