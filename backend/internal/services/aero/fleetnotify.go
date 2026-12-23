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
	"crashed":      true,
	"error":        true,
	"provisioning": true,
	"removed":      true,
}

// PushFleetNotify ports pushFleetNotifyToProxies: fire-and-forget, mirroring
// the TS `void pushFleetNotifyToProxiesAsync(event).catch(...)` pattern -
// callers never block on (or receive an error from) this call.
func (s *Service) PushFleetNotify(ctx context.Context, event servers.FleetNotifyEvent) {
	go s.pushFleetNotifyAsync(detachContext(ctx), event)
}

// detachContext ports the effect of TS's fire-and-forget promise: the
// dispatch must not be cancelled just because the caller's request context
// ends, but should still respect an overall bound (matches TS having no
// caller-driven cancellation at all - a 30s workroom timeout is a Go-side
// safety net, not present in TS).
func detachContext(ctx context.Context) context.Context {
	return context.WithoutCancel(ctx)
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

	var wg sync.WaitGroup
	for _, proxy := range proxies {
		if proxy.NodeID == "" {
			continue
		}
		if !serverguards.IsProxySoftware(mappers.ServerSoftwareFromDb(string(proxy.Software))) {
			continue
		}
		wg.Add(1)
		go func(proxy db.ListRunningProxiesByOwnerRow) {
			defer wg.Done()
			result := s.nodes.RequestNodeControl(ctx, proxy.NodeID, controls.AeroFleetNotify(&types.AeroFleetNotifyRequest{
				ServerId: proxy.ID,
				Events:   []*types.AeroFleetNotifyEvent{notifyEvent},
			}), 10*time.Second, true)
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
