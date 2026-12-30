package rpc

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/configmgr"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/healing"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/monitor"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/provision"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	sftpsvc "github.com/Aelion-Solutions/aelion-cloud/daemon/internal/sftp"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/strutil"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type respondFn func(success bool, errMsg string, payload any)

type DispatchContext struct {
	NodeID        string
	PrivateKey    string
	BackendURL    string
	Push          func(*services.DaemonEvent)
	OnAuthRevoked func(reason string)
}

// marshalControlPayload encodes control response bodies for the panel.
// Protobuf messages use protojson (camelCase) so TS can read fields like inSync;
// plain maps/structs keep encoding/json.
func marshalControlPayload(payload any) ([]byte, error) {
	if msg, ok := payload.(proto.Message); ok {
		return protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(msg)
	}
	return json.Marshal(payload)
}

func sendControlResponse(push func(*services.DaemonEvent), correlationID string, success bool, errMsg string, payload any) {
	resp := &services.ControlResponse{
		CorrelationId: correlationID,
		Success:       success,
	}
	if errMsg != "" {
		safe := strutil.ToValidUTF8(errMsg)
		resp.Error = &safe
	}
	if payload != nil {
		raw, err := marshalControlPayload(payload)
		if err != nil {
			log.Warn("control response payload marshal failed", "correlationId", correlationID, "error", err)
		} else {
			resp.PayloadJson = raw
		}
	}
	push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
	})
}

var (
	activeTelemetryMu sync.Mutex
	activeTelemetry   *telemetryBuffer
	activeBindID      uint64
	hasBaseHandlers   bool
	baseConsoleFn     func(server.ConsoleMessage)
	baseStatusFn      func(server.StatusEvent)
	baseStatsFn       func(server.Stats)
)

func clearServerTelemetry(serverID string) {
	activeTelemetryMu.Lock()
	tb := activeTelemetry
	activeTelemetryMu.Unlock()
	if tb != nil {
		tb.clearServer(serverID)
	}
}

func unsuppressServerTelemetry(serverID string) {
	activeTelemetryMu.Lock()
	tb := activeTelemetry
	activeTelemetryMu.Unlock()
	if tb != nil {
		tb.unsuppressServer(serverID)
	}
}

// UNTESTED: mutates global singletons (server.Default, provision.Default, template.Default).
func bindServiceEvents(nodeID string, push func(*services.DaemonEvent)) func() {
	sm := server.Default

	tb := newTelemetryBuffer(push)
	activeTelemetryMu.Lock()
	activeBindID++
	bindID := activeBindID
	activeTelemetry = tb

	prevConsole, prevStatus, prevStats := sm.SetEventHandlers(
		tb.onConsole,
		func(ev server.StatusEvent) {
			e := &cloudv2.ServerStatusEvent{ServerId: ev.ServerID, Status: ev.Status}
			if ev.Reason != "" {
				reason := strutil.ToValidUTF8(ev.Reason)
				e.Reason = &reason
			}
			if ev.ExitCode != nil {
				e.ExitCode = ev.ExitCode
			}
			if ev.Signal != "" {
				sig := strutil.ToValidUTF8(ev.Signal)
				e.Signal = &sig
			}
			if ev.BootDurationMs != nil {
				e.BootDurationMs = ev.BootDurationMs
			}
			push(&services.DaemonEvent{Event: &services.DaemonEvent_ServerStatusChanged{ServerStatusChanged: e}})
		},
		tb.onStats,
	)
	if !hasBaseHandlers {
		baseConsoleFn, baseStatusFn, baseStatsFn = prevConsole, prevStatus, prevStats
		hasBaseHandlers = true
	}

	provision.Default.SetProgressHandler(func(p provision.SetupProgress) {
		push(&services.DaemonEvent{
			Event: &services.DaemonEvent_ProvisionProgress{
				ProvisionProgress: &cloudv2.ProvisionProgress{
					NodeId: nodeID, ServerId: p.ServerID, Stage: strPtr(strutil.ToValidUTF8(p.Stage)),
					Progress: int32(p.Progress), Message: strPtr(strutil.ToValidUTF8(p.Message)),
				},
			},
		})
	})
	template.Default.SetProgressHandler(func(p template.SyncProgress) {
		push(&services.DaemonEvent{
			Event: &services.DaemonEvent_TemplateSyncProgress{
				TemplateSyncProgress: &cloudv2.TemplateSyncProgress{
					NodeId: nodeID, TemplateId: p.TemplateID, Stage: strPtr(strutil.ToValidUTF8(p.Stage)),
					Progress: int32(p.Progress), Message: strPtr(strutil.ToValidUTF8(p.Message)),
				},
			},
		})
	})
	activeTelemetryMu.Unlock()

	var unbindOnce sync.Once
	return func() {
		unbindOnce.Do(func() {
			tb.stop()
			activeTelemetryMu.Lock()
			if activeTelemetry == tb {
				activeTelemetry = nil
			}
			if activeBindID == bindID {
				sm.SetEventHandlers(baseConsoleFn, baseStatusFn, baseStatsFn)
				baseConsoleFn, baseStatusFn, baseStatsFn = nil, nil, nil
				hasBaseHandlers = false
				provision.Default.SetProgressHandler(nil)
				template.Default.SetProgressHandler(nil)
			}
			activeTelemetryMu.Unlock()
		})
	}
}

// UNTESTED: reads from global singletons (server.Default, monitor, config.C).
// nodeCapacity prefers NODE_MEMORY and NODE_DISK over the detected size.
func nodeCapacity(configured config.ResourcesConfig, hardware *cloudv2.DetectedHardware) (memory, disk int32) {
	memory, disk = int32(configured.Memory), int32(configured.Disk)
	if memory <= 0 {
		memory = hardware.GetMemory().GetTotal()
	}
	if disk <= 0 {
		disk = hardware.GetStorage().GetTotal()
	}
	return memory, disk
}

func sendHeartbeat(nodeID string, push func(*services.DaemonEvent)) {
	cpuPct, memUsed, diskUsed := server.Default.GetHostResourceUsage()
	hardware := monitor.CollectDetectedHardware()
	totalCPU := int(hardware.GetCpu().GetCores())
	if totalCPU <= 0 {
		totalCPU = config.C.Resources.CPUCores
	}
	totalMemory, totalDisk := nodeCapacity(config.C.Resources, hardware)
	st := sftpsvc.Default.Status()
	hb := &cloudv2.NodeHeartbeat{
		NodeId: nodeID,
		Status: cloudv2.NodeLiveStatus_NODE_LIVE_STATUS_ONLINE,
		Resources: &cloudv2.NodeResources{
			Cpu: float64(totalCPU), Memory: totalMemory, Disk: totalDisk,
		},
		AllocatedResources: &cloudv2.NodeResources{Cpu: cpuPct, Memory: memUsed, Disk: diskUsed},
		RunningServers:     server.Default.GetRunningServers(),
		StartingServers:    server.Default.GetStartingServers(),
		Timestamp:          timestamppb.Now(),
		Sftp: &cloudv2.SftpListenerStatus{
			Enabled:   st.Enabled,
			Listening: st.Listening,
			Port:      st.Port,
		},
	}
	if st.Fingerprint != "" {
		fp := st.Fingerprint
		hb.Sftp.HostKeyFingerprint = &fp
	}
	if st.PublicIP != "" {
		ip := st.PublicIP
		hb.PublicIp = &ip
	}
	push(&services.DaemonEvent{
		Event: &services.DaemonEvent_Heartbeat{Heartbeat: hb},
	})
}

func pushHardwareUpdate(push func(*services.DaemonEvent), hw *cloudv2.DetectedHardware) {
	push(&services.DaemonEvent{Event: &services.DaemonEvent_HardwareUpdate{HardwareUpdate: hw}})
}

// controlEventName returns the ControlEvent oneof field name (e.g. "ensure_aero_config").
func controlEventName(event *services.ControlEvent) string {
	if event == nil {
		return "unknown"
	}
	msg := event.ProtoReflect()
	od := msg.Descriptor().Oneofs().ByName("event")
	if od == nil {
		return "unknown"
	}
	fd := msg.WhichOneof(od)
	if fd == nil {
		return "empty"
	}
	return string(fd.Name())
}

func logControlResult(eventName, correlationID string, success bool, errMsg string) {
	attrs := []any{"event", eventName, "correlationId", correlationID, "success", success}
	if !success && errMsg != "" {
		attrs = append(attrs, "error", errMsg)
	}
	log.Debug("control event", attrs...)
}

func HandleControlEvent(ctx context.Context, event *services.ControlEvent, dc *DispatchContext) error {
	cid := event.GetCorrelationId()
	eventName := controlEventName(event)
	respond := respondFn(func(success bool, errMsg string, payload any) {
		logControlResult(eventName, cid, success, errMsg)
		if cid == "" {
			log.Warn("control event missing correlationId")
			return
		}
		sendControlResponse(dc.Push, cid, success, errMsg, payload)
	})

	switch ev := event.Event.(type) {
	case *services.ControlEvent_ConsoleCommand:
		handleConsoleCommand(ev, respond)
	case *services.ControlEvent_AuthRevoked:
		log.Debug("control event", "event", eventName, "correlationId", cid, "reason", ev.AuthRevoked.GetReason())
		dc.OnAuthRevoked(ev.AuthRevoked.GetReason())
		return nil
	case *services.ControlEvent_Ping:
		respond(true, "", nil)
	case *services.ControlEvent_StartServer:
		handleStartServer(ev, respond)
	case *services.ControlEvent_StopServer:
		handleStopServer(ev, respond)
	case *services.ControlEvent_RestartServer:
		handleRestartServer(ev, respond)
	case *services.ControlEvent_KillServer:
		handleKillServer(ev, respond)
	case *services.ControlEvent_DeleteServer:
		handleDeleteServer(ev, respond)
	case *services.ControlEvent_ProvisionServer:
		handleProvisionServer(ev, dc.Push, respond)
	case *services.ControlEvent_CleanupOrphans:
		handleCleanupOrphans(ev, respond)
	case *services.ControlEvent_ListFiles:
		handleListFiles(ev, respond)
	case *services.ControlEvent_ReadFile:
		handleReadFile(ev, respond)
	case *services.ControlEvent_WriteFile:
		handleWriteFile(ev, respond)
	case *services.ControlEvent_DeleteFile:
		handleDeleteFile(ev, respond)
	case *services.ControlEvent_CreateDirectory:
		handleCreateDirectory(ev, respond)
	case *services.ControlEvent_MoveFile:
		handleMoveFile(ev, respond)
	case *services.ControlEvent_CopyFile:
		handleCopyFile(ev, respond)
	case *services.ControlEvent_WriteFileChunk:
		handleWriteFileChunk(ev, respond)
	case *services.ControlEvent_ReadFileChunk:
		handleReadFileChunk(ev, respond)
	case *services.ControlEvent_CompressFiles:
		handleCompressFiles(ev, respond)
	case *services.ControlEvent_ExtractZip:
		handleExtractZip(ev, respond)
	case *services.ControlEvent_UpsertSftpAccount:
		handleUpsertSftpAccount(ev, respond)
	case *services.ControlEvent_RevokeSftpAccount:
		handleRevokeSftpAccount(ev, respond)
	case *services.ControlEvent_SyncSftpAccounts:
		handleSyncSftpAccounts(ev, respond)
	case *services.ControlEvent_CreateSnapshot:
		handleCreateSnapshot(ev, respond)
	case *services.ControlEvent_ListSnapshots:
		handleListSnapshots(ev, respond)
	case *services.ControlEvent_RestoreSnapshot:
		handleRestoreSnapshot(ev, respond)
	case *services.ControlEvent_DeleteSnapshot:
		handleDeleteSnapshot(ev, respond)
	case *services.ControlEvent_SnapshotStats:
		handleSnapshotStats(ev, respond)
	case *services.ControlEvent_SyncTemplate:
		handleSyncTemplate(ev, dc, respond)
	case *services.ControlEvent_CheckTemplate:
		handleCheckTemplate(ev, respond)
	case *services.ControlEvent_ListTemplates:
		handleListTemplates(respond)
	case *services.ControlEvent_DeleteTemplate:
		handleDeleteTemplate(ev, respond)
	case *services.ControlEvent_ApplyTemplate:
		handleApplyTemplate(ctx, ev, dc, respond)
	case *services.ControlEvent_RunHealthCheck:
		status, _ := healing.Default.PerformHealthCheck()
		checks := map[string]string{}
		for _, issue := range status.Issues {
			checks[string(issue.Type)] = string(issue.Severity)
		}
		respond(true, "", &services.HealthStatusResponse{Healthy: status.Healthy, Checks: checks})
	case *services.ControlEvent_UpdateConfig:
		result, err := configmgr.Default.ApplyConfig(ev.UpdateConfig)
		if err != nil {
			respond(false, err.Error(), nil)
		} else {
			respond(true, "", map[string]bool{"changed": result.Changed, "restartRequired": result.RestartRequired})
		}
	case *services.ControlEvent_UpdateProxyBackends:
		handleUpdateProxyBackends(ev, respond)
	case *services.ControlEvent_ReplaceServerJar:
		handleReplaceServerJar(ev, respond)
	case *services.ControlEvent_EnsureVelocityForwarding:
		handleEnsureVelocityForwarding(ev, respond)
	case *services.ControlEvent_ConfigureBackendProxyMode:
		handleConfigureBackendProxyMode(ev, respond)
	case *services.ControlEvent_EnsureAeroConfig:
		handleEnsureAeroConfig(ev, respond)
	case *services.ControlEvent_AeroKickPlayer:
		handleAeroKickPlayer(ev, respond)
	case *services.ControlEvent_AeroTransferPlayer:
		handleAeroTransferPlayer(ev, respond)
	case *services.ControlEvent_AeroListPlayers:
		handleAeroListPlayers(ev, respond)
	case *services.ControlEvent_AeroFleetNotify:
		handleAeroFleetNotify(ev, respond)
	case *services.ControlEvent_AeroBroadcast:
		handleAeroBroadcast(ev, respond)
	case *services.ControlEvent_TriggerDaemonUpdate:
		handleTriggerDaemonUpdate(ctx, ev, respond)
	case *services.ControlEvent_ScanServerPlugins:
		handleScanServerPlugins(ev, respond)
	case *services.ControlEvent_SyncServerModules:
		handleSyncServerModules(ev, respond)
	case *services.ControlEvent_PutModuleChunk:
		handlePutModuleChunk(ev, respond)
	default:
		respond(false, "unsupported control event", nil)
	}
	return nil
}

func buildAuthHeaders(nodeID, privateKey string) (map[string]string, error) {
	ch, err := auth.CreateAuthChallenge(nodeID, privateKey)
	if err != nil {
		return nil, err
	}
	return map[string]string{
		"x-node-id": nodeID, "x-challenge": ch.Challenge, "x-signature": ch.Signature,
		"x-timestamp": strconvFormatInt(ch.Timestamp), "x-daemon-version": version.Version,
	}, nil
}

func strconvFormatInt(v int64) string {
	return strconv.FormatInt(v, 10)
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// collectHardwareInfo gathers node hardware details for RPC telemetry.
func collectHardwareInfo() (*cloudv2.DetectedHardware, error) {
	hw := monitor.CollectDetectedHardware()
	if hw == nil {
		hw = &cloudv2.DetectedHardware{}
	}
	return hw, nil
}
