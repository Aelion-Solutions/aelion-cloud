// Ports the provisionData payload-assembly checks against
// backend/services/servers/operations.ts's createServer.
package servers

import (
	"context"
	"testing"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type stubAeroInjector struct {
	env map[string]string
}

func (s stubAeroInjector) ProvisionEnvironment(context.Context, string) map[string]string {
	return s.env
}
func (s stubAeroInjector) EnsureRuntimeConfig(context.Context, string) error { return nil }

func baseProvisionServer() db.Server {
	return db.Server{
		ID:             "srv-1",
		Name:           "Survival",
		NodeID:         "node-1",
		Software:       db.ServerSoftwarePAPER,
		Version:        "1.21.1",
		Memory:         2048,
		Port:           25565,
		MaxPlayers:     20,
		ManagementType: db.ServerManagementTypeSTANDALONE,
		AutoStart:      true,
		JvmArgs:        []byte(`["-Xms512M"]`),
		ServerArgs:     []byte(`["nogui"]`),
		Environment:    []byte(`{"FOO":"bar"}`),
		RestartOnCrash: true,
		MaxRestarts:    3,
		ProxyMode:      false,
	}
}

func TestBuildProvisionRequest_GoldenFields(t *testing.T) {
	p := &DaemonProvisioner{aero: NopAeroInjector{}}
	server := baseProvisionServer()

	req := p.buildProvisionRequest(context.Background(), server, nil)

	want := &services.ProvisionServerRequest{
		ServerId:       "srv-1",
		Name:           "Survival",
		Software:       types.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Version:        "1.21.1",
		Memory:         2048,
		Port:           25565,
		Environment:    map[string]string{"FOO": "bar"},
		MaxPlayers:     int32Ptr(20),
		ManagementType: types.ServerManagementType_SERVER_MANAGEMENT_TYPE_STANDALONE,
		AutoStart:      true,
		JavaPath:       "java",
		JvmArgs:        []string{"-Xms512M"},
		ServerArgs:     []string{"nogui"},
		RestartOnCrash: true,
		MaxRestarts:    3,
		ProxyMode:      false,
	}

	assertProvisionRequestsEqual(t, req, want)
}

func TestBuildProvisionRequest_CustomJavaPath(t *testing.T) {
	p := &DaemonProvisioner{aero: NopAeroInjector{}}
	server := baseProvisionServer()
	javaPath := "/usr/lib/jvm/java-21/bin/java"
	server.JavaPath = &javaPath

	req := p.buildProvisionRequest(context.Background(), server, nil)
	if req.JavaPath != javaPath {
		t.Fatalf("JavaPath = %q, want %q", req.JavaPath, javaPath)
	}
}

func TestBuildProvisionRequest_DefaultJavaPathWhenEmpty(t *testing.T) {
	p := &DaemonProvisioner{aero: NopAeroInjector{}}
	server := baseProvisionServer()
	empty := ""
	server.JavaPath = &empty

	req := p.buildProvisionRequest(context.Background(), server, nil)
	if req.JavaPath != "java" {
		t.Fatalf("JavaPath = %q, want default %q", req.JavaPath, "java")
	}
}

func TestBuildProvisionRequest_MergesAeroProvisionEnvironment(t *testing.T) {
	p := &DaemonProvisioner{aero: stubAeroInjector{env: map[string]string{"AELION_AERO_TOKEN": "tok-123"}}}
	server := baseProvisionServer()

	req := p.buildProvisionRequest(context.Background(), server, nil)

	if req.Environment["FOO"] != "bar" {
		t.Fatalf("Environment[FOO] = %q, want %q (original env preserved)", req.Environment["FOO"], "bar")
	}
	if req.Environment["AELION_AERO_TOKEN"] != "tok-123" {
		t.Fatalf("Environment[AELION_AERO_TOKEN] = %q, want %q (Aero env merged)", req.Environment["AELION_AERO_TOKEN"], "tok-123")
	}
}

func TestBuildProvisionRequest_CustomJarURLAndTemplateID(t *testing.T) {
	p := &DaemonProvisioner{aero: NopAeroInjector{}}
	server := baseProvisionServer()
	customJar := "https://example.com/custom.jar"
	templateID := "tmpl-1"
	server.CustomJarUrl = &customJar
	server.TemplateID = &templateID

	req := p.buildProvisionRequest(context.Background(), server, nil)
	if req.CustomJarUrl == nil || *req.CustomJarUrl != customJar {
		t.Fatalf("CustomJarUrl = %v, want %q", req.CustomJarUrl, customJar)
	}
	if req.TemplateId == nil || *req.TemplateId != templateID {
		t.Fatalf("TemplateId = %v, want %q", req.TemplateId, templateID)
	}
}

func TestBuildProvisionRequest_SeedTemplateOverridesNilDB(t *testing.T) {
	p := &DaemonProvisioner{aero: NopAeroInjector{}}
	server := baseProvisionServer()
	server.TemplateID = nil
	seed := "tpl-seed"
	req := p.buildProvisionRequest(context.Background(), server, &seed)
	if req.TemplateId == nil || *req.TemplateId != seed {
		t.Fatalf("TemplateId = %v, want seed %q", req.TemplateId, seed)
	}
}

func assertProvisionRequestsEqual(t *testing.T, got, want *services.ProvisionServerRequest) {
	t.Helper()
	if got.ServerId != want.ServerId ||
		got.Name != want.Name ||
		got.Software != want.Software ||
		got.Version != want.Version ||
		got.Memory != want.Memory ||
		got.Port != want.Port ||
		got.ManagementType != want.ManagementType ||
		got.AutoStart != want.AutoStart ||
		got.JavaPath != want.JavaPath ||
		got.RestartOnCrash != want.RestartOnCrash ||
		got.MaxRestarts != want.MaxRestarts ||
		got.ProxyMode != want.ProxyMode {
		t.Fatalf("buildProvisionRequest() scalar fields = %+v, want %+v", got, want)
	}
	if !int32PtrEqual(got.MaxPlayers, want.MaxPlayers) {
		t.Fatalf("MaxPlayers = %v, want %v", got.MaxPlayers, want.MaxPlayers)
	}
	if len(got.JvmArgs) != len(want.JvmArgs) || (len(got.JvmArgs) > 0 && got.JvmArgs[0] != want.JvmArgs[0]) {
		t.Fatalf("JvmArgs = %v, want %v", got.JvmArgs, want.JvmArgs)
	}
	if len(got.ServerArgs) != len(want.ServerArgs) || (len(got.ServerArgs) > 0 && got.ServerArgs[0] != want.ServerArgs[0]) {
		t.Fatalf("ServerArgs = %v, want %v", got.ServerArgs, want.ServerArgs)
	}
	for k, v := range want.Environment {
		if got.Environment[k] != v {
			t.Fatalf("Environment[%q] = %q, want %q", k, got.Environment[k], v)
		}
	}
}
