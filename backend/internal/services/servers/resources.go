// resources.go ports shared/src/domain/software-resources.ts: suggested
// starting resources per software, with admin-configurable overrides.
package servers

import (
	"math"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
)

// StartingResources mirrors SoftwareStartingResources.
type StartingResources struct {
	Memory int32   `json:"memory"`
	Disk   int64   `json:"disk"`
	Cores  float64 `json:"cores"`
}

// SoftwareStartingResourcesMap is keyed by REST wire software string (paper, velocity, ...).
type SoftwareStartingResourcesMap map[string]StartingResources

const (
	defaultServerMemory int32 = 2048
	defaultServerDisk   int64 = 10240
)

var (
	proxyStarting  = StartingResources{Memory: 512, Disk: 1024, Cores: 1}
	javaStarting   = StartingResources{Memory: defaultServerMemory, Disk: defaultServerDisk, Cores: 2}
	moddedStarting = StartingResources{Memory: 4096, Disk: defaultServerDisk, Cores: 2}
)

func builtinForSoftware(software types.ServerSoftware) StartingResources {
	switch software {
	case types.ServerSoftware_SERVER_SOFTWARE_VELOCITY, types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD:
		return proxyStarting
	case types.ServerSoftware_SERVER_SOFTWARE_FABRIC, types.ServerSoftware_SERVER_SOFTWARE_FORGE:
		return moddedStarting
	default:
		return javaStarting
	}
}

// configurableSoftware ports CONFIGURABLE_SOFTWARE (excludes UNSPECIFIED).
var configurableSoftware = []types.ServerSoftware{
	types.ServerSoftware_SERVER_SOFTWARE_PAPER,
	types.ServerSoftware_SERVER_SOFTWARE_SPIGOT,
	types.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
	types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD,
	types.ServerSoftware_SERVER_SOFTWARE_FORGE,
	types.ServerSoftware_SERVER_SOFTWARE_FABRIC,
	types.ServerSoftware_SERVER_SOFTWARE_VANILLA,
	types.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
}

// DefaultSoftwareStartingResources ports DEFAULT_SOFTWARE_STARTING_RESOURCES.
func DefaultSoftwareStartingResources() SoftwareStartingResourcesMap {
	out := SoftwareStartingResourcesMap{}
	for _, sw := range configurableSoftware {
		out[mappers.ServerSoftwareToJSON(sw)] = builtinForSoftware(sw)
	}
	return out
}

func isValidStarting(v StartingResources) bool {
	return v.Memory >= 512 && v.Disk >= 256 && v.Cores >= 1
}

func normalizeStarting(v StartingResources) StartingResources {
	memory := int32(math.Max(512, float64(v.Memory)))
	disk := int64(math.Max(256, float64(v.Disk)))
	cores := math.Max(1, math.Floor(v.Cores))
	return StartingResources{Memory: memory, Disk: disk, Cores: cores}
}

// ResolveSoftwareStartingResourcesMap ports resolveSoftwareStartingResourcesMap.
func ResolveSoftwareStartingResourcesMap(overrides SoftwareStartingResourcesMap) SoftwareStartingResourcesMap {
	resolved := DefaultSoftwareStartingResources()
	for key, value := range overrides {
		if isValidStarting(value) {
			resolved[key] = normalizeStarting(value)
		}
	}
	return resolved
}

// StartingResourcesForSoftware ports getStartingResourcesForSoftware.
func StartingResourcesForSoftware(software types.ServerSoftware, overrides SoftwareStartingResourcesMap) StartingResources {
	key := mappers.ServerSoftwareToJSON(software)
	resolved := ResolveSoftwareStartingResourcesMap(overrides)
	if v, ok := resolved[key]; ok {
		return v
	}
	return builtinForSoftware(software)
}

// ParseStartingResourcesOverrides converts a loosely-typed JSON object (as
// decoded from the `servers.softwareStartingResources` setting) into a
// SoftwareStartingResourcesMap, skipping malformed entries.
func ParseStartingResourcesOverrides(raw map[string]any) SoftwareStartingResourcesMap {
	out := SoftwareStartingResourcesMap{}
	for key, v := range raw {
		obj, ok := v.(map[string]any)
		if !ok {
			continue
		}
		memory, okM := obj["memory"].(float64)
		disk, okD := obj["disk"].(float64)
		cores, okC := obj["cores"].(float64)
		if !okM || !okD || !okC {
			continue
		}
		out[key] = StartingResources{Memory: int32(memory), Disk: int64(disk), Cores: cores}
	}
	return out
}
