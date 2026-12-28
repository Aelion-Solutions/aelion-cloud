package rpc

import (
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/modules"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func handleSyncServerModules(ev *services.ControlEvent_SyncServerModules, respond respondFn) {
	req := ev.SyncServerModules
	set := modules.Set{
		Files:           make([]modules.File, 0, len(req.GetFiles())),
		LoaderEnabled:   req.GetLoaderEnabled(),
		CleanupPrefixes: req.GetCleanupPrefixes(),
		Release:         req.GetRelease(),
		KeepIDs:         req.GetKeepIds(),
	}
	for _, f := range req.GetFiles() {
		set.Files = append(set.Files, modules.File{
			ID: f.GetId(), Version: f.GetVersion(), File: f.GetFile(),
			SHA256: f.GetSha256(), Target: f.GetTarget(), Required: f.GetRequired(),
		})
	}
	missing, err := modules.Default().Sync(req.GetServerId(), set)
	if err != nil {
		respond(false, err.Error(), nil)
		return
	}
	if missing == nil {
		missing = []string{}
	}
	respond(true, "", map[string]any{"missing": missing})
}

func handlePutModuleChunk(ev *services.ControlEvent_PutModuleChunk, respond respondFn) {
	req := ev.PutModuleChunk
	if err := modules.Default().PutChunk(modules.Chunk{
		SHA256: req.GetSha256(), UploadID: req.GetUploadId(), Offset: req.GetOffset(),
		Content: req.GetContent(), Final: req.GetFinal(),
	}); err != nil {
		respond(false, err.Error(), nil)
		return
	}
	respond(true, "", nil)
}
