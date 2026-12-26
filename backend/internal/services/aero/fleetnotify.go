// fleetnotify.go ports backend/services/aero/fleet-notify.ts: panel ->
// daemon -> Aero POST /v1/fleet-notify on same-owner running proxies.
// Implements servers.FleetNotifier.
package aero

import (
	"context"
	"strings"
	"sync"
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// notifyStatuses ports NOTIFY_STATUSES.
var notifyStatuses = map[string]bool{
	"starting":     true,
	"running":      true,
	"stopping":     true,
	"stopped":      true,
	"restarting":   true,
	"draining":     true,
	"crashed":      true,
	"error":        true,
	"provisioning": true,
	"removed":      true,
}

const (
	fleetNotifyTimeout           = 30 * time.Second
	fleetNotifyRPCTimeout        = 10 * time.Second
	maxConcurrentFleetNotifies   = 32
	maxConcurrentProxyDispatches = 8
)

var fleetNotifySem = make(chan struct{}, maxConcurrentFleetNotifies)

// PushFleetNotify ports pushFleetNotifyToProxies: fire-and-forget, mirroring
// the TS `void pushFleetNotifyToProxiesAsync(event).catch(...)` pattern -
// callers never block on (or receive an error from) this call, while total
// in-flight goroutines and duration stay strictly bounded.
func (s *Service) PushFleetNotify(ctx context.Context, event servers.FleetNotifyEvent) {
	if s == nil {
		return
	}
	if event.OwnerID != nil && strings.TrimSpace(*event.OwnerID) != "" {
		s.InvalidateFleetCache(strings.TrimSpace(*event.OwnerID))
	} else {
		s.InvalidateAllFleetCache()
	}
	select {
	case fleetNotifySem <- struct{}{}:
	default:
		if s.log != nil {
			safeID := strings.ReplaceAll(strings.ReplaceAll(event.ID, "\r", ""), "\n", "")
			safeStatus := strings.ReplaceAll(strings.ReplaceAll(event.Status, "\r", ""), "\n", "")
			s.log.Warn("Dropping fleet notify: concurrency limit reached", "serverId", safeID, "status", safeStatus)
		}
		return
	}
	notifyCtx, cancel := detachContext(ctx)
	go func() {
		defer func() { <-fleetNotifySem }()
		defer cancel()
		s.pushFleetNotifyAsync(notifyCtx, event)
	}()
}

// detachContext ports the effect of TS's fire-and-forget promise: the
// dispatch must not be cancelled just because the caller's request context
// ends, while enforcing a 30s upper bound so background calls cannot hang.
func detachContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(context.WithoutCancel(ctx), fleetNotifyTimeout)
}

func (s *Service) pushFleetNotifyAsync(ctx context.Context, event servers.FleetNotifyEvent) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Warn("Fleet notify push failed", "serverId", event.ID, "error", r)
		}
	}()

	status := strings.ToLower(strings.TrimSpace(event.Status))
	if !notifyStatuses[status] {
		return
	}
	id := strings.TrimSpace(event.ID)
	if id == "" {
		return
	}
	name := strings.TrimSpace(event.Name)
	if name == "" {
		name = id
	}

	var ownerID string
	if event.OwnerID != nil {
		ownerID = strings.TrimSpace(*event.OwnerID)
	}
	if ownerID == "" {
		row, err := s.q.GetAeroActorByID(ctx, id)
		if err == nil && row.OwnerID != nil {
			ownerID = strings.TrimSpace(*row.OwnerID)
		}
	}
	if ownerID == "" {
		return
	}

	proxies, err := s.q.ListRunningProxiesByOwner(ctx, &ownerID)
	if err != nil {
		s.log.Warn("Fleet notify push failed", "serverId", id, "error", err)
		return
	}

	notifyEvent := &types.AeroFleetNotifyEvent{
		Id:     id,
		Name:   name,
		Status: status,
	}
	if event.GroupID != nil {
		notifyEvent.GroupId = strings.TrimSpace(*event.GroupID)
	}
	if event.GroupName != nil {
		notifyEvent.GroupName = strings.TrimSpace(*event.GroupName)
	}

	proxySem := make(chan struct{}, maxConcurrentProxyDispatches)
	var wg sync.WaitGroup
	for _, proxy := range proxies {
		if proxy.NodeID == "" {
			continue
		}
		if !serverguards.IsProxySoftware(mappers.ServerSoftwareFromDb(string(proxy.Software))) {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case proxySem <- struct{}{}:
		}
		if ctx.Err() != nil {
			<-proxySem
			break
		}
		wg.Add(1)
		go func(proxy db.ListRunningProxiesByOwnerRow) {
			defer wg.Done()
			defer func() { <-proxySem }()
			rpcCtx, rpcCancel := context.WithTimeout(ctx, fleetNotifyRPCTimeout)
			defer rpcCancel()
			result := s.nodes.RequestNodeControl(rpcCtx, proxy.NodeID, controls.AeroFleetNotify(&types.AeroFleetNotifyRequest{
				ServerId: proxy.ID,
				Events:   []*types.AeroFleetNotifyEvent{notifyEvent},
			}), fleetNotifyRPCTimeout, true)
			if result == nil || !result.Success {
				errMsg := ""
				if result != nil {
					errMsg = result.Error
				}
				s.log.Debug("Fleet notify control failed", "proxyId", proxy.ID, "error", errMsg)
			}
		}(proxy)
	}
	wg.Wait()
}

// StatusEnumToNotifyWire ports statusEnumToNotifyWire.
func StatusEnumToNotifyWire(status types.ServerStatus) string {
	return mappers.ServerStatusToJSON(status)
}
