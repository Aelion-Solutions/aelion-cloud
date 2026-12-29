package plugins

// PackageID identifies a first-party Aelion plugin package.
type PackageID string

const (
	PackageAero      PackageID = "aero"
	PackageLuckPerms PackageID = "aelion-luckperms"
	PackageNPCs      PackageID = "npcs"
	PackageParty     PackageID = "party"
	PackageProxy     PackageID = "proxy"
	PackageSigns     PackageID = "signs"
)

// ArtifactKind is the release artifact kind.
type ArtifactKind string

const (
	ArtifactPaper    ArtifactKind = "paper"
	ArtifactVelocity ArtifactKind = "velocity"
	ArtifactBungee   ArtifactKind = "bungee"
)

// Package describes a catalog entry.
type Package struct {
	ID                PackageID
	DisplayName       string
	Description       string
	Role              string
	Availability      string
	DefaultGithubRepo string
	MinProductVersion string
	SoftwareArtifacts map[string]ArtifactKind
	AssetPrefixes     map[ArtifactKind]string
	Compat            *CompatMeta
	// ModuleOnly packages are loaded by Aero and never go into the plugins folder.
	ModuleOnly bool
}

// CompatMeta describes compat YAML location.
type CompatMeta struct {
	AssetName string
	RepoPath  string
	Product   string
}

var catalog = map[PackageID]Package{
	PackageAero: {
		ID: "aero", DisplayName: "Aelion Aero",
		Description: "Connects Paper/Velocity/Bungee processes to the panel: /ae commands, live proxy registry, and localhost control.",
		Role:        "required", Availability: "available", DefaultGithubRepo: "Aelion-Solutions/aelion-aero",
		MinProductVersion: "0.6.0",
		SoftwareArtifacts: map[string]ArtifactKind{
			"PAPER": "paper", "SPIGOT": "paper", "VELOCITY": "velocity", "BUNGEECORD": "bungee",
		},
		AssetPrefixes: map[ArtifactKind]string{
			ArtifactPaper: "aero-paper-", ArtifactVelocity: "aero-velocity-", ArtifactBungee: "aero-bungee-",
		},
		Compat: &CompatMeta{AssetName: "aero-compat.yml", RepoPath: "compat/aero-compat.yml", Product: "aelion-aero"},
	},
	PackageLuckPerms: {
		ID: "aelion-luckperms", DisplayName: "Aelion LuckPerms",
		Description: "Lets LuckPerms ranks apply to one group or server only. Needs the LuckPerms plugin. Loaded by Aero, so add it to the module lists of servers and proxies.",
		Role:        "optional", Availability: "available", DefaultGithubRepo: "Aelion-Solutions/aelion-aero-modules",
		SoftwareArtifacts: map[string]ArtifactKind{
			"PAPER": "paper", "SPIGOT": "paper", "VELOCITY": "velocity", "BUNGEECORD": "bungee",
		},
		AssetPrefixes: map[ArtifactKind]string{
			ArtifactPaper: "aelion-luckperms-", ArtifactVelocity: "aelion-luckperms-", ArtifactBungee: "aelion-luckperms-",
		},
		ModuleOnly: true,
	},
	PackageNPCs: {
		ID: "npcs", DisplayName: "Aelion NPCs",
		Description: "Panel-managed NPCs that can route players to servers and groups (planned).",
		Role:        "recommended", Availability: "coming_soon", DefaultGithubRepo: "Aelion-Solutions/aelion-aero-modules",
		SoftwareArtifacts: map[string]ArtifactKind{"PAPER": "paper", "SPIGOT": "paper"},
		AssetPrefixes:     map[ArtifactKind]string{ArtifactPaper: "aelion-npcs-"},
	},
	PackageParty: {
		ID: "party", DisplayName: "Aelion Party",
		Description: "Parties for Velocity networks: players invite friends and join games together. Loaded by Aero, so add it to the module list of the proxy.",
		Role:        "optional", Availability: "available", DefaultGithubRepo: "Aelion-Solutions/aelion-aero-modules",
		SoftwareArtifacts: map[string]ArtifactKind{"VELOCITY": "velocity"},
		AssetPrefixes:     map[ArtifactKind]string{ArtifactVelocity: "aelion-party-"},
		ModuleOnly:        true,
	},
	PackageProxy: {
		ID: "proxy", DisplayName: "Aelion Proxy",
		Description: "Server list text, tab list and network maintenance with an allow list. Loaded by Aero, so add it to the module list of the proxy.",
		Role:        "optional", Availability: "available", DefaultGithubRepo: "Aelion-Solutions/aelion-aero-modules",
		SoftwareArtifacts: map[string]ArtifactKind{"VELOCITY": "velocity", "BUNGEECORD": "bungee"},
		AssetPrefixes: map[ArtifactKind]string{
			ArtifactVelocity: "aelion-proxy-", ArtifactBungee: "aelion-proxy-",
		},
		ModuleOnly: true,
	},
	PackageSigns: {
		ID: "signs", DisplayName: "Aelion Signs",
		Description: "Server/group join and status signs via Aero fleet bridge (version bands 1.8–26.x).",
		Role:        "recommended", Availability: "available", DefaultGithubRepo: "Aelion-Solutions/aelion-aero-modules",
		SoftwareArtifacts: map[string]ArtifactKind{"PAPER": "paper", "SPIGOT": "paper"},
		AssetPrefixes:     map[ArtifactKind]string{ArtifactPaper: "aelion-signs-"},
		Compat:            &CompatMeta{AssetName: "signs-compat.yml", RepoPath: "compat/signs-compat.yml", Product: "aelion-signs"},
	},
}

var jarCleanupPrefix = map[PackageID]string{
	PackageAero:      "aero-",
	PackageLuckPerms: "aelion-luckperms-",
	PackageSigns:     "aelion-signs-",
	PackageNPCs:      "aelion-npcs-",
	PackageParty:     "aelion-party-",
	PackageProxy:     "aelion-proxy-",
}

// ListPackages returns all catalog packages.
func ListPackages() []Package {
	out := make([]Package, 0, len(catalog))
	for _, p := range catalog {
		out = append(out, p)
	}
	return out
}

// GetPackage returns a package by id.
func GetPackage(id string) *Package {
	if p, ok := catalog[PackageID(id)]; ok {
		cp := p
		return &cp
	}
	return nil
}

// ListInstallablePackages returns available packages.
func ListInstallablePackages() []Package {
	var out []Package
	for _, p := range catalog {
		if p.Availability == "available" {
			out = append(out, p)
		}
	}
	return out
}

// JarCleanupPrefix returns the filename prefix for stale JAR cleanup.
func JarCleanupPrefix(id PackageID) string { return jarCleanupPrefix[id] }

// ListStaleJarNamesForPrefix returns stale JAR filenames in a plugins directory matching prefix
// other than keepFilename.
func ListStaleJarNamesForPrefix(entries []struct{ Name, Type string }, prefix, keepFilename string) []string {
	if prefix == "" {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name
		if e.Type == "directory" || name == "" || name == keepFilename || !stringsHasSuffix(name, ".jar") {
			continue
		}
		if stringsHasPrefix(name, prefix) {
			out = append(out, name)
		}
	}
	return out
}

func stringsHasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func stringsHasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}
