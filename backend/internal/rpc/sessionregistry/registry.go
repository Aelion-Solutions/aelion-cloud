// Package sessionregistry ports backend/rpc/session-registry.ts: the map
// of nodeId -> live daemon session with correlated request/response support.
// The Registry interface allows a Redis pub/sub backed implementation later.
package sessionregistry

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

// ControlSender pushes a ControlEvent onto a session's outbound stream.
type ControlSender func(event *services.ControlEvent) error

// Session is a registered daemon connection.
type Session struct {
	NodeID string
	// Generation is monotonic; stale cleanup must pass the matching generation.
	Generation  uint64
	SendControl ControlSender
	Close       func()
}

// Result mirrors the TS request() return shape ({ success, error?, data? }).
type Result struct {
	Success bool
	Error   string
	// Data is the raw control_response payload_json (nil when absent/unparsable).
	Data json.RawMessage
}

// Registry manages daemon sessions and correlated control requests.
type Registry interface {
	// Register registers (or replaces) a session and returns its generation.
	Register(nodeID string, send ControlSender, closeFn func()) uint64
	// Unregister removes a session. When generation is non-nil it only removes
	// on a match (stale cleanup is a no-op). Returns true when removed.
	Unregister(nodeID string, generation *uint64) bool
	Get(nodeID string) *Session
	Generation(nodeID string) (uint64, bool)
	IsConnected(nodeID string) bool
	ConnectedNodeIDs() []string
	// CloseSession closes the live stream (daemon reconnects); does not unregister.
	CloseSession(nodeID string) bool
	// HandleDaemonEvent resolves pending correlated requests for control_responses.
	HandleDaemonEvent(nodeID string, event *services.DaemonEvent)
	// Request sends a correlated ControlEvent and waits for the response.
	Request(ctx context.Context, nodeID string, build func(correlationID string) *services.ControlEvent, timeout time.Duration) Result
}

type pendingRequest struct {
	ch         chan *services.ControlResponse
	nodeID     string
	generation uint64
}

type memoryRegistry struct {
	mu                 sync.Mutex
	sessions           map[string]*Session
	pending            map[string]*pendingRequest
	correlationCounter uint64
	generationCounter  uint64
}

// New returns the in-memory Registry implementation.
func New() Registry {
	return &memoryRegistry{
		sessions: make(map[string]*Session),
		pending:  make(map[string]*pendingRequest),
	}
}

func (r *memoryRegistry) Register(nodeID string, send ControlSender, closeFn func()) uint64 {
	r.mu.Lock()
	prev := r.sessions[nodeID]
	r.generationCounter++
	generation := r.generationCounter
	r.sessions[nodeID] = &Session{
		NodeID:      nodeID,
		Generation:  generation,
		SendControl: send,
		Close:       closeFn,
	}

	var toReject []*pendingRequest
	if prev != nil {
		prefix := nodeID + ":"
		for id, pending := range r.pending {
			if strings.HasPrefix(id, prefix) && pending.generation == prev.Generation {
				toReject = append(toReject, pending)
				delete(r.pending, id)
			}
		}
	}
	r.mu.Unlock()

	for _, pending := range toReject {
		close(pending.ch) // nil response => "Node disconnected"
	}
	if prev != nil && prev.Close != nil {
		go prev.Close()
	}
	return generation
}

func (r *memoryRegistry) Unregister(nodeID string, generation *uint64) bool {
	r.mu.Lock()
	current, ok := r.sessions[nodeID]
	if !ok {
		r.mu.Unlock()
		return false
	}
	if generation != nil && current.Generation != *generation {
		r.mu.Unlock()
		return false
	}
	delete(r.sessions, nodeID)

	prefix := nodeID + ":"
	var toReject []*pendingRequest
	for id, pending := range r.pending {
		if strings.HasPrefix(id, prefix) {
			toReject = append(toReject, pending)
			delete(r.pending, id)
		}
	}
	r.mu.Unlock()

	for _, pending := range toReject {
		close(pending.ch) // nil response => "Node disconnected"
	}
	return true
}

func (r *memoryRegistry) Get(nodeID string) *Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[nodeID]
}

func (r *memoryRegistry) Generation(nodeID string) (uint64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.sessions[nodeID]; ok {
		return s.Generation, true
	}
	return 0, false
}

func (r *memoryRegistry) IsConnected(nodeID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.sessions[nodeID]
	return ok
}

func (r *memoryRegistry) ConnectedNodeIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]string, 0, len(r.sessions))
	for id := range r.sessions {
		ids = append(ids, id)
	}
	return ids
}

func (r *memoryRegistry) CloseSession(nodeID string) bool {
	r.mu.Lock()
	session, ok := r.sessions[nodeID]
	r.mu.Unlock()
	if !ok || session == nil {
		return false
	}
	if session.Close != nil {
		session.Close()
	}
	return true
}

func (r *memoryRegistry) nextCorrelationID(nodeID string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.correlationCounter++
	return fmt.Sprintf("%s:%d:%d", nodeID, r.correlationCounter, time.Now().UnixMilli())
}

func (r *memoryRegistry) HandleDaemonEvent(nodeID string, event *services.DaemonEvent) {
	cr, ok := event.GetEvent().(*services.DaemonEvent_ControlResponse)
	if !ok {
		return
	}
	response := cr.ControlResponse
	r.mu.Lock()
	pending, ok := r.pending[response.GetCorrelationId()]
	if ok && (nodeID == "" || pending.nodeID == "" || pending.nodeID == nodeID) {
		delete(r.pending, response.GetCorrelationId())
	} else {
		ok = false
	}
	r.mu.Unlock()
	if ok {
		pending.ch <- response
	}
}

func (r *memoryRegistry) Request(
	ctx context.Context,
	nodeID string,
	build func(correlationID string) *services.ControlEvent,
	timeout time.Duration,
) Result {
	r.mu.Lock()
	session, ok := r.sessions[nodeID]
	r.mu.Unlock()
	if !ok {
		return Result{Success: false, Error: "Node not connected"}
	}

	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	correlationID := r.nextCorrelationID(nodeID)
	event := build(correlationID)
	event.CorrelationId = &correlationID

	pending := &pendingRequest{
		ch:         make(chan *services.ControlResponse, 1),
		nodeID:     nodeID,
		generation: session.Generation,
	}
	r.mu.Lock()
	current, stillConnected := r.sessions[nodeID]
	if !stillConnected || current.Generation != session.Generation {
		r.mu.Unlock()
		return Result{Success: false, Error: "Node disconnected"}
	}
	r.pending[correlationID] = pending
	r.mu.Unlock()

	if err := session.SendControl(event); err != nil {
		r.mu.Lock()
		delete(r.pending, correlationID)
		r.mu.Unlock()
		return Result{Success: false, Error: err.Error()}
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case response, open := <-pending.ch:
		if !open || response == nil {
			return Result{Success: false, Error: "Node disconnected"}
		}
		result := Result{Success: response.GetSuccess()}
		if response.Error != nil && *response.Error != "" {
			result.Error = *response.Error
		}
		if len(response.GetPayloadJson()) > 0 && json.Valid(response.GetPayloadJson()) {
			result.Data = json.RawMessage(response.GetPayloadJson())
		}
		return result
	case <-timer.C:
		r.mu.Lock()
		delete(r.pending, correlationID)
		r.mu.Unlock()
		return Result{Success: false, Error: "Request timed out"}
	case <-ctx.Done():
		r.mu.Lock()
		delete(r.pending, correlationID)
		r.mu.Unlock()
		return Result{Success: false, Error: "Request timed out"}
	}
}

// NewControlResponse ports createResponse (used by tests and future phases).
func NewControlResponse(correlationID string, success bool, errMsg string, payload any) *services.ControlResponse {
	resp := &services.ControlResponse{CorrelationId: correlationID, Success: success}
	if errMsg != "" {
		resp.Error = &errMsg
	}
	if payload != nil {
		if raw, err := json.Marshal(payload); err == nil {
			resp.PayloadJson = raw
		}
	}
	return resp
}
