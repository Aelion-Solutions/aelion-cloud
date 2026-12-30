// Package daemonservice ports backend/rpc/daemon-service.ts: the
// DaemonService bidi Session handler (generation-aware session lifecycle,
// serialized inbound event dispatch with immediate control_response handling)
// and RotateDaemonKeys.
package daemonservice

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonauth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// NodeConnectSyncFallback ports NODE_CONNECT_SYNC_FALLBACK_MS.
const NodeConnectSyncFallback = 2 * time.Second

const (
	heartbeatQueueCapacity   = 4
	telemetryQueueCapacity   = 2048
	businessQueueCapacity    = 4096
	slowEventQueueCapacity   = 64
	maxOutboundControlQueue  = 1024
	maxConcurrentSlowEvents  = 8
	maxConcurrentSftpTouches = 8
	slowEventHandlerTimeout  = 2 * time.Minute
	telemetryDropLogInterval = 10 * time.Second
)

// Handler implements cloudv2connect.DaemonServiceHandler.
type Handler struct {
	registry   sessionregistry.Registry
	manager    *nodes.Manager
	heartbeats *heartbeats.Cache
	events     events.Events
	q          *db.Queries
	secrets    *secrets.Manager
	settings   *settings.Service
	log        *slog.Logger

	sftpLogins SftpLoginTouch
	sftpSem    chan struct{}

	mu                  sync.Mutex
	pendingConnectSync  map[string]bool
	connectSyncInFlight map[string]bool
	hbPersistInFlight   map[string]bool
}

func New(
	registry sessionregistry.Registry,
	manager *nodes.Manager,
	hbCache *heartbeats.Cache,
	ev events.Events,
	st *store.Store,
	secretsMgr *secrets.Manager,
	settingsSvc *settings.Service,
) *Handler {
	if ev == nil {
		ev = events.Nop{}
	}
	return &Handler{
		registry:            registry,
		manager:             manager,
		heartbeats:          hbCache,
		events:              ev,
		q:                   st.Queries,
		secrets:             secretsMgr,
		settings:            settingsSvc,
		log:                 applog.With("rpc"),
		sftpSem:             make(chan struct{}, maxConcurrentSftpTouches),
		pendingConnectSync:  map[string]bool{},
		connectSyncInFlight: map[string]bool{},
		hbPersistInFlight:   map[string]bool{},
	}
}

// SftpLoginTouch records a successful SFTP password login.
type SftpLoginTouch interface {
	TouchLastUsed(ctx context.Context, nodeID, username string)
}

func (h *Handler) SetSftpLogins(t SftpLoginTouch) {
	h.sftpLogins = t
}

// SetEvents swaps the event sink (phases 3/4 provide the real implementation).
func (h *Handler) SetEvents(ev events.Events) {
	if ev == nil {
		ev = events.Nop{}
	}
	h.events = ev
}

// ---- outbound control queue (ports ControlEventQueue) ----

type controlQueue struct {
	mu     sync.Mutex
	items  []*services.ControlEvent
	closed bool
	notify chan struct{}
}

func newControlQueue() *controlQueue {
	return &controlQueue{notify: make(chan struct{}, 1)}
}

func (q *controlQueue) push(event *services.ControlEvent) error {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return errors.New("node session closed")
	}
	if len(q.items) >= maxOutboundControlQueue {
		q.mu.Unlock()
		return errors.New("node outbound control queue full")
	}
	q.items = append(q.items, event)
	q.mu.Unlock()
	select {
	case q.notify <- struct{}{}:
	default:
	}
	return nil
}

func (q *controlQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	select {
	case q.notify <- struct{}{}:
	default:
	}
}

// take blocks until an event is available or the queue closes / ctx ends.
func (q *controlQueue) take(ctx context.Context) (*services.ControlEvent, bool) {
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			event := q.items[0]
			q.items[0] = nil
			q.items = q.items[1:]
			if len(q.items) == 0 {
				q.items = nil
			}
			q.mu.Unlock()
			return event, true
		}
		closed := q.closed
		q.mu.Unlock()
		if closed {
			return nil, false
		}
		select {
		case <-ctx.Done():
			return nil, false
		case <-q.notify:
		}
	}
}

// eventQueue is a thread-safe inbound event queue. When maxItems > 0 and
// dropOldest is true, pushing past capacity evicts the oldest queued event so
// fast producers (e.g. console floods or heartbeats) never block stream reads
// or grow RAM without bound.
type eventQueue struct {
	mu         sync.Mutex
	items      []*services.DaemonEvent
	maxItems   int
	dropOldest bool
	dropped    uint64
	closed     bool
	notify     chan struct{}
}

func newBoundedEventQueue(maxItems int, dropOldest bool) *eventQueue {
	return &eventQueue{
		maxItems:   maxItems,
		dropOldest: dropOldest,
		notify:     make(chan struct{}, 1),
	}
}

func (q *eventQueue) push(event *services.DaemonEvent) bool {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return false
	}
	dropped := false
	if q.maxItems > 0 && len(q.items) >= q.maxItems {
		if q.dropOldest {
			q.items[0] = nil
			q.items = q.items[1:]
			q.dropped++
			dropped = true
		} else {
			q.dropped++
			q.mu.Unlock()
			return true
		}
	}
	q.items = append(q.items, event)
	q.mu.Unlock()
	select {
	case q.notify <- struct{}{}:
	default:
	}
	return dropped
}

func (q *eventQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	select {
	case q.notify <- struct{}{}:
	default:
	}
}

// take blocks until an event is available; returns false once closed and drained.
func (q *eventQueue) take() (*services.DaemonEvent, bool) {
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			event := q.items[0]
			q.items[0] = nil
			q.items = q.items[1:]
			if len(q.items) == 0 {
				q.items = nil
			}
			q.mu.Unlock()
			return event, true
		}
		closed := q.closed
		q.mu.Unlock()
		if closed {
			return nil, false
		}
		<-q.notify
	}
}

// ---- node connect sync (ports runNodeConnectSync / onNodeConnect) ----

func (h *Handler) onNodeConnect(nodeID, daemonVersion string, generation uint64) {
	if curGen, ok := h.registry.Generation(nodeID); !ok || curGen != generation {
		return
	}
	h.manager.RegisterNode(nodeID)
	h.manager.SetDaemonVersion(nodeID, daemonVersion)
	h.mu.Lock()
	h.pendingConnectSync[nodeID] = true
	h.mu.Unlock()
	go h.runNodeConnectSync(nodeID)
	time.AfterFunc(NodeConnectSyncFallback, func() {
		if curGen, ok := h.registry.Generation(nodeID); !ok || curGen != generation {
			return
		}
		h.runNodeConnectSync(nodeID)
	})
}

func (h *Handler) runNodeConnectSync(nodeID string) {
	h.mu.Lock()
	if !h.pendingConnectSync[nodeID] || h.connectSyncInFlight[nodeID] {
		h.mu.Unlock()
		return
	}
	hb := h.heartbeats.Get(nodeID)
	if hb == nil {
		h.mu.Unlock()
		return
	}
	delete(h.pendingConnectSync, nodeID)
	h.connectSyncInFlight[nodeID] = true
	h.mu.Unlock()

	syncCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	err := h.events.OnNodeConnectSync(syncCtx, nodeID, hb.RunningServers)
	cancel()

	h.mu.Lock()
	delete(h.connectSyncInFlight, nodeID)
	if err != nil {
		// Re-queue: the next heartbeat retries the sync.
		h.pendingConnectSync[nodeID] = true
	}
	h.mu.Unlock()
	if err != nil {
		h.log.Error("Node connect sync failed", "source", "rpc", "nodeId", nodeID, "error", err)
	}
}

func (h *Handler) onNodeDisconnect(nodeID string, generation uint64) {
	if !h.manager.UnregisterNode(nodeID, &generation) {
		return
	}
	h.heartbeats.Delete(nodeID)
	h.mu.Lock()
	delete(h.pendingConnectSync, nodeID)
	h.mu.Unlock()
}

func buildHeartbeatSnapshot(nodeID string, hb *types.NodeHeartbeat, now time.Time) *heartbeats.Snapshot {
	snapshot := &heartbeats.Snapshot{
		NodeID:          nodeID,
		Timestamp:       now,
		RunningServers:  append([]string{}, hb.GetRunningServers()...),
		StartingServers: append([]string{}, hb.GetStartingServers()...),
		Reconnected:     hb.GetReconnected(),
	}
	if allocated := hb.GetAllocatedResources(); allocated != nil {
		snapshot.Allocated = heartbeats.Resources{
			Memory: allocated.GetMemory(),
			Cpu:    allocated.GetCpu(),
			Disk:   allocated.GetDisk(),
		}
	}
	if total := hb.GetResources(); total != nil {
		snapshot.Total = heartbeats.Resources{
			Memory: total.GetMemory(),
			Cpu:    total.GetCpu(),
			Disk:   total.GetDisk(),
		}
	}
	if ip := hb.GetPublicIp(); ip != "" {
		snapshot.PublicIP = ip
	}
	if sftp := hb.GetSftp(); sftp != nil {
		snapshot.SFTPEnabled = sftp.GetEnabled()
		snapshot.SFTPListening = sftp.GetListening()
		snapshot.SFTPPort = sftp.GetPort()
		snapshot.SFTPFingerprint = sftp.GetHostKeyFingerprint()
	}
	return snapshot
}

func (h *Handler) persistHeartbeatAsync(nodeID string, now time.Time, hb *types.NodeHeartbeat) {
	h.mu.Lock()
	if h.hbPersistInFlight == nil {
		h.hbPersistInFlight = map[string]bool{}
	}
	if h.hbPersistInFlight[nodeID] {
		h.mu.Unlock()
		return
	}
	h.hbPersistInFlight[nodeID] = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.hbPersistInFlight, nodeID)
		h.mu.Unlock()
	}()

	total := hb.GetResources()
	bgCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.q.UpdateNodeLastHeartbeat(bgCtx, db.UpdateNodeLastHeartbeatParams{ID: nodeID, LastHeartbeat: &now}); err != nil {
		h.log.Error("Failed to update node heartbeat:", "source", "rpc", "nodeId", nodeID, "error", err)
		return
	}
	if total == nil {
		return
	}
	params := db.UpdateNodeResourceTotalsParams{NodeID: nodeID}
	hasTotals := false
	if total.GetCpu() > 0 {
		cpu := total.GetCpu()
		params.TotalCpuCores = &cpu
		hasTotals = true
	}
	if total.GetMemory() > 0 {
		memory := total.GetMemory()
		params.TotalMemoryMb = &memory
		hasTotals = true
	}
	if total.GetDisk() > 0 {
		disk := int64(total.GetDisk())
		params.TotalDiskMb = &disk
		hasTotals = true
	}
	if hasTotals {
		if err := h.q.UpdateNodeResourceTotals(bgCtx, params); err != nil {
			h.log.Error("Failed to update node heartbeat:", "source", "rpc", "nodeId", nodeID, "error", err)
		}
	}
}

func (h *Handler) handleHeartbeatEvent(ctx context.Context, nodeID string, hb *types.NodeHeartbeat) {
	now := time.Now()
	snapshot := buildHeartbeatSnapshot(nodeID, hb, now)
	// The connect sync waits for the cache and then reads the manager's copy.
	h.manager.UpdateHeartbeat(nodeID, snapshot)
	h.heartbeats.Set(snapshot)
	go h.runNodeConnectSync(nodeID)
	// Booking (allocated*) stays panel-authoritative via reserve/release/sync.
	// Heartbeat may refresh capacity totals only.
	go h.persistHeartbeatAsync(nodeID, now, hb)
	h.events.OnHeartbeat(ctx, nodeID, hb, now)
}

func buildUpsertHardwareParams(nodeID, daemonVersion string, hardware *types.DetectedHardware) db.UpsertNodeHardwareParams {
	params := db.UpsertNodeHardwareParams{ID: store.NewID(), NodeID: nodeID}
	if cpu := hardware.GetCpu(); cpu != nil {
		if model := cpu.GetModel(); model != "" {
			params.CpuModel = &model
		}
		if arch := cpu.GetArchitecture(); arch != "" {
			params.Architecture = &arch
		}
		cores, threads, speed := cpu.GetCores(), cpu.GetThreads(), cpu.GetSpeed()
		params.CpuCores = &cores
		params.CpuThreads = &threads
		params.CpuFrequencyMhz = &speed
	}
	if memory := hardware.GetMemory(); memory != nil {
		total, available := memory.GetTotal(), memory.GetAvailable()
		params.TotalMemoryMb = &total
		params.AvailableMemoryMb = &available
	}
	if storage := hardware.GetStorage(); storage != nil {
		total, available := int64(storage.GetTotal()), int64(storage.GetAvailable())
		params.TotalDiskMb = &total
		params.AvailableDiskMb = &available
		params.DiskType = storage.Type
	}
	if system := hardware.GetSystem(); system != nil {
		if osName := system.GetOs(); osName != "" {
			params.Platform = &osName
		}
		if kernel := system.GetKernel(); kernel != "" {
			params.PlatformVersion = &kernel
		}
		if hostname := system.GetHostname(); hostname != "" {
			params.Hostname = &hostname
		}
	}
	if daemonVersion != "" {
		params.DaemonVersion = &daemonVersion
	}
	return params
}

func (h *Handler) handleHardwareUpdateEvent(ctx context.Context, dctx *daemonauth.Context, hardware *types.DetectedHardware) {
	nodeID := dctx.NodeID
	h.manager.UpdateHardwareSnapshot(nodeID, hardware)
	params := buildUpsertHardwareParams(nodeID, dctx.DaemonVersion, hardware)
	if err := h.q.UpsertNodeHardware(ctx, params); err != nil {
		h.log.Error("Failed to update node hardware:", "source", "rpc", "nodeId", nodeID, "error", err)
		return
	}
	// Host inventory belongs in node_hardware only. Do not overwrite
	// node_resources totals (allocation capacity from create/daemon config).
	h.events.OnHardwareUpdate(ctx, nodeID, hardware)
	h.events.OnNodeUpdated(ctx, nodeID)
}

// HandleDaemonEvent ports handleDaemonEvent (exported for tests).
func (h *Handler) HandleDaemonEvent(ctx context.Context, dctx *daemonauth.Context, event *services.DaemonEvent) {
	nodeID := dctx.NodeID
	h.registry.HandleDaemonEvent(nodeID, event)

	switch ev := event.GetEvent().(type) {
	case *services.DaemonEvent_ControlResponse:
		return
	case *services.DaemonEvent_Heartbeat:
		h.handleHeartbeatEvent(ctx, nodeID, ev.Heartbeat)
	case *services.DaemonEvent_ServerStatusChanged:
		h.events.OnServerStatusChanged(ctx, nodeID, ev.ServerStatusChanged)
	case *services.DaemonEvent_ServerStats:
		h.events.OnServerStats(ctx, nodeID, ev.ServerStats)
	case *services.DaemonEvent_ConsoleOutput:
		h.events.OnConsoleOutput(ctx, nodeID, ev.ConsoleOutput)
	case *services.DaemonEvent_ConsoleOutputBatch:
		h.events.OnConsoleOutputBatch(ctx, nodeID, ev.ConsoleOutputBatch)
	case *services.DaemonEvent_ProvisionProgress:
		h.events.OnProvisionProgress(ctx, nodeID, ev.ProvisionProgress)
	case *services.DaemonEvent_TemplateSyncProgress:
		h.events.OnTemplateSyncProgress(ctx, nodeID, ev.TemplateSyncProgress)
	case *services.DaemonEvent_TemplateApplyProgress:
		h.events.OnTemplateApplyProgress(ctx, nodeID, ev.TemplateApplyProgress)
	case *services.DaemonEvent_SftpLogin:
		if h.sftpLogins != nil && ev.SftpLogin != nil {
			username := ev.SftpLogin.GetUsername()
			if h.sftpSem != nil {
				select {
				case h.sftpSem <- struct{}{}:
					go func() {
						defer func() { <-h.sftpSem }()
						touchCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
						defer cancel()
						h.sftpLogins.TouchLastUsed(touchCtx, nodeID, username)
					}()
				default:
				}
			} else {
				touchCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				h.sftpLogins.TouchLastUsed(touchCtx, nodeID, username)
			}
		}
	case *services.DaemonEvent_HardwareUpdate:
		h.handleHardwareUpdateEvent(ctx, dctx, ev.HardwareUpdate)
	}
}

func isSlowLifecycleEvent(event *services.DaemonEvent) bool {
	switch ev := event.GetEvent().(type) {
	case *services.DaemonEvent_ProvisionProgress:
		stage := strings.ToLower(strings.TrimSpace(ev.ProvisionProgress.GetStage()))
		return stage == "complete" || stage == "error"
	case *services.DaemonEvent_TemplateSyncProgress:
		stage := strings.ToLower(strings.TrimSpace(ev.TemplateSyncProgress.GetStage()))
		return stage == "complete" || stage == "error" || stage == "failed"
	default:
		return false
	}
}

func isTelemetryEvent(event *services.DaemonEvent) bool {
	switch event.GetEvent().(type) {
	case *services.DaemonEvent_ConsoleOutput,
		*services.DaemonEvent_ConsoleOutputBatch,
		*services.DaemonEvent_ServerStats:
		return true
	default:
		return false
	}
}

func (h *Handler) startQueueWorker(workerCtx context.Context, q *eventQueue, dctx *daemonauth.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			event, ok := q.take()
			if !ok {
				return
			}
			h.HandleDaemonEvent(workerCtx, dctx, event)
		}
	}()
	return done
}

func (h *Handler) dispatchSlowEvent(dctx *daemonauth.Context, event *services.DaemonEvent, slowCh chan *services.DaemonEvent) {
	select {
	case slowCh <- event:
	default:
		h.log.Warn("Daemon slow lifecycle event queue full; dropping event",
			"source", "rpc", "nodeId", dctx.NodeID, "capacity", cap(slowCh))
	}
}

func (h *Handler) startSlowEventPool(workerCtx context.Context, dctx *daemonauth.Context, slowCh <-chan *services.DaemonEvent) *sync.WaitGroup {
	var wg sync.WaitGroup
	for i := 0; i < maxConcurrentSlowEvents; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for event := range slowCh {
				evCtx, cancel := context.WithTimeout(workerCtx, slowEventHandlerTimeout)
				h.HandleDaemonEvent(evCtx, dctx, event)
				cancel()
			}
		}()
	}
	return &wg
}

func (h *Handler) runSessionInbound(
	ctx context.Context,
	dctx *daemonauth.Context,
	stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent],
	disconnect func(),
) {
	// Separate inbound lanes eliminate head-of-line blocking:
	//   - ControlResponse: inline (instant correlation resolution)
	//   - Heartbeat: dedicated latest-wins priority lane (never blocked by console/provision/sync)
	//   - Telemetry (ConsoleOutput/Batch/ServerStats): bounded drop-oldest lane
	//   - Slow terminal Provision/TemplateSync events: bounded async worker pool
	//   - Other lifecycle events: bounded business lane
	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	defer cancelWorkers()

	heartbeatQ := newBoundedEventQueue(heartbeatQueueCapacity, true)
	telemetryQ := newBoundedEventQueue(telemetryQueueCapacity, true)
	businessQ := newBoundedEventQueue(businessQueueCapacity, false)
	slowCh := make(chan *services.DaemonEvent, slowEventQueueCapacity)

	heartbeatDone := h.startQueueWorker(workerCtx, heartbeatQ, dctx)
	telemetryDone := h.startQueueWorker(workerCtx, telemetryQ, dctx)
	businessDone := h.startQueueWorker(workerCtx, businessQ, dctx)
	slowWG := h.startSlowEventPool(workerCtx, dctx, slowCh)

	var lastTelemetryDropLog time.Time

	for {
		event, err := stream.Receive()
		if err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil && connect.CodeOf(err) != connect.CodeCanceled {
				h.log.Error("Daemon session read error", "source", "rpc", "nodeId", dctx.NodeID, "error", err)
			}
			break
		}
		switch event.GetEvent().(type) {
		case *services.DaemonEvent_ControlResponse:
			h.HandleDaemonEvent(ctx, dctx, event)
		case *services.DaemonEvent_Heartbeat:
			heartbeatQ.push(event)
		default:
			if isTelemetryEvent(event) {
				if telemetryQ.push(event) && time.Since(lastTelemetryDropLog) >= telemetryDropLogInterval {
					lastTelemetryDropLog = time.Now()
					h.log.Warn("Daemon telemetry queue full; dropping oldest telemetry event",
						"source", "rpc", "nodeId", dctx.NodeID, "capacity", telemetryQueueCapacity)
				}
				continue
			}
			if isSlowLifecycleEvent(event) {
				h.dispatchSlowEvent(dctx, event, slowCh)
				continue
			}
			if businessQ.push(event) {
				h.log.Warn("Daemon business event queue full; dropping event",
					"source", "rpc", "nodeId", dctx.NodeID, "capacity", businessQueueCapacity)
			}
		}
	}

	// Disconnect immediately before draining worker queues so any in-flight
	// business/slow handler calling RequestNodeControl wakes immediately
	// instead of deadlocking for 30s waiting on a dead stream.
	disconnect()
	cancelWorkers()
	heartbeatQ.close()
	telemetryQ.close()
	businessQ.close()
	close(slowCh)
	<-heartbeatDone
	<-telemetryDone
	<-businessDone
	slowWG.Wait()
}

// Session ports daemonServiceHandlers.session.
func (h *Handler) Session(ctx context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
	dctx, err := daemonauth.FromContext(ctx)
	if err != nil {
		return err
	}
	nodeID := dctx.NodeID
	outbound := newControlQueue()

	generation := h.registry.Register(nodeID, outbound.push, outbound.close)
	// A session that was replaced before it closed leaves its last heartbeat
	// behind. The connect sync must wait for one from this session.
	h.heartbeats.Delete(nodeID)

	h.log.Info(fmt.Sprintf("Daemon RPC session opened: %s", nodeID), "source", "rpc", "nodeId", nodeID, "generation", generation)
	go h.onNodeConnect(nodeID, dctx.DaemonVersion, generation)

	var disconnectOnce sync.Once
	disconnect := func() {
		disconnectOnce.Do(func() {
			outbound.close()
			h.onNodeDisconnect(nodeID, generation)
			h.log.Info(fmt.Sprintf("Daemon RPC session closed: %s", nodeID), "source", "rpc", "nodeId", nodeID, "generation", generation)
		})
	}

	// Keep reading the inbound stream even while business handlers run.
	// control_responses are handled inline to resolve pending correlated
	// requests; other events are serialized through businessCh.
	go h.runSessionInbound(ctx, dctx, stream, disconnect)

	for {
		event, ok := outbound.take(ctx)
		if !ok {
			break
		}
		if err := stream.Send(event); err != nil {
			break
		}
	}

	// Run generation-safe disconnect immediately before returning so server-initiated
	// close (ForceOffline, RevokeConnection, superseded Register, or shutdown) never
	// deadlocks waiting on a half-open stream.Receive(). Returning closes the HTTP/2
	// stream (END_STREAM/RST_STREAM), which unblocks the reader goroutine cleanly.
	disconnect()
	return nil
}

func validateRSAPublicKeyPEM(raw string) bool {
	block, _ := pem.Decode([]byte(raw))
	if block == nil || block.Type != "PUBLIC KEY" {
		return false
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return false
	}
	rsaKey, ok := parsed.(*rsa.PublicKey)
	return ok && rsaKey.N.BitLen() >= 2048
}

// RotateDaemonKeys ports daemonServiceHandlers.rotateDaemonKeys.
func (h *Handler) RotateDaemonKeys(ctx context.Context, req *connect.Request[services.RotateDaemonKeysRequest]) (*connect.Response[services.RotateDaemonKeysResponse], error) {
	dctx, err := daemonauth.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	nodeID := dctx.NodeID
	newPublicKey := req.Msg.GetNewPublicKey()

	if !validateRSAPublicKeyPEM(newPublicKey) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid public key format"))
	}

	node, err := h.q.GetNodeByID(ctx, nodeID)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("node not found or not registered"))
	}
	security, err := h.q.GetNodeSecurityByNodeID(ctx, nodeID)
	if err != nil || !security.IsRegistered {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("node not found or not registered"))
	}

	if !h.secrets.HasMasterSecret() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("server not properly initialized"))
	}
	masterSecret, err := h.secrets.MasterSecret()
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("server not properly initialized"))
	}

	backendPublicKey, backendPrivateKey, err := secrets.GenerateNodeKeyPair()
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	encryptedPrivateKey, err := secrets.EncryptNodePrivateKey(backendPrivateKey, masterSecret, nodeID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	rotationDays := h.settings.GetNumber(ctx, "node.keyRotationDays", 90)
	now := time.Now()
	keyRotationDue := now.Add(time.Duration(rotationDays) * 24 * time.Hour)
	fingerprint := secrets.KeyFingerprint(newPublicKey)

	if err := h.q.RotateNodeSecurityKeys(ctx, db.RotateNodeSecurityKeysParams{
		NodeID:            nodeID,
		PublicKey:         &newPublicKey,
		BackendPublicKey:  &backendPublicKey,
		BackendPrivateKey: &encryptedPrivateKey,
		KeyFingerprint:    &fingerprint,
		KeyCreatedAt:      &now,
		KeyRotationDue:    &keyRotationDue,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, errors.New("node not found or not registered"))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	h.log.Info(fmt.Sprintf("Keys rotated for node via RPC: %s (%s)", node.Name, nodeID))

	return connect.NewResponse(&services.RotateDaemonKeysResponse{
		BackendPublicKey: backendPublicKey,
		KeyRotationDueAt: keyRotationDue.UTC().Format("2006-01-02T15:04:05.000Z"),
	}), nil
}
