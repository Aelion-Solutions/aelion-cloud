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
	StoppedServers     int                        `json:"stoppedServers"`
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
	// SurgeReplacementForGroupServer creates a server on another node and returns
	// its ID. An empty ID means that the group needs no replacement.
	SurgeReplacementForGroupServer(ctx context.Context, srv db.Server) (string, error)
	// EvacuatePlayers asks the players online to leave and returns how many were online.
	EvacuatePlayers(ctx context.Context, srv db.Server) int
	DeleteEvacuatedGroupServer(ctx context.Context, srv db.Server) error
	StopStandaloneServer(ctx context.Context, srv db.Server) error
}

// Cordon marks a node as draining (blocking new server placements) without
// evacuating or stopping any running servers.
func (s *Service) Cordon(ctx context.Context, id, reason string) (*DrainResult, *common.ServiceError) {
	res, svcErr := s.StartDrain(ctx, id, reason)
	if svcErr != nil {
		return nil, svcErr
	}
	s.cancelActiveDrain(id)
	_ = s.saveDrainOperation(ctx, id, nodeDrainOperation{Cordon: true})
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

	if opts.GraceTimeoutSeconds <= 0 {
		opts.GraceTimeoutSeconds = defaultNodeDrainGraceSec
	}
	op := nodeDrainOperation{
		StopStandalone:      opts.StopStandalone,
		GraceTimeoutSeconds: opts.GraceTimeoutSeconds,
		Replacements:        s.replaceActiveDrain(id),
	}
	runID := s.saveDrainOperation(ctx, id, op)
	run := s.newNodeDrainRun(id, runID, op, opts.Sync, evac)
	if opts.Sync {
		run.execute()
	} else {
		go run.execute()
	}
	return s.GetDrainStatus(ctx, id)
}

var logSanitizer = strings.NewReplacer("\r", "", "\n", "")

func sanitizeDrainLog(s string) string {
	return logSanitizer.Replace(s)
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
		switch {
		case srv.ManagementType == db.ServerManagementTypeGROUP:
			groupRemaining++
		case isStoppedStatus(srv.Status):
			// A stopped standalone server stays on the node but does not hold it up.
		default:
			blocking = append(blocking, BlockingStandaloneServer{
				ID:             srv.ID,
				Name:           srv.Name,
				Status:         string(srv.Status),
				CurrentPlayers: srv.CurrentPlayers,
			})
		}
	}

	phase, message := DrainPhaseIdle, ""
	if node.IsDraining {
		phase, message = s.resolveNodeDrainPhase(ctx, id, groupRemaining, len(blocking))
	}
	return &DrainStatus{
		NodeID:             node.ID,
		NodeName:           node.Name,
		IsDraining:         node.IsDraining,
		Phase:              phase,
		RemainingServers:   groupRemaining + len(blocking),
		StoppedServers:     len(srvs) - groupRemaining - len(blocking),
		RemainingPlayers:   totalPlayers,
		BlockingStandalone: blocking,
		DrainStartedAt:     isoOrNil(node.DrainStartedAt),
		DrainReason:        valueOrNil(node.DrainReason),
		Error:              message,
	}, nil
}

func isStoppedStatus(status db.ServerStatus) bool {
	return status == db.ServerStatusSTOPPED || status == db.ServerStatusCRASHED || status == db.ServerStatusERROR
}

// resolveNodeDrainPhase returns the phase of a draining node and what holds it up.
func (s *Service) resolveNodeDrainPhase(ctx context.Context, nodeID string, groupRemaining, standaloneRunning int) (DrainPhase, string) {
	s.drainMu.Lock()
	run := s.drains[nodeID]
	s.drainMu.Unlock()
	op, saved := s.loadDrainOperation(ctx, nodeID)

	message := op.Failed
	if run != nil {
		blockedServers, msg := run.problems()
		message = msg
		if run.isRunning() {
			if groupRemaining > 0 && blockedServers >= groupRemaining {
				return DrainPhaseBlocked, message
			}
			return DrainPhaseDraining, message
		}
	} else if saved && !op.Cordon && op.Failed == "" {
		// Another panel runs this drain, or this one resumes it in a moment.
		return DrainPhaseDraining, ""
	}
	switch {
	case groupRemaining == 0 && standaloneRunning == 0:
		return DrainPhaseDrained, ""
	case op.Cordon:
		return DrainPhaseCordoned, ""
	case message != "" || groupRemaining == 0:
		return DrainPhaseBlocked, message
	default:
		return DrainPhaseCordoned, ""
	}
}
