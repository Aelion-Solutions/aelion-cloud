// fleetnotify.go seams pushFleetNotifyToProxies
// (backend/services/aero/fleet-notify.ts) for the servers domain: a
// fire-and-forget aero_fleet_notify dispatch to same-owner running
// Velocity/Bungee proxies on server create/delete/status-change.
// internal/services/aero.Service implements this interface structurally
// (servers cannot import aero - aero imports servers for create-from-Aero).
package servers

import "context"

// FleetNotifyEvent ports FleetNotifyEventInput.
type FleetNotifyEvent struct {
	ID        string
	Name      string
	Status    string
	GroupID   *string
	GroupName *string
	OwnerID   *string
}

// FleetNotifier seams pushFleetNotifyToProxies. Implementations must be
// fire-and-forget (matching the TS `void ...Async(event).catch(...)`
// pattern) so callers never block on it.
type FleetNotifier interface {
	PushFleetNotify(ctx context.Context, event FleetNotifyEvent)
}

// NopFleetNotifier is the default FleetNotifier (no-op).
type NopFleetNotifier struct{}

func (NopFleetNotifier) PushFleetNotify(context.Context, FleetNotifyEvent) {}
