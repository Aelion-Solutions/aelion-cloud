package notifications

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// PanelEventSubscriber is satisfied by *eventbus.Bus without importing eventbus.
type PanelEventSubscriber interface {
	SubscribePanel() (<-chan *servicespb.PanelEvent, func())
}

const (
	resourceThresholdPercent = 90.0
	listenerEmitTimeout      = 10 * time.Second
)

type groupAlertState struct {
	healCircuitOpen  bool
	capacityDegraded bool
	rolloutActive    bool
	lastScaleAt      string
}

// StartEventListener subscribes to panel events on bus and translates
// operational transitions into notification Events.
func (s *Service) StartEventListener(ctx context.Context, bus PanelEventSubscriber) {
	if s == nil || bus == nil {
		return
	}
	ch, unsub := bus.SubscribePanel()
	state := &listenerState{
		groups: make(map[string]groupAlertState),
	}
	go func() {
		defer unsub()
		for {
			select {
			case <-ctx.Done():
				return
			case msg := <-ch:
				if msg == nil {
					continue
				}
				s.handlePanelEvent(ctx, state, msg)
			}
		}
	}()
}

type listenerState struct {
	mu     sync.Mutex
	groups map[string]groupAlertState
}

func (s *Service) handlePanelEvent(ctx context.Context, state *listenerState, msg *servicespb.PanelEvent) {
	now := s.now().UTC()
	emitCtx, cancel := context.WithTimeout(ctx, listenerEmitTimeout)
	defer cancel()

	switch e := msg.GetEvent().(type) {
	case *servicespb.PanelEvent_NodeDisconnected:
		if e.NodeDisconnected == "" {
			return
		}
		s.Emit(emitCtx, Event{
			Type:         EventNodeOffline,
			Severity:     SeverityCritical,
			Title:        "Node Offline",
			Message:      fmt.Sprintf("Node %s disconnected from the panel.", e.NodeDisconnected),
			ResourceType: "node",
			ResourceID:   e.NodeDisconnected,
			Timestamp:    now,
		})

	case *servicespb.PanelEvent_NodeConnected:
		if e.NodeConnected == "" {
			return
		}
		s.Emit(emitCtx, Event{
			Type:         EventNodeOnline,
			Severity:     SeverityInfo,
			Title:        "Node Online",
			Message:      fmt.Sprintf("Node %s connected to the panel.", e.NodeConnected),
			ResourceType: "node",
			ResourceID:   e.NodeConnected,
			Timestamp:    now,
		})

	case *servicespb.PanelEvent_NodeHeartbeat:
		s.handleNodeHeartbeatAlert(emitCtx, e.NodeHeartbeat, now)

	case *servicespb.PanelEvent_ServerStatusChanged:
		s.handleServerStatusAlert(emitCtx, e.ServerStatusChanged, now)

	case *servicespb.PanelEvent_GroupUpdated:
		s.handleGroupUpdatedAlert(emitCtx, state, e.GroupUpdated, now)
	}
}

func (s *Service) handleNodeHeartbeatAlert(ctx context.Context, hb *types.NodeHeartbeat, now time.Time) {
	if hb == nil || hb.GetNodeId() == "" {
		return
	}
	alloc := hb.GetAllocatedResources()
	total := hb.GetResources()
	if alloc == nil || total == nil {
		return
	}
	var breaches []string
	meta := map[string]any{}
	if total.GetMemory() > 0 {
		memPct := float64(alloc.GetMemory()) / float64(total.GetMemory()) * 100
		if memPct >= resourceThresholdPercent {
			breaches = append(breaches, fmt.Sprintf("memory %.1f%% (%d/%d MB)", memPct, alloc.GetMemory(), total.GetMemory()))
			meta["memoryPercent"] = fmt.Sprintf("%.1f%%", memPct)
		}
	}
	if total.GetDisk() > 0 {
		diskPct := float64(alloc.GetDisk()) / float64(total.GetDisk()) * 100
		if diskPct >= resourceThresholdPercent {
			breaches = append(breaches, fmt.Sprintf("disk %.1f%% (%d/%d MB)", diskPct, alloc.GetDisk(), total.GetDisk()))
			meta["diskPercent"] = fmt.Sprintf("%.1f%%", diskPct)
		}
	}
	if len(breaches) == 0 {
		return
	}
	s.Emit(ctx, Event{
		Type:         EventNodeResourceThreshold,
		Severity:     SeverityWarning,
		Title:        "Node Resource Threshold Exceeded",
		Message:      fmt.Sprintf("Node %s exceeded resource threshold: %s.", hb.GetNodeId(), strings.Join(breaches, ", ")),
		ResourceType: "node",
		ResourceID:   hb.GetNodeId(),
		Metadata:     meta,
		Timestamp:    now,
	})
}

func (s *Service) handleServerStatusAlert(ctx context.Context, ev *types.ServerStatusEvent, now time.Time) {
	if ev == nil || ev.GetServerId() == "" {
		return
	}
	if ev.GetStatus() != types.ServerStatus_SERVER_STATUS_CRASHED {
		return
	}
	reason := strings.TrimSpace(ev.GetReason())
	lowerReason := strings.ToLower(reason)
	if strings.Contains(lowerReason, "crash_loop") || strings.Contains(lowerReason, "crash loop") {
		msg := fmt.Sprintf("Server %s tripped the crash-loop circuit breaker.", ev.GetServerId())
		if reason != "" {
			msg = fmt.Sprintf("Server %s tripped the crash-loop circuit breaker (%s).", ev.GetServerId(), reason)
		}
		s.Emit(ctx, Event{
			Type:         EventServerCrashLoopOpen,
			Severity:     SeverityCritical,
			Title:        "Server Crash-Loop Circuit Open",
			Message:      msg,
			ResourceType: "server",
			ResourceID:   ev.GetServerId(),
			Timestamp:    now,
		})
		return
	}
	msg := fmt.Sprintf("Server %s crashed unexpectedly.", ev.GetServerId())
	if reason != "" {
		msg = fmt.Sprintf("Server %s crashed (%s).", ev.GetServerId(), reason)
	}
	s.Emit(ctx, Event{
		Type:         EventServerCrashed,
		Severity:     SeverityWarning,
		Title:        "Server Crashed",
		Message:      msg,
		ResourceType: "server",
		ResourceID:   ev.GetServerId(),
		Timestamp:    now,
	})
}

func (s *Service) handleGroupUpdatedAlert(ctx context.Context, state *listenerState, g *types.ServerGroup, now time.Time) {
	if g == nil || g.GetId() == "" {
		return
	}
	scaling := g.GetScaling()
	var lastMsg, lastAction, lastAt string
	if scaling != nil && scaling.GetLastScaleEvent() != nil {
		lastMsg = scaling.GetLastScaleEvent().GetMessage()
		lastAction = scaling.GetLastScaleEvent().GetAction().String()
		if ts := scaling.GetLastScaleEvent().GetTimestamp(); ts != nil {
			lastAt = ts.AsTime().UTC().Format(time.RFC3339)
		}
	}
	lowerMsg := strings.ToLower(lastMsg)
	lowerAction := strings.ToLower(lastAction)

	healOpen := scaling.GetHealCircuitOpen() || strings.Contains(lowerMsg, "heal circuit breaker tripped") || lowerAction == "heal_circuit_open"
	capDegraded := strings.Contains(lowerMsg, "capacity degraded") || lowerAction == "capacity_degraded"
	rolloutActive := g.GetTemplateDeploy() != nil && g.GetTemplateDeploy().GetRollout() != nil

	state.mu.Lock()
	prev, hadPrev := state.groups[g.GetId()]
	next := groupAlertState{
		healCircuitOpen:  healOpen,
		capacityDegraded: capDegraded,
		rolloutActive:    rolloutActive,
		lastScaleAt:      lastAt,
	}
	state.groups[g.GetId()] = next
	state.mu.Unlock()

	rolloutEnded := hadPrev && prev.rolloutActive && !rolloutActive
	// A person who cancels a rollout does not need to be told that it completed.
	rolloutCancelled := strings.HasPrefix(lowerMsg, "template rollout cancelled")

	if healOpen && (!hadPrev || !prev.healCircuitOpen || prev.lastScaleAt != lastAt) {
		s.Emit(ctx, Event{
			Type:         EventGroupHealCircuitOpen,
			Severity:     SeverityCritical,
			Title:        "Group Heal Circuit Breaker Tripped",
			Message:      fmt.Sprintf("Group %s (%s): %s", g.GetName(), g.GetId(), lastMsg),
			ResourceType: "group",
			ResourceID:   g.GetId(),
			Timestamp:    now,
		})
	}

	if capDegraded && (!hadPrev || !prev.capacityDegraded || prev.lastScaleAt != lastAt) {
		s.Emit(ctx, Event{
			Type:         EventGroupCapacityDegraded,
			Severity:     SeverityWarning,
			Title:        "Group Capacity Degraded",
			Message:      fmt.Sprintf("Group %s (%s): %s", g.GetName(), g.GetId(), lastMsg),
			ResourceType: "group",
			ResourceID:   g.GetId(),
			Timestamp:    now,
		})
	}

	if rolloutEnded && !rolloutCancelled {
		if g.GetStatus() == types.GroupStatus_GROUP_STATUS_ERROR {
			s.Emit(ctx, Event{
				Type:         EventGroupRolloutFailed,
				Severity:     SeverityWarning,
				Title:        "Group Template Rollout Failed",
				Message:      fmt.Sprintf("Template rollout for group %s (%s) ended in ERROR state.", g.GetName(), g.GetId()),
				ResourceType: "group",
				ResourceID:   g.GetId(),
				Timestamp:    now,
			})
		} else {
			s.Emit(ctx, Event{
				Type:         EventGroupRolloutCompleted,
				Severity:     SeverityInfo,
				Title:        "Group Template Rollout Completed",
				Message:      fmt.Sprintf("Template rollout for group %s (%s) completed.", g.GetName(), g.GetId()),
				ResourceType: "group",
				ResourceID:   g.GetId(),
				Timestamp:    now,
			})
		}
	}
}
