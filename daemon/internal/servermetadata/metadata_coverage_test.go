package servermetadata

import (
	"os"
	"path/filepath"
	"testing"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
)

func TestIsEphemeralAndLoadFallback(t *testing.T) {
	orig := config.C.Paths.Servers
	t.Cleanup(func() { config.C.Paths.Servers = orig })
	config.C.Paths.Servers = t.TempDir()

	if !(Record{ManagementType: cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP}).IsEphemeral() {
		t.Fatal("expected group management type to be ephemeral")
	}
	if (Record{ManagementType: cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_STANDALONE}).IsEphemeral() {
		t.Fatal("expected standalone not to be ephemeral")
	}

	// Missing metadata falls back to Paper and default/fallback port.
	def := Load("missing", 0)
	if def.Software != cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER || def.Port != 25565 {
		t.Fatalf("Load default = %+v", def)
	}
	fb := Load("missing", 25599)
	if fb.Port != 25599 {
		t.Fatalf("Load fallback port = %+v", fb)
	}

	// Stored metadata with Port=0 uses fallbackPort.
	srvDir := filepath.Join(config.C.Paths.Servers, "srv-0")
	if err := os.MkdirAll(srvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write("srv-0", Record{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, Port: 0}); err != nil {
		t.Fatal(err)
	}
	loaded := Load("srv-0", 25577)
	if loaded.Software != cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY || loaded.Port != 25577 {
		t.Fatalf("Load zero-port record = %+v", loaded)
	}

	// Corrupt JSON returns error from Read.
	if err := os.WriteFile(Path("srv-0"), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read("srv-0"); err == nil {
		t.Fatal("expected error reading corrupt metadata")
	}
}
