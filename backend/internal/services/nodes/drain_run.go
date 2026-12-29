package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	nodeDrainOperationTarget = "node"

	nodeDrainParallelServers   = 4
	nodeDrainMaxAttempts       = 3
	nodeDrainRetryInterval     = 15 * time.Second
	nodeDrainHeartbeatInterval = 5 * time.Second
	nodeDrainStoreTimeout      = 5 * time.Second
	nodeDrainStopTimeout       = 2 * time.Minute

	// The scaler gives a slow start the same time before it replaces the server.
	nodeDrainReplacementTimeout = 15 * time.Minute
	// A synchronous drain keeps a request open.
	nodeDrainSyncReplacementTimeout = 2 * time.Minute
)

var errReplacementLost = errors.New("the replacement server did not start")

// nodeDrainOperation is stored while a drain is active, so that a panel restart
// can continue it.
type nodeDrainOperation struct {
	Cordon              bool `json:"cordon,omitempty"`
	StopStandalone      bool `json:"stopStandalone,omitempty"`
	GraceTimeoutSeconds int  `json:"graceTimeoutSeconds,omitempty"`
	// Replacements maps a server on the node to the server that takes over for it.
	Replacements map[string]string `json:"replacements,omitempty"`
	// Failed tells why the drain gave up while group servers were left.
	Failed string `json:"failed,omitempty"`
}

type drainProblem struct {
	server  string
	message string
}

// nodeDrainRun moves the servers off one node. It keeps going until the node is
// empty, a server cannot be moved, or the drain is cancelled.
type nodeDrainRun struct {
	svc    *Service
	nodeID string
	evac   DrainEvacuator
	sync   bool
	ctx    context.Context
	cancel context.CancelFunc

	slots   chan struct{}
	surgeMu sync.Mutex

	mu       sync.Mutex
	runID    string          // the stored drain belongs to this run while both IDs match
	removing map[string]bool // servers whose removal has begun, so their replacements stay
	op       nodeDrainOperation
	running  bool
	blocked  map[string]drainProblem // server ID -> why it cannot be moved right now
	gaveUp   bool
	disposed bool
}

func (s *Service) newNodeDrainRun(nodeID, runID string, op nodeDrainOperation, sync bool, evac DrainEvacuator) *nodeDrainRun {
	ctx, cancel := context.WithCancel(context.Background())
	if op.Replacements == nil {
		op.Replacements = map[string]string{}
	}
	run := &nodeDrainRun{
		svc: s, nodeID: nodeID, evac: evac, sync: sync, ctx: ctx, cancel: cancel,
		slots: make(chan struct{}, nodeDrainParallelServers),
		runID: runID, removing: map[string]bool{},
		op: op, running: true, blocked: map[string]drainProblem{},
	}
	s.drainMu.Lock()
	if s.drains == nil {
		s.drains = make(map[string]*nodeDrainRun)
	}
	s.drains[nodeID] = run
	s.drainMu.Unlock()
	return run
}

// SetDrainEvacuator provides what is needed to continue drains after a panel restart.
func (s *Service) SetDrainEvacuator(evac DrainEvacuator) {
	s.drainMu.Lock()
	s.drainEvacuator = evac
	s.drainMu.Unlock()
}

// cancelActiveDrain stops the drain of a node and removes the replacements it
// created for servers that now stay.
func (s *Service) cancelActiveDrain(nodeID string) {
	s.drainMu.Lock()
	run := s.drains[nodeID]
	delete(s.drains, nodeID)
	evac := s.drainEvacuator
	s.drainMu.Unlock()

	var replacements map[string]string
	if run != nil {
		run.cancel()
		replacements = run.dispose(true)
		if run.evac != nil {
			evac = run.evac
		}
	} else if op, ok := s.loadDrainOperation(context.Background(), nodeID); ok {
		replacements = op.Replacements
	}
	s.deleteDrainOperation(nodeID)
	if evac != nil && len(replacements) > 0 {
		go s.removeUnusedReplacements(replacements, evac)
	}
}

func (s *Service) removeUnusedReplacements(replacements map[string]string, evac DrainEvacuator) {
	ctx, cancel := context.WithTimeout(context.Background(), nodeDrainStopTimeout)
	defer cancel()
	for original, replacement := range replacements {
		if srv, err := s.q.GetServerByID(ctx, original); err != nil || srv.Status != db.ServerStatusRUNNING {
			continue
		}
		srv, err := s.q.GetServerByID(ctx, replacement)
		if err != nil || srv.CurrentPlayers > 0 {
			continue
		}
		if err := evac.DeleteEvacuatedGroupServer(ctx, srv); err != nil {
			s.log.Warn("Failed to remove the unused replacement of a cancelled node drain",
				"source", "nodes", "serverId", sanitizeDrainLog(replacement), "error", sanitizeDrainLog(err.Error()))
		}
	}
}

// replaceActiveDrain stops a drain that is started again and returns the
// replacements it already created.
func (s *Service) replaceActiveDrain(nodeID string) map[string]string {
	s.drainMu.Lock()
	run := s.drains[nodeID]
	s.drainMu.Unlock()
	if run != nil {
		run.cancel()
		// A server that is just being removed keeps its replacement in the new run too.
		return run.dispose(false)
	}
	op, _ := s.loadDrainOperation(context.Background(), nodeID)
	return op.Replacements
}

// ResumeDrains continues drains whose panel stopped, for the nodes that can be reached.
func (s *Service) ResumeDrains(ctx context.Context) {
	s.drainMu.Lock()
	evac := s.drainEvacuator
	s.drainMu.Unlock()
	if evac == nil || s.manager == nil {
		return
	}
	connected := s.manager.ConnectedNodeIDs()
	if len(connected) == 0 {
		return
	}
	rows, err := s.q.ClaimAbandonedNodeDrains(ctx, db.ClaimAbandonedNodeDrainsParams{NodeIds: connected, RunID: store.NewID()})
	if err != nil {
		s.log.Warn("Failed to look for interrupted node drains", "source", "nodes", "error", err)
		return
	}
	for _, row := range rows {
		s.drainMu.Lock()
		run := s.drains[row.TargetID]
		s.drainMu.Unlock()
		if run != nil && run.isRunning() {
			run.setRunID(row.RunID)
			continue
		}
		var op nodeDrainOperation
		if err := json.Unmarshal(row.Options, &op); err != nil {
			s.deleteDrainOperation(row.TargetID)
			continue
		}
		s.log.Info("Continuing interrupted node drain", "source", "nodes", "nodeId", row.TargetID)
		go s.newNodeDrainRun(row.TargetID, row.RunID, op, false, evac).execute()
	}
}

func (s *Service) loadDrainOperation(ctx context.Context, nodeID string) (nodeDrainOperation, bool) {
	var op nodeDrainOperation
	row, err := s.q.GetDrainOperation(ctx, db.GetDrainOperationParams{TargetType: nodeDrainOperationTarget, TargetID: nodeID})
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.log.Warn("Failed to load node drain", "source", "nodes", "nodeId", sanitizeDrainLog(nodeID), "error", err)
		}
		return op, false
	}
	if err := json.Unmarshal(row.Options, &op); err != nil {
		return nodeDrainOperation{}, false
	}
	return op, true
}

// saveDrainOperation stores a new drain and returns the ID of its run.
func (s *Service) saveDrainOperation(ctx context.Context, nodeID string, op nodeDrainOperation) string {
	runID := store.NewID()
	raw, err := json.Marshal(op)
	if err == nil {
		err = s.q.UpsertDrainOperation(ctx, db.UpsertDrainOperationParams{
			TargetType: nodeDrainOperationTarget, TargetID: nodeID, Options: raw, RunID: runID,
		})
	}
	if err != nil {
		s.log.Warn("Failed to store node drain; it will not continue after a panel restart",
			"source", "nodes", "nodeId", sanitizeDrainLog(nodeID), "error", err)
	}
	return runID
}

func (s *Service) deleteDrainOperation(nodeID string) {
	ctx, cancel := context.WithTimeout(context.Background(), nodeDrainStoreTimeout)
	defer cancel()
	if err := s.q.DeleteDrainOperation(ctx, db.DeleteDrainOperationParams{
		TargetType: nodeDrainOperationTarget, TargetID: nodeID,
	}); err != nil {
		s.log.Warn("Failed to remove stored node drain", "source", "nodes", "nodeId", sanitizeDrainLog(nodeID), "error", err)
	}
}

func (r *nodeDrainRun) currentRunID() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.runID
}

func (r *nodeDrainRun) setRunID(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runID = id
}

func (r *nodeDrainRun) isRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// problems returns how many servers cannot be moved right now and one message for all.
func (r *nodeDrainRun) problems() (int, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.blocked) == 0 {
		return 0, ""
	}
	texts := make([]string, 0, len(r.blocked))
	for _, p := range r.blocked {
		texts = append(texts, p.server+": "+p.message)
	}
	sort.Strings(texts)
	msg := texts[0]
	if len(texts) > 1 {
		msg = fmt.Sprintf("%s (and %d more)", msg, len(texts)-1)
	}
	return len(texts), msg
}

func (r *nodeDrainRun) setProblem(srv db.Server, err error) {
	r.mu.Lock()
	prev, had := r.blocked[srv.ID]
	if err == nil {
		delete(r.blocked, srv.ID)
	} else {
		r.blocked[srv.ID] = drainProblem{server: srv.Name, message: err.Error()}
	}
	changed := had != (err != nil) || (err != nil && prev.message != err.Error())
	r.mu.Unlock()
	if !changed {
		return
	}
	if err != nil {
		r.svc.log.Warn("Node drain cannot move a server",
			"source", "nodes", "nodeId", sanitizeDrainLog(r.nodeID), "serverId", sanitizeDrainLog(srv.ID), "error", sanitizeDrainLog(err.Error()))
	}
	r.svc.events.OnNodeUpdated(context.Background(), r.nodeID)
}

func (r *nodeDrainRun) replacementFor(serverID string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.op.Replacements[serverID]
}

func (r *nodeDrainRun) setReplacement(serverID, replacementID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if replacementID == "" {
		delete(r.op.Replacements, serverID)
	} else {
		r.op.Replacements[serverID] = replacementID
	}
	if !r.disposed {
		r.storeLocked()
	}
}

// dispose detaches the run from the stored drain and returns its replacements, on
// request without those whose servers are just being removed.
func (r *nodeDrainRun) dispose(skipRemoving bool) map[string]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.disposed = true
	replacements := maps.Clone(r.op.Replacements)
	if skipRemoving {
		for original := range r.removing {
			delete(replacements, original)
		}
	}
	return replacements
}

func (r *nodeDrainRun) storeLocked() {
	raw, err := json.Marshal(r.op)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), nodeDrainStoreTimeout)
	defer cancel()
	if err := r.svc.q.UpdateDrainOperationOptions(ctx, db.UpdateDrainOperationOptionsParams{
		TargetType: nodeDrainOperationTarget, TargetID: r.nodeID, Options: raw, RunID: r.runID,
	}); err != nil {
		r.svc.log.Warn("Failed to store node drain progress", "source", "nodes", "nodeId", sanitizeDrainLog(r.nodeID), "error", err)
	}
}

func (r *nodeDrainRun) execute() {
	defer r.finish()
	if r.evac == nil {
		return
	}
	go r.keepAlive()

	handled := map[string]bool{}
	for r.ctx.Err() == nil {
		srvs, err := r.svc.listNodeServers(r.ctx, r.nodeID)
		if err != nil {
			r.setProblem(db.Server{Name: "Node"}, errors.New("its servers could not be listed"))
			if r.sync || !r.sleep(r.svc.drainRetry) {
				return
			}
			continue
		}
		r.setProblem(db.Server{Name: "Node"}, nil)
		r.evac.NotifyNodeServersDraining(r.ctx, r.nodeID, srvs)

		// A server that was being created when the drain began shows up on the next pass.
		started := 0
		var wg sync.WaitGroup
		for _, srv := range srvs {
			move := r.moveGroupServer
			if srv.ManagementType != db.ServerManagementTypeGROUP {
				if !r.op.StopStandalone {
					continue
				}
				move = r.stopStandalone
			}
			if handled[srv.ID] {
				continue
			}
			handled[srv.ID] = true
			started++
			wg.Add(1)
			go func() {
				defer wg.Done()
				move(srv)
			}()
		}
		if started == 0 {
			return
		}
		wg.Wait()
	}
}

func (r *nodeDrainRun) finish() {
	_, message := r.problems()
	r.mu.Lock()
	r.running = false
	disposed := r.disposed
	if !disposed && r.gaveUp {
		r.op.Failed = message
		r.storeLocked()
	}
	r.mu.Unlock()
	r.cancel()
	if !disposed && !r.gaveUp {
		ctx, cancel := context.WithTimeout(context.Background(), nodeDrainStoreTimeout)
		if err := r.svc.q.FinishDrainOperation(ctx, db.FinishDrainOperationParams{
			TargetType: nodeDrainOperationTarget, TargetID: r.nodeID, RunID: r.currentRunID(),
		}); err != nil {
			r.svc.log.Warn("Failed to remove stored node drain", "source", "nodes", "nodeId", sanitizeDrainLog(r.nodeID), "error", err)
		}
		cancel()
	}
	r.svc.events.OnNodeUpdated(context.Background(), r.nodeID)
}

// keepAlive marks the stored drain as still being worked on. It ends the drain
// when another panel has cancelled or replaced it.
func (r *nodeDrainRun) keepAlive() {
	ticker := time.NewTicker(nodeDrainHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(r.ctx, nodeDrainStoreTimeout)
			rows, err := r.svc.q.TouchDrainOperation(ctx, db.TouchDrainOperationParams{
				TargetType: nodeDrainOperationTarget, TargetID: r.nodeID, RunID: r.currentRunID(),
			})
			cancel()
			if err == nil && rows == 0 && r.ctx.Err() == nil && r.isSuperseded() {
				r.dispose(true)
				r.cancel()
				r.svc.forgetDrain(r)
				return
			}
		}
	}
}

// isSuperseded tells apart a drain that was cancelled or replaced from one that could
// not be stored.
func (r *nodeDrainRun) isSuperseded() bool {
	row, err := r.svc.q.GetDrainOperation(r.ctx, db.GetDrainOperationParams{TargetType: nodeDrainOperationTarget, TargetID: r.nodeID})
	if err == nil {
		return row.RunID != r.currentRunID()
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	node, err := r.svc.q.GetNodeByID(r.ctx, r.nodeID)
	return err == nil && !node.IsDraining
}

// forgetDrain drops a run that another panel has taken over, so that its result no
// longer hides the stored drain.
func (s *Service) forgetDrain(run *nodeDrainRun) {
	s.drainMu.Lock()
	defer s.drainMu.Unlock()
	if s.drains[run.nodeID] == run {
		delete(s.drains, run.nodeID)
	}
}

func (r *nodeDrainRun) sleep(d time.Duration) bool {
	select {
	case <-r.ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func (r *nodeDrainRun) acquireSlot() bool {
	select {
	case <-r.ctx.Done():
		return false
	case r.slots <- struct{}{}:
		return true
	}
}

func (r *nodeDrainRun) releaseSlot() { <-r.slots }

func (r *nodeDrainRun) giveUp() {
	r.mu.Lock()
	r.gaveUp = true
	r.mu.Unlock()
}

// moveGroupServer replaces a group server on another node before it is removed.
func (r *nodeDrainRun) moveGroupServer(srv db.Server) {
	for attempt := 1; r.ctx.Err() == nil; {
		if !r.acquireSlot() {
			return
		}
		err := r.moveGroupServerOnce(srv.ID)
		r.releaseSlot()
		if r.ctx.Err() != nil {
			return
		}
		r.setProblem(srv, err)
		if err == nil {
			return
		}
		// Waiting for a free node is fine, but something that keeps failing needs a person.
		if !errors.Is(err, errNoReplacementNode) {
			if attempt >= nodeDrainMaxAttempts {
				r.giveUp()
				return
			}
			attempt++
		}
		if r.sync {
			r.giveUp()
			return
		}
		if !r.sleep(r.svc.drainRetry) {
			return
		}
	}
}

var errNoReplacementNode = errors.New("waiting for another node with enough free resources")

// NoReplacementNode wraps the reason why no node can take a replacement.
func NoReplacementNode(reason error) error {
	if reason == nil {
		return errNoReplacementNode
	}
	return fmt.Errorf("%w (%s)", errNoReplacementNode, reason.Error())
}

func (r *nodeDrainRun) moveGroupServerOnce(serverID string) error {
	srv, err := r.svc.q.GetServerByID(r.ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return errors.New("its data could not be loaded")
	}

	replacementID := r.replacementFor(serverID)
	if replacementID == "" {
		r.surgeMu.Lock()
		replacementID, err = r.evac.SurgeReplacementForGroupServer(r.ctx, srv)
		r.surgeMu.Unlock()
		if replacementID != "" {
			r.setReplacement(serverID, replacementID)
			if r.ctx.Err() != nil {
				// Cancelled while it was being created, so nobody else knows about it.
				r.svc.removeUnusedReplacements(map[string]string{serverID: replacementID}, r.evac)
				return nil
			}
		}
	}
	if err == nil {
		// The server is on its way now, so an earlier reason to wait is over.
		r.setProblem(srv, nil)
	}
	stopped := isStoppedStatus(srv.Status) || srv.Status == db.ServerStatusSTOPPING
	if err != nil && (!stopped || srv.CurrentPlayers > 0) {
		return err
	}
	// Only a server that is up has something to hand over.
	if replacementID != "" && (srv.Status == db.ServerStatusRUNNING || srv.CurrentPlayers > 0) {
		if err := r.waitForReplacement(serverID, replacementID); err != nil {
			if r.ctx.Err() == nil {
				r.dropReplacement(serverID, replacementID)
			}
			return err
		}
	}
	r.evacuatePlayers(srv)
	if !r.beginRemoval(serverID) {
		return nil
	}
	defer r.endRemoval(serverID)
	// A removal that has begun is finished even when the drain is cancelled.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.ctx), nodeDrainStopTimeout)
	defer cancel()
	if err := r.evac.DeleteEvacuatedGroupServer(ctx, srv); err != nil {
		if _, getErr := r.svc.q.GetServerByID(ctx, serverID); !errors.Is(getErr, pgx.ErrNoRows) {
			return err
		}
	}
	return nil
}

// dropReplacement removes a replacement that did not start, unless somebody plays on
// it, and forgets it. One that cannot be removed now is tried again with the next attempt.
func (r *nodeDrainRun) dropReplacement(serverID, replacementID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.ctx), nodeDrainStopTimeout)
	defer cancel()
	srv, err := r.svc.q.GetServerByID(ctx, replacementID)
	if err != nil || srv.CurrentPlayers > 0 {
		r.setReplacement(serverID, "")
		return
	}
	if err := r.evac.DeleteEvacuatedGroupServer(ctx, srv); err != nil {
		r.svc.log.Warn("Failed to remove a replacement server that did not start",
			"source", "nodes", "serverId", sanitizeDrainLog(replacementID), "error", sanitizeDrainLog(err.Error()))
		return
	}
	r.setReplacement(serverID, "")
}

func (r *nodeDrainRun) beginRemoval(serverID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.disposed || r.ctx.Err() != nil {
		return false
	}
	r.removing[serverID] = true
	return true
}

func (r *nodeDrainRun) endRemoval(serverID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.removing, serverID)
}

// waitForReplacement returns once the replacement has started, or once the old
// server is gone and there is nothing left to wait for.
func (r *nodeDrainRun) waitForReplacement(serverID, replacementID string) error {
	timeout := nodeDrainReplacementTimeout
	if r.sync {
		timeout = nodeDrainSyncReplacementTimeout
	}
	deadline := time.Now().Add(timeout)
	for {
		replacement, err := r.svc.q.GetServerByID(r.ctx, replacementID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return errReplacementLost
		case err == nil && replacement.Status == db.ServerStatusRUNNING:
			return nil
		case err == nil && isStoppedStatus(replacement.Status):
			return errReplacementLost
		}
		if old, err := r.svc.q.GetServerByID(r.ctx, serverID); errors.Is(err, pgx.ErrNoRows) ||
			(err == nil && isStoppedStatus(old.Status) && old.CurrentPlayers == 0) {
			return nil
		}
		if time.Now().After(deadline) {
			return errReplacementLost
		}
		if !r.sleep(r.svc.drainPoll) {
			return r.ctx.Err()
		}
	}
}

// evacuatePlayers moves players away until none are left or the grace time is over.
func (r *nodeDrainRun) evacuatePlayers(srv db.Server) {
	deadline := time.Now().Add(time.Duration(r.op.GraceTimeoutSeconds) * time.Second)
	for r.ctx.Err() == nil {
		// Players can join until the drain reaches the proxies, so ask each time.
		online := r.evac.EvacuatePlayers(r.ctx, srv)
		fresh, err := r.svc.q.GetServerByID(r.ctx, srv.ID)
		if errors.Is(err, pgx.ErrNoRows) ||
			(err == nil && ((fresh.CurrentPlayers <= 0 && online == 0) || isStoppedStatus(fresh.Status))) {
			return
		}
		left := time.Until(deadline)
		if left <= 0 || !r.sleep(min(r.svc.drainPoll, left)) {
			return
		}
	}
}

func (r *nodeDrainRun) stopStandalone(srv db.Server) {
	if !r.acquireSlot() {
		return
	}
	defer r.releaseSlot()
	fresh, err := r.svc.q.GetServerByID(r.ctx, srv.ID)
	if err != nil || isStoppedStatus(fresh.Status) {
		return
	}
	r.evacuatePlayers(fresh)
	if r.ctx.Err() != nil {
		return
	}
	if err := r.evac.StopStandaloneServer(r.ctx, fresh); err != nil {
		r.setProblem(srv, err)
		return
	}
	for deadline := time.Now().Add(nodeDrainStopTimeout); time.Now().Before(deadline); {
		fresh, err = r.svc.q.GetServerByID(r.ctx, srv.ID)
		if err != nil || isStoppedStatus(fresh.Status) {
			return
		}
		if !r.sleep(r.svc.drainPoll) {
			return
		}
	}
	r.setProblem(srv, errors.New("it did not stop in time"))
}
