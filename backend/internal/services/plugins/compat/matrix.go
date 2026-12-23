package compat

import "strings"

// CompatBackendRow ports CompatBackendRow.
type CompatBackendRow struct {
	Artifact string   `yaml:"artifact"`
	Software []string `yaml:"software"`
	McMin    string   `yaml:"mcMin"`
	McMax    string   `yaml:"mcMax"`
}

// CompatProxyRow ports CompatProxyRow.
type CompatProxyRow struct {
	Artifact string   `yaml:"artifact"`
	Software []string `yaml:"software"`
	APIMin   string   `yaml:"apiMin,omitempty"`
}

// CompatMatrix ports CompatMatrix.
type CompatMatrix struct {
	Product       string             `yaml:"product"`
	SchemaVersion int                `yaml:"schemaVersion"`
	Backends      []CompatBackendRow `yaml:"backends"`
	Proxies       []CompatProxyRow   `yaml:"proxies"`
}

// CompatResolution ports CompatResolution.
type CompatResolution struct {
	Artifact    string
	AssetPrefix string
	Kind        string
}

type resolveFail struct {
	Code    string
	Message string
}

func softwareMatches(rowSoftware, aliases []string) bool {
	row := map[string]struct{}{}
	for _, s := range rowSoftware {
		row[NormalizeSoftware(s)] = struct{}{}
	}
	for _, a := range aliases {
		if _, ok := row[NormalizeSoftware(a)]; ok {
			return true
		}
	}
	return false
}

// ResolveAeroArtifact ports resolveAeroArtifact.
func ResolveAeroArtifact(software, version string, matrix CompatMatrix) (CompatResolution, *resolveFail) {
	aliases := SoftwareAliases(software)
	if len(aliases) == 0 {
		return CompatResolution{}, &resolveFail{Code: "COMPAT_SOFTWARE_UNKNOWN", Message: "Unsupported software: " + software}
	}
	isProxy := containsAlias(aliases, "velocity") || containsAlias(aliases, "bungeecord") || containsAlias(aliases, "waterfall")
	if isProxy {
		var matches []CompatProxyRow
		for _, row := range matrix.Proxies {
			if softwareMatches(row.Software, aliases) {
				matches = append(matches, row)
			}
		}
		if len(matches) == 0 {
			return CompatResolution{}, &resolveFail{Code: "COMPAT_NO_PROXY", Message: "No Aero proxy artifact for software=" + software}
		}
		comparable := IsComparableVersion(version)
		row := matches[0]
		for _, r := range matches {
			if r.APIMin == "" || !comparable || CompareVersions(version, r.APIMin) >= 0 {
				row = r
				break
			}
		}
		if row.APIMin != "" && comparable && CompareVersions(version, row.APIMin) < 0 {
			return CompatResolution{}, &resolveFail{Code: "COMPAT_PROXY_VERSION", Message: "Aero " + row.Artifact + " requires proxy API >= " + row.APIMin}
		}
		return CompatResolution{Artifact: row.Artifact, AssetPrefix: row.Artifact + "-", Kind: "proxy"}, nil
	}
	var backendMatches []CompatBackendRow
	for _, row := range matrix.Backends {
		if softwareMatches(row.Software, aliases) {
			backendMatches = append(backendMatches, row)
		}
	}
	if len(backendMatches) == 0 {
		return CompatResolution{}, &resolveFail{Code: "COMPAT_NO_BACKEND", Message: "No Aero backend artifact for software=" + software}
	}
	if strings.TrimSpace(version) == "" {
		return CompatResolution{}, &resolveFail{Code: "COMPAT_VERSION_REQUIRED", Message: "Server Minecraft version is required to select an Aero backend JAR"}
	}
	var inRange []CompatBackendRow
	for _, row := range backendMatches {
		if VersionInRange(version, row.McMin, row.McMax) {
			inRange = append(inRange, row)
		}
	}
	if len(inRange) == 0 {
		return CompatResolution{}, &resolveFail{Code: "COMPAT_NO_BAND", Message: "No Aero backend band for " + software + " " + version}
	}
	if len(inRange) > 1 {
		return CompatResolution{}, &resolveFail{Code: "COMPAT_AMBIGUOUS", Message: "Ambiguous Aero bands for " + software + " " + version}
	}
	row := inRange[0]
	return CompatResolution{Artifact: row.Artifact, AssetPrefix: row.Artifact + "-", Kind: "backend"}, nil
}

// ResolveSignsArtifact ports resolveSignsArtifact.
func ResolveSignsArtifact(software, version string, matrix CompatMatrix) (CompatResolution, *resolveFail) {
	aliases := SoftwareAliases(software)
	if containsAlias(aliases, "velocity") || containsAlias(aliases, "bungeecord") || containsAlias(aliases, "waterfall") {
		return CompatResolution{}, &resolveFail{Code: "COMPAT_SIGNS_PROXY", Message: "Aelion Signs is not installed on proxy software"}
	}
	var backendMatches []CompatBackendRow
	for _, row := range matrix.Backends {
		if softwareMatches(row.Software, aliases) {
			backendMatches = append(backendMatches, row)
		}
	}
	if len(backendMatches) == 0 {
		return CompatResolution{}, &resolveFail{Code: "COMPAT_NO_BACKEND", Message: "No Signs artifact for software=" + software}
	}
	if strings.TrimSpace(version) == "" {
		return CompatResolution{}, &resolveFail{Code: "COMPAT_VERSION_REQUIRED", Message: "Server Minecraft version is required to select a Signs JAR"}
	}
	var inRange []CompatBackendRow
	for _, row := range backendMatches {
		if VersionInRange(version, row.McMin, row.McMax) {
			inRange = append(inRange, row)
		}
	}
	if len(inRange) != 1 {
		code := "COMPAT_NO_BAND"
		msg := "No Signs band for " + software + " " + version
		if len(inRange) > 1 {
			code = "COMPAT_AMBIGUOUS"
			msg = "Ambiguous Signs bands for " + software + " " + version
		}
		return CompatResolution{}, &resolveFail{Code: code, Message: msg}
	}
	row := inRange[0]
	return CompatResolution{Artifact: row.Artifact, AssetPrefix: row.Artifact + "-", Kind: "backend"}, nil
}

func containsAlias(aliases []string, target string) bool {
	for _, a := range aliases {
		if NormalizeSoftware(a) == NormalizeSoftware(target) {
			return true
		}
	}
	return false
}
