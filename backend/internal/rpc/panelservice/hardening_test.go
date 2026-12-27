package panelservice

import (
	"testing"

	"connectrpc.com/connect"

	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestStreamConcurrencyCaps(t *testing.T) {
	svc := &Service{}
	svc.SetStreamLimits(2, 3)

	rel1, err := svc.acquireStreamSlot("u1")
	if err != nil {
		t.Fatalf("slot 1 failed: %v", err)
	}
	rel2, err := svc.acquireStreamSlot("u1")
	if err != nil {
		t.Fatalf("slot 2 failed: %v", err)
	}
	if _, err := svc.acquireStreamSlot("u1"); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("3rd per-user slot: expected CodeResourceExhausted, got %v", err)
	}

	rel3, err := svc.acquireStreamSlot("u2")
	if err != nil {
		t.Fatalf("other user slot failed: %v", err)
	}
	if _, err := svc.acquireStreamSlot("u3"); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("4th global slot: expected CodeResourceExhausted, got %v", err)
	}

	rel1()
	rel4, err := svc.acquireStreamSlot("u1")
	if err != nil {
		t.Fatalf("slot after release failed: %v", err)
	}
	rel2()
	rel3()
	rel4()
}

func TestMatchesPanelSubscriptionCombinedServerAndNodeFilters(t *testing.T) {
	acl := &panelAcl{
		userID:           "u1",
		canReadServers:   true,
		allServers:       true,
		canReadNodes:     true,
		allNodes:         true,
		canReadGroups:    true,
		allGroups:        true,
		includeJobs:      true,
		includeAllJobs:   false,
	}
	req := &services.PanelSubscribeRequest{
		ServerIds: []string{"srv-1"},
		NodeIds:   []string{"node-1"},
	}

	if !matchesPanelSubscription(statusEvent("srv-1"), req, acl) {
		t.Fatal("expected matching server event to pass when both serverIds and nodeIds are set")
	}
	if matchesPanelSubscription(statusEvent("srv-2"), req, acl) {
		t.Fatal("expected non-matching server event to be dropped")
	}
	if !matchesPanelSubscription(nodeHeartbeatEvent("node-1"), req, acl) {
		t.Fatal("expected matching node event to pass when both serverIds and nodeIds are set")
	}
	if matchesPanelSubscription(nodeHeartbeatEvent("node-2"), req, acl) {
		t.Fatal("expected non-matching node event to be dropped")
	}

	// Job events respect includeAllJobs revocation & createdBy ownership.
	ownJob := &services.PanelEvent{Event: &services.PanelEvent_JobUpdated{
		JobUpdated: &types.Job{Id: "j1", CreatedBy: strPtr("u1")},
	}}
	otherJob := &services.PanelEvent{Event: &services.PanelEvent_JobUpdated{
		JobUpdated: &types.Job{Id: "j2", CreatedBy: strPtr("u2")},
	}}
	sysJob := &services.PanelEvent{Event: &services.PanelEvent_JobUpdated{
		JobUpdated: &types.Job{Id: "j3"},
	}}
	if !matchesPanelSubscription(ownJob, req, acl) {
		t.Fatal("expected own job event to match")
	}
	if matchesPanelSubscription(otherJob, req, acl) {
		t.Fatal("expected other user's job event to be dropped when includeAllJobs is false")
	}
	if matchesPanelSubscription(sysJob, req, acl) {
		t.Fatal("expected system job event (nil createdBy) to be dropped when includeAllJobs is false")
	}
}
