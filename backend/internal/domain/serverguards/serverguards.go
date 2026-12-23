// Package serverguards ports shared/src/domain/server-guards.ts helpers for Go.
package serverguards

import (
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

// IsProxySoftware ports isProxySoftware.
func IsProxySoftware(software types.ServerSoftware) bool {
	return software == types.ServerSoftware_SERVER_SOFTWARE_VELOCITY ||
		software == types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD
}

// SupportsProxyMode ports supportsProxyMode.
func SupportsProxyMode(software types.ServerSoftware) bool {
	return !IsProxySoftware(software)
}

// InferProvisionedServerType ports inferProvisionedServerType.
func InferProvisionedServerType(software types.ServerSoftware) types.ServerType {
	if IsProxySoftware(software) {
		return types.ServerType_SERVER_TYPE_PROXY
	}
	return types.ServerType_SERVER_TYPE_JAVA
}

// DefaultSoftwareForServerType ports defaultSoftwareForServerType.
func DefaultSoftwareForServerType(t types.ServerType) types.ServerSoftware {
	if t == types.ServerType_SERVER_TYPE_PROXY {
		return types.ServerSoftware_SERVER_SOFTWARE_VELOCITY
	}
	return types.ServerSoftware_SERVER_SOFTWARE_PAPER
}

// DefaultVersionForServerSoftware ports defaultVersionForServerSoftware.
func DefaultVersionForServerSoftware(software types.ServerSoftware) string {
	if IsProxySoftware(software) {
		return "latest"
	}
	return "1.21.1"
}
