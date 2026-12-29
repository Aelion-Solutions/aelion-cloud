package nodes

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// DrainPhase describes the current node maintenance drain lifecycle phase.
type DrainPhase string

const (
	DrainPhaseIdle     DrainPhase = "idle"
	DrainPhaseCordoned DrainPhase = "cordoned"
	DrainPhaseDraining DrainPhase = "draining"
	DrainPhaseBlocked  DrainPhase = "blocked"
	DrainPhaseDrained  DrainPhase = "drained"

	defaultNodeDrainGraceSec = 60
	nodeDrainPollInterval    = 2 * time.Second
)

// DrainOptions configures an active node maintenance drain.
type DrainOptions struct {
	Reason              string
	StopStandalone      bool
	GraceTimeoutSeconds int
	// Sync runs the evacuation pass synchronously (used in unit tests).
	Sync bool
}

// BlockingStandaloneServer reports a stateful standalone server preventing a
// draining node from reaching zero servers.
type BlockingStandaloneServer struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Status         string `json:"status"`
	CurrentPlayers int32  `json:"currentPlayers"`
}

// DrainStatus is returned by GET /api/nodes/{id}/drain-status and POST /api/nodes/{id}/drain.
type DrainStatus struct {
	NodeID             string                     `json:"nodeId"`
	NodeName           string                     `json:"nodeName"`
	IsDraining         bool                       `json:"isDraining"`
	Phase              DrainPhase                 `json:"phase"`
	RemainingServers   int                        `json:"remainingServers"`
	RemainingPlayers   int32                      `json:"remainingPlayers"`
	BlockingStandalone []BlockingStandaloneServer `json:"blockingStandalone"`
	DrainStartedAt     any                        `json:"drainStartedAt,omitempty"`
	DrainReason        any                        `json:"drainReason,omitempty"`
	Error              string                     `json:"error,omitempty"`
}

// Restrict removes details about servers that canSee rejects. The totals still
// count them, so a blocked drain stays explainable. Drain errors can quote server
// IDs and paths from the daemon, so they are replaced with a general message.
func (st *DrainStatus) Restrict(canSee func(serverID string) bool) {
	kept := make([]BlockingStandaloneServer, 0, len(st.BlockingStandalone))
	for _, srv := range st.BlockingStandalone {
		if canSee(srv.ID) {
			kept = append(kept, srv)
		}
	}
	st.BlockingStandalone = kept
	if st.Error != "" {
		st.Error = "Some servers could not be moved. Ask an administrator for details."
	}
}

// DrainEvacuator abstracts cross-domain evacuation operations (Aero fleet
// notifications, group replacement surge, player evacuation, ephemeral delete,
// and optional standalone graceful stop) without introducing package import cycles.
type DrainEvacuator interface {
	NotifyNodeServersDraining(ctx context.Context, nodeID string, srvs []db.Server)
	SurgeReplacementForGroupServer(ctx context.Context, srv db.Server) error
	EvacuatePlayers(ctx context.Context, srv db.Server) int
	DeleteEvacuatedGroupServer(ctx context.Context, srv db.Server) error
	StopStandaloneServer(ctx context.Context, srv db.Server) error
}

type activeNodeDrain struct {
	evacuating bool
	cordoned   bool
	lastError  string
	cancel     context.CancelFunc
}

func (s *Service) cancelActiveDrain(nodeID string) {
	s.drainMu.Lock()
	if st, ok := s.drains[nodeID]; ok {
		if st.cancel != nil {
			st.cancel()
		}
		delete(s.drains, nodeID)
	}
	s.drainMu.Unlock()
}

// Cordon marks a node as draining (blocking new server placements) without
// evacuating or stopping any running servers.
func (s *Service) Cordon(ctx context.Context, id, reason string) (*DrainResult, *common.ServiceError) {
	res, svcErr := s.StartDrain(ctx, id, reason)
	if svcErr != nil {
		return nil, svcErr
	}
	s.drainMu.Lock()
	if s.drains == nil {
		s.drains = make(map[string]*activeNodeDrain)
	}
	if prev, ok := s.drains[id]; ok && prev.cancel != nil {
		prev.cancel()
	}
	s.drains[id] = &activeNodeDrain{cordoned: true}
	s.drainMu.Unlock()
	return res, nil
}

// Drain cordons a node and actively evacuates ephemeral GROUP servers onto
// healthy nodes while preserving stateful STANDALONE servers (optionally
// stopping standalone servers when opts.StopStandalone is true).
func (s *Service) Drain(ctx context.Context, id string, opts DrainOptions, evac DrainEvacuator) (*DrainStatus, *common.ServiceError) {
	if _, svcErr := s.StartDrain(ctx, id, opts.Reason); svcErr != nil {
		return nil, svcErr
	}

	srvs, err := s.listNodeServers(ctx, id)
	if err != nil {
		return nil, common.Err("Failed to list servers on node", "FETCH_ERROR")
	}
	if evac != nil {
		evac.NotifyNodeServersDraining(ctx, id, srvs)
	}

	graceSec := opts.GraceTimeoutSeconds
	if graceSec <= 0 {
		graceSec = defaultNodeDrainGraceSec
	}
	opts.GraceTimeoutSeconds = graceSec

	s.drainMu.Lock()
	if s.drains == nil {
		s.drains = make(map[string]*activeNodeDrain)
	}
	if prev, ok := s.drains[id]; ok && prev.cancel != nil {
		prev.cancel()
	}
	drainCtx, cancel := context.WithTimeout(context.Background(), time.Duration(graceSec)*time.Second+2*time.Minute)
	state := &activeNodeDrain{evacuating: true, cancel: cancel}
	s.drains[id] = state
	s.drainMu.Unlock()

	if opts.Sync {
		s.runDrainEvacuation(drainCtx, id, opts, evac, state)
		cancel()
	} else {
		go func() {
			defer cancel()
			s.runDrainEvacuation(drainCtx, id, opts, evac, state)
		}()
	}

	return s.GetDrainStatus(ctx, id)
}

func (s *Service) runDrainEvacuation(ctx context.Context, nodeID string, opts DrainOptions, evac DrainEvacuator, state *activeNodeDrain) {
	defer func() {
		s.drainMu.Lock()
		if s.drains[nodeID] == state {
			state.evacuating = false
		}
		s.drainMu.Unlock()
		s.events.OnNodeUpdated(context.Background(), nodeID)
	}()

	if evac == nil {
		return
	}
	srvs, err := s.listNodeServers(ctx, nodeID)
	if err != nil {
		s.recordDrainError(nodeID, state, "Failed to list servers on node: "+err.Error())
		return
	}
	evac.NotifyNodeServersDraining(ctx, nodeID, srvs)

	grace := time.Duration(opts.GraceTimeoutSeconds) * time.Second
	if grace <= 0 {
		grace = defaultNodeDrainGraceSec * time.Second
	}

	for _, srv := range srvs {
		if ctx.Err() != nil {
			return
		}
		if srv.ManagementType == db.ServerManagementTypeGROUP {
			s.evacuateGroupServer(ctx, nodeID, srv, grace, evac, state)
			continue
		}
		// Stateful standalone server: NEVER delete silently.
		if opts.StopStandalone {
			s.stopStandaloneForDrain(ctx, nodeID, srv, grace, evac, state)
		}
	}
}

var logSanitizer = strings.NewReplacer("\r", "", "\n", "")

func sanitizeDrainLog(s string) string {
	return logSanitizer.Replace(s)
}

func (s *Service) evacuateGroupServer(ctx context.Context, nodeID string, srv db.Server, grace time.Duration, evac DrainEvacuator, state *activeNodeDrain) {
	if err := evac.SurgeReplacementForGroupServer(ctx, srv); err != nil {
		s.log.Warn("Node drain replacement surge failed; continuing evacuation",
			"source", "nodes", "nodeId", sanitizeDrainLog(nodeID), "serverId", sanitizeDrainLog(srv.ID), "error", sanitizeDrainLog(err.Error()))
		s.recordDrainError(nodeID, state, err.Error())
	}
	s.evacuatePlayersWithGrace(ctx, srv, grace, evac)
	if ctx.Err() != nil {
		return
	}
	if err := evac.DeleteEvacuatedGroupServer(ctx, srv); err != nil {
		s.log.Warn("Node drain failed to remove ephemeral group server",
			"source", "nodes", "nodeId", sanitizeDrainLog(nodeID), "serverId", sanitizeDrainLog(srv.ID), "error", sanitizeDrainLog(err.Error()))
		s.recordDrainError(nodeID, state, err.Error())
	}
}

func (s *Service) stopStandaloneForDrain(ctx context.Context, nodeID string, srv db.Server, grace time.Duration, evac DrainEvacuator, state *activeNodeDrain) {
	if srv.Status == db.ServerStatusSTOPPED {
		return
	}
	s.evacuatePlayersWithGrace(ctx, srv, grace, evac)
	if ctx.Err() != nil {
		return
	}
	if err := evac.StopStandaloneServer(ctx, srv); err != nil {
		s.log.Warn("Node drain failed to stop standalone server",
			"source", "nodes", "nodeId", sanitizeDrainLog(nodeID), "serverId", sanitizeDrainLog(srv.ID), "error", sanitizeDrainLog(err.Error()))
		s.recordDrainError(nodeID, state, err.Error())
	}
}

func (s *Service) evacuatePlayersWithGrace(ctx context.Context, srv db.Server, grace time.Duration, evac DrainEvacuator) {
	if srv.CurrentPlayers <= 0 {
		return
	}
	deadline := time.Now().Add(grace)
	for {
		evac.EvacuatePlayers(ctx, srv)
		fresh, err := s.q.GetServerByID(ctx, srv.ID)
		if err != nil || fresh.CurrentPlayers <= 0 {
			return
		}
		if !time.Now().Before(deadline) {
			return
		}
		poll := nodeDrainPollInterval
		if rem := time.Until(deadline); rem < poll {
			poll = rem
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(poll):
		}
	}
}

func (s *Service) recordDrainError(nodeID string, state *activeNodeDrain, msg string) {
	s.drainMu.Lock()
	if s.drains[nodeID] == state {
		state.lastError = msg
	}
	s.drainMu.Unlock()
}

func (s *Service) listNodeServers(ctx context.Context, nodeID string) ([]db.Server, error) {
	nid := nodeID
	srvs, err := s.q.ListServers(ctx, db.ListServersParams{NodeID: &nid})
	if err != nil {
		return nil, err
	}
	if srvs == nil {
		return []db.Server{}, nil
	}
	return srvs, nil
}

// GetDrainStatus returns the current maintenance drain phase, remaining
// servers/players, and any stateful standalone servers blocking completion.
func (s *Service) GetDrainStatus(ctx context.Context, id string) (*DrainStatus, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		return nil, common.Err("Failed to load node", "FETCH_ERROR")
	}
	srvs, err := s.listNodeServers(ctx, id)
	if err != nil {
		return nil, common.Err("Failed to list servers on node", "FETCH_ERROR")
	}

	blocking := make([]BlockingStandaloneServer, 0)
	var totalPlayers int32
	groupRemaining := 0
	for _, srv := range srvs {
		totalPlayers += srv.CurrentPlayers
		if srv.ManagementType == db.ServerManagementTypeGROUP {
			groupRemaining++
		} else {
			blocking = append(blocking, BlockingStandaloneServer{
				ID:             srv.ID,
				Name:           srv.Name,
				Status:         string(srv.Status),
				CurrentPlayers: srv.CurrentPlayers,
			})
		}
	}

	s.drainMu.Lock()
	st := s.drains[id]
	evacuating := st != nil && st.evacuating
	cordoned := st != nil && st.cordoned
	lastErr := ""
	if st != nil {
		lastErr = st.lastError
	}
	s.drainMu.Unlock()

	phase := resolveDrainPhase(node.IsDraining, evacuating, cordoned, len(srvs), groupRemaining, len(blocking))
	return &DrainStatus{
		NodeID:             node.ID,
		NodeName:           node.Name,
		IsDraining:         node.IsDraining,
		Phase:              phase,
		RemainingServers:   len(srvs),
		RemainingPlayers:   totalPlayers,
		BlockingStandalone: blocking,
		DrainStartedAt:     isoOrNil(node.DrainStartedAt),
		DrainReason:        valueOrNil(node.DrainReason),
		Error:              lastErr,
	}, nil
}

func resolveDrainPhase(isDraining, evacuating, cordoned bool, totalServers, groupRemaining, standaloneCount int) DrainPhase {
	if !isDraining {
		return DrainPhaseIdle
	}
	if evacuating {
		return DrainPhaseDraining
	}
	if totalServers == 0 {
		return DrainPhaseDrained
	}
	if cordoned {
		return DrainPhaseCordoned
	}
	if groupRemaining == 0 && standaloneCount > 0 {
		return DrainPhaseBlocked
	}
	return DrainPhaseCordoned
}
