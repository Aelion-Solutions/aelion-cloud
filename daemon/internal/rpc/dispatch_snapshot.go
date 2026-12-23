package rpc

//UNTESTED: All handlers in this file are thin delegations to snapshot.Default singleton.
// Testable after extracting a SnapshotManager interface.

import (
	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/snapshot"
)

func handleCreateSnapshot(ev *services.ControlEvent_CreateSnapshot, respond respondFn) {
	compress := true
	if ev.CreateSnapshot.Compressed != nil {
		compress = *ev.CreateSnapshot.Compressed
	}
	c := compress
	info, err := snapshot.Default.CreateSnapshot(ev.CreateSnapshot.GetServerId(), ev.CreateSnapshot.GetServerId(), &snapshot.Options{Compress: &c})
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", info)
	}
}

func handleListSnapshots(ev *services.ControlEvent_ListSnapshots, respond respondFn) {
	list, err := snapshot.Default.ListSnapshots(ev.ListSnapshots.GetServerId())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", list)
	}
}

func handleRestoreSnapshot(ev *services.ControlEvent_RestoreSnapshot, respond respondFn) {
	err := snapshot.Default.RestoreSnapshot(ev.RestoreSnapshot.GetServerId(), ev.RestoreSnapshot.GetSnapshotId())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", nil)
	}
}

func handleDeleteSnapshot(ev *services.ControlEvent_DeleteSnapshot, respond respondFn) {
	err := snapshot.Default.DeleteSnapshot(ev.DeleteSnapshot.GetServerId(), ev.DeleteSnapshot.GetSnapshotId())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", nil)
	}
}

func handleSnapshotStats(ev *services.ControlEvent_SnapshotStats, respond respondFn) {
	count, total, err := snapshot.Default.GetSnapshotStats(ev.SnapshotStats.GetServerId())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		respond(true, "", map[string]int64{"count": int64(count), "totalSize": total})
	}
}
