package controls

import (
	"testing"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

func TestControlBuilders(t *testing.T) {
	const cid = "corr-123"

	checkCorr := func(t *testing.T, name string, ev *services.ControlEvent) {
		t.Helper()
		if ev == nil {
			t.Fatalf("%s returned nil event", name)
		}
		if ev.GetCorrelationId() != cid {
			t.Fatalf("%s correlationId = %q, want %q", name, ev.GetCorrelationId(), cid)
		}
	}

	if ev := StopServer("srv-1")(cid); ev.GetStopServer().GetServerId() != "srv-1" {
		t.Fatalf("StopServer: %+v", ev)
	} else {
		checkCorr(t, "StopServer", ev)
	}
	if ev := RestartServer("srv-2")(cid); ev.GetRestartServer().GetServerId() != "srv-2" {
		t.Fatalf("RestartServer: %+v", ev)
	} else {
		checkCorr(t, "RestartServer", ev)
	}
	if ev := KillServer("srv-3")(cid); ev.GetKillServer().GetServerId() != "srv-3" {
		t.Fatalf("KillServer: %+v", ev)
	} else {
		checkCorr(t, "KillServer", ev)
	}
	if ev := DeleteServer("srv-4")(cid); ev.GetDeleteServer().GetServerId() != "srv-4" {
		t.Fatalf("DeleteServer: %+v", ev)
	} else {
		checkCorr(t, "DeleteServer", ev)
	}

	if ev := StartServerFromConfig(&types.ServerStartConfig{Id: "srv-5"})(cid); ev.GetStartServer().GetId() != "srv-5" {
		t.Fatalf("StartServerFromConfig: %+v", ev)
	}
	if ev := ProvisionServerFromRequest(&services.ProvisionServerRequest{ServerId: "srv-6"})(cid); ev.GetProvisionServer().GetServerId() != "srv-6" {
		t.Fatalf("ProvisionServerFromRequest: %+v", ev)
	}
	if ev := CleanupOrphans([]string{"s1", "s2"}, true)(cid); !ev.GetCleanupOrphans().GetDryRun() || len(ev.GetCleanupOrphans().GetActiveServerIds()) != 2 {
		t.Fatalf("CleanupOrphans: %+v", ev)
	}

	// File operations
	checkCorr(t, "ListFiles", ListFiles(&types.ListFilesRequest{ServerId: "s"})(cid))
	checkCorr(t, "ReadFile", ReadFile(&types.ReadFileRequest{ServerId: "s"})(cid))
	checkCorr(t, "WriteFile", WriteFile(&types.WriteFileRequest{ServerId: "s"})(cid))
	checkCorr(t, "DeleteFile", DeleteFile(&types.DeleteFileRequest{ServerId: "s"})(cid))
	checkCorr(t, "CreateDirectory", CreateDirectory(&types.CreateDirectoryRequest{ServerId: "s"})(cid))
	checkCorr(t, "MoveFile", MoveFile(&types.MoveFileRequest{ServerId: "s"})(cid))
	checkCorr(t, "CopyFile", CopyFile(&types.CopyFileRequest{ServerId: "s"})(cid))
	checkCorr(t, "WriteFileChunk", WriteFileChunk(&types.WriteFileChunkRequest{ServerId: "s"})(cid))
	checkCorr(t, "ReadFileChunk", ReadFileChunk(&types.ReadFileChunkRequest{ServerId: "s"})(cid))
	checkCorr(t, "CompressFiles", CompressFiles(&types.CompressFilesRequest{ServerId: "s"})(cid))
	checkCorr(t, "ExtractZip", ExtractZip(&types.ExtractZipRequest{ServerId: "s"})(cid))

	// SFTP
	checkCorr(t, "UpsertSftpAccount", UpsertSftpAccount(&types.UpsertSftpAccountRequest{Username: "u"})(cid))
	checkCorr(t, "RevokeSftpAccount", RevokeSftpAccount(&types.RevokeSftpAccountRequest{Username: "u"})(cid))
	checkCorr(t, "SyncSftpAccounts", SyncSftpAccounts(&types.SyncSftpAccountsRequest{})(cid))

	// Snapshots
	checkCorr(t, "CreateSnapshot", CreateSnapshot(&types.CreateSnapshotRequest{ServerId: "s"})(cid))
	checkCorr(t, "ListSnapshots", ListSnapshots(&types.ListSnapshotsRequest{ServerId: "s"})(cid))
	checkCorr(t, "RestoreSnapshot", RestoreSnapshot(&types.RestoreSnapshotRequest{ServerId: "s"})(cid))
	checkCorr(t, "DeleteSnapshot", DeleteSnapshot(&types.DeleteSnapshotRequest{ServerId: "s"})(cid))
	checkCorr(t, "SnapshotStats", SnapshotStats(&types.SnapshotStatsRequest{})(cid))

	// Templates
	checkCorr(t, "SyncTemplate", SyncTemplate(&types.SyncTemplateRequest{TemplateId: "t1"})(cid))
	checkCorr(t, "CheckTemplate", CheckTemplate(&types.CheckTemplateRequest{TemplateId: "t1"})(cid))
	if ev := ListTemplates()(cid); ev.GetListTemplates() == nil {
		t.Fatal("ListTemplates returned nil payload")
	}
	if ev := DeleteTemplate("t1")(cid); ev.GetDeleteTemplate().GetId() != "t1" {
		t.Fatalf("DeleteTemplate: %+v", ev)
	}
	checkCorr(t, "ApplyTemplate", ApplyTemplate(&types.ApplyTemplateRequest{TemplateId: "t1"})(cid))

	// Node control
	if ev := RunHealthCheck(true)(cid); !ev.GetRunHealthCheck().GetDeep() {
		t.Fatalf("RunHealthCheck: %+v", ev)
	}
	checkCorr(t, "UpdateConfig", UpdateConfig(&types.NodeRemoteConfig{})(cid))

	revoked := AuthRevoked("rotated")
	if revoked.CorrelationId != nil || revoked.GetAuthRevoked().GetReason() != "rotated" {
		t.Fatalf("AuthRevoked: %+v", revoked)
	}

	// Console / proxy / Aero
	if ev := ConsoleCommandFromPayload("srv-1", "say hi", "usr-1")(cid); ev.GetConsoleCommand().GetUserId() != "usr-1" || ev.GetConsoleCommand().GetCommand() != "say hi" {
		t.Fatalf("ConsoleCommandFromPayload with user: %+v", ev)
	}
	if ev := ConsoleCommandFromPayload("srv-1", "list", "")(cid); ev.GetConsoleCommand().UserId != nil {
		t.Fatalf("ConsoleCommandFromPayload empty user should leave UserId nil: %+v", ev)
	}
	checkCorr(t, "UpdateProxyBackends", UpdateProxyBackends(&types.UpdateProxyBackendsRequest{})(cid))
	checkCorr(t, "ReplaceServerJar", ReplaceServerJar(&types.ReplaceServerJarRequest{})(cid))
	if ev := EnsureVelocityForwarding("srv-1")(cid); ev.GetEnsureVelocityForwarding().GetServerId() != "srv-1" {
		t.Fatalf("EnsureVelocityForwarding: %+v", ev)
	}
	checkCorr(t, "ConfigureBackendProxyMode", ConfigureBackendProxyMode(&types.ConfigureBackendProxyModeRequest{})(cid))
	checkCorr(t, "EnsureAeroConfig", EnsureAeroConfig(&types.EnsureAeroConfigRequest{})(cid))
	checkCorr(t, "AeroKickPlayer", AeroKickPlayer(&types.AeroKickPlayerRequest{})(cid))
	checkCorr(t, "AeroTransferPlayer", AeroTransferPlayer(&types.AeroTransferPlayerRequest{})(cid))
	if ev := AeroListPlayers("srv-9")(cid); ev.GetAeroListPlayers().GetServerId() != "srv-9" {
		t.Fatalf("AeroListPlayers: %+v", ev)
	}
	checkCorr(t, "AeroFleetNotify", AeroFleetNotify(&types.AeroFleetNotifyRequest{})(cid))
}

func TestNodeRemoteConfigFromJSON(t *testing.T) {
	cfg, err := NodeRemoteConfigFromJSON([]byte(`{"unknownField": 123}`))
	if err != nil || cfg == nil {
		t.Fatalf("NodeRemoteConfigFromJSON discard unknown failed: cfg=%v err=%v", cfg, err)
	}
	if _, err := NodeRemoteConfigFromJSON([]byte(`{invalid`)); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}
