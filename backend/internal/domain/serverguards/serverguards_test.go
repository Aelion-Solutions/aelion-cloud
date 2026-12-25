package serverguards

import (
	"testing"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

func TestServerSoftwareGuards(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		software        types.ServerSoftware
		wantProxy       bool
		wantProxyMode   bool
		wantServerType  types.ServerType
		wantDefaultVers string
	}{
		{
			name:            "velocity",
			software:        types.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
			wantProxy:       true,
			wantProxyMode:   false,
			wantServerType:  types.ServerType_SERVER_TYPE_PROXY,
			wantDefaultVers: "latest",
		},
		{
			name:            "bungeecord",
			software:        types.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD,
			wantProxy:       true,
			wantProxyMode:   false,
			wantServerType:  types.ServerType_SERVER_TYPE_PROXY,
			wantDefaultVers: "latest",
		},
		{
			name:            "paper",
			software:        types.ServerSoftware_SERVER_SOFTWARE_PAPER,
			wantProxy:       false,
			wantProxyMode:   true,
			wantServerType:  types.ServerType_SERVER_TYPE_JAVA,
			wantDefaultVers: "1.21.1",
		},
		{
			name:            "spigot",
			software:        types.ServerSoftware_SERVER_SOFTWARE_SPIGOT,
			wantProxy:       false,
			wantProxyMode:   true,
			wantServerType:  types.ServerType_SERVER_TYPE_JAVA,
			wantDefaultVers: "1.21.1",
		},
		{
			name:            "vanilla",
			software:        types.ServerSoftware_SERVER_SOFTWARE_VANILLA,
			wantProxy:       false,
			wantProxyMode:   true,
			wantServerType:  types.ServerType_SERVER_TYPE_JAVA,
			wantDefaultVers: "1.21.1",
		},
		{
			name:            "fabric",
			software:        types.ServerSoftware_SERVER_SOFTWARE_FABRIC,
			wantProxy:       false,
			wantProxyMode:   true,
			wantServerType:  types.ServerType_SERVER_TYPE_JAVA,
			wantDefaultVers: "1.21.1",
		},
		{
			name:            "forge",
			software:        types.ServerSoftware_SERVER_SOFTWARE_FORGE,
			wantProxy:       false,
			wantProxyMode:   true,
			wantServerType:  types.ServerType_SERVER_TYPE_JAVA,
			wantDefaultVers: "1.21.1",
		},
		{
			name:            "custom",
			software:        types.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
			wantProxy:       false,
			wantProxyMode:   true,
			wantServerType:  types.ServerType_SERVER_TYPE_JAVA,
			wantDefaultVers: "1.21.1",
		},
		{
			name:            "unspecified",
			software:        types.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED,
			wantProxy:       false,
			wantProxyMode:   true,
			wantServerType:  types.ServerType_SERVER_TYPE_JAVA,
			wantDefaultVers: "1.21.1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := IsProxySoftware(tc.software); got != tc.wantProxy {
				t.Errorf("IsProxySoftware(%v) = %v, want %v", tc.software, got, tc.wantProxy)
			}
			if got := SupportsProxyMode(tc.software); got != tc.wantProxyMode {
				t.Errorf("SupportsProxyMode(%v) = %v, want %v", tc.software, got, tc.wantProxyMode)
			}
			if got := InferProvisionedServerType(tc.software); got != tc.wantServerType {
				t.Errorf("InferProvisionedServerType(%v) = %v, want %v", tc.software, got, tc.wantServerType)
			}
			if got := DefaultVersionForServerSoftware(tc.software); got != tc.wantDefaultVers {
				t.Errorf("DefaultVersionForServerSoftware(%v) = %q, want %q", tc.software, got, tc.wantDefaultVers)
			}
		})
	}
}

func TestDefaultSoftwareForServerType(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		serverType types.ServerType
		want       types.ServerSoftware
	}{
		{
			name:       "proxy defaults to velocity",
			serverType: types.ServerType_SERVER_TYPE_PROXY,
			want:       types.ServerSoftware_SERVER_SOFTWARE_VELOCITY,
		},
		{
			name:       "java defaults to paper",
			serverType: types.ServerType_SERVER_TYPE_JAVA,
			want:       types.ServerSoftware_SERVER_SOFTWARE_PAPER,
		},
		{
			name:       "unspecified defaults to paper",
			serverType: types.ServerType_SERVER_TYPE_UNSPECIFIED,
			want:       types.ServerSoftware_SERVER_SOFTWARE_PAPER,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := DefaultSoftwareForServerType(tc.serverType); got != tc.want {
				t.Errorf("DefaultSoftwareForServerType(%v) = %v, want %v", tc.serverType, got, tc.want)
			}
		})
	}
}
