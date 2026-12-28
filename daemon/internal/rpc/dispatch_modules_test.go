package rpc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestSyncServerModulesAsksForMissingJars(t *testing.T) {
	prev := config.C.Paths.Servers
	config.C.Paths.Servers = filepath.Join(t.TempDir(), "servers")
	t.Cleanup(func() { config.C.Paths.Servers = prev })

	jar := []byte("signs jar")
	digest := sha256.Sum256(jar)
	sum := hex.EncodeToString(digest[:])
	req := &services.ControlEvent_SyncServerModules{SyncServerModules: &cloudv2.SyncServerModulesRequest{
		ServerId: "srv-1", LoaderEnabled: true,
		Files: []*cloudv2.ServerModuleFile{{Id: "signs", Version: "1.0.0", File: "signs-1.0.0.jar", Sha256: sum, Target: "module"}},
	}}
	sync := func() []string {
		t.Helper()
		var body struct {
			Missing []string `json:"missing"`
		}
		handleSyncServerModules(req, func(ok bool, msg string, payload any) {
			if !ok {
				t.Fatalf("sync failed: %s", msg)
			}
			raw, _ := json.Marshal(payload)
			_ = json.Unmarshal(raw, &body)
		})
		if body.Missing == nil {
			t.Fatal("missing must always be a list")
		}
		return body.Missing
	}
	if got := sync(); len(got) != 1 || got[0] != sum {
		t.Fatalf("missing = %v", got)
	}
	handlePutModuleChunk(&services.ControlEvent_PutModuleChunk{PutModuleChunk: &cloudv2.PutModuleChunkRequest{
		Sha256: sum, UploadId: "u1", Content: jar, Final: true,
	}}, func(ok bool, msg string, _ any) {
		if !ok {
			t.Fatalf("upload failed: %s", msg)
		}
	})
	if got := sync(); len(got) != 0 {
		t.Fatalf("still missing %v", got)
	}

	req.SyncServerModules.Files[0].File = "../evil.jar"
	handleSyncServerModules(req, func(ok bool, _ string, _ any) {
		if ok {
			t.Fatal("bad file name accepted")
		}
	})
}
