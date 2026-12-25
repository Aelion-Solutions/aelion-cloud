// Package topology ports backend/services/topology/*: server_relations
// (proxy parent -> backend child edges) CRUD and syncProxyBackends (push the
// full backend registry to a proxy's daemon via UpdateProxyBackends).
//
// Scope note (phase 3c): Velocity forwarding-secret exchange and
// server.properties rewriting (enableProxyModeOnServer /
// disableProxyModeOnServer in the TS proxy-mode service) are phase-3d/Aero
// concerns - see the ProxyModeConfigurer seam below (no-op default).
// Group-serverConfig plumbing (ensureChildLinkedToGroupProxy) is a
// groups-domain concern and out of scope here.
package topology

import (
	"context"
	"log/slog"
	"sync"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ProxyModeConfigurer seams enableProxyModeOnServer/disableProxyModeOnServer
// (TODO(aero): implement using the Aero config/forwarding-secret
// services once ported).
type ProxyModeConfigurer interface {
	Enable(ctx context.Context, childServerID, proxyServerID string) error
	Disable(ctx context.Context, childServerID string) error
}

// NopProxyModeConfigurer is the default ProxyModeConfigurer (no-op).
type NopProxyModeConfigurer struct{}

func (NopProxyModeConfigurer) Enable(context.Context, string, string) error { return nil }
func (NopProxyModeConfigurer) Disable(context.Context, string) error        { return nil }

type proxySyncOutcome struct {
	res SyncResult
	err *common.ServiceError
}

type proxySyncSlot struct {
	dirty       bool
	nextWaiters []chan proxySyncOutcome
}

// Service implements the topology domain. It also satisfies
// internal/services/servers.TopologySyncer structurally (SyncProxyBackends /
// SyncProxiesForChild have matching signatures) so it can be wired into
// servers.Events without an import cycle.
type Service struct {
	q         *db.Queries
	nodes     *nodes.Manager
	proxyMode ProxyModeConfigurer
	log       *slog.Logger

	syncMu    sync.Mutex
	syncSlots map[string]*proxySyncSlot
}

func NewService(q *db.Queries, nodeManager *nodes.Manager, proxyMode ProxyModeConfigurer) *Service {
	if proxyMode == nil {
		proxyMode = NopProxyModeConfigurer{}
	}
	return &Service{
		q:         q,
		nodes:     nodeManager,
		proxyMode: proxyMode,
		log:       applog.With("topology"),
		syncSlots: make(map[string]*proxySyncSlot),
	}
}
