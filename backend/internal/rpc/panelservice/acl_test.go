package panelservice

import (
	"testing"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

func statusEvent(serverID string) *services.PanelEvent {
	return &services.PanelEvent{Event: &services.PanelEvent_ServerStatusChanged{
		ServerStatusChanged: &types.ServerStatusEvent{ServerId: serverID},
	}}
}

func groupEvent(groupID string) *services.PanelEvent {
	return &services.PanelEvent{Event: &services.PanelEvent_GroupDeleted{GroupDeleted: groupID}}
}

func nodeHeartbeatEvent(nodeID string) *services.PanelEvent {
	return &services.PanelEvent{Event: &services.PanelEvent_NodeHeartbeat{
		NodeHeartbeat: &types.NodeHeartbeat{NodeId: nodeID},
	}}
}

func nodeHardwareEvent() *services.PanelEvent {
	return &services.PanelEvent{Event: &services.PanelEvent_NodeHardware{
		NodeHardware: &types.DetectedHardware{},
	}}
}

func jobUpdatedEvent() *services.PanelEvent {
	return &services.PanelEvent{Event: &services.PanelEvent_JobUpdated{}}
}

func TestBuildPanelAcl_NoRequestFilters(t *testing.T) {
	acl := buildPanelAcl(&services.PanelSubscribeRequest{}, panelAclInputs{
		canReadServers:       true,
		accessibleAllServers: false,
		accessibleServerIDs:  []string{"srv-1", "srv-2"},
		canReadNodes:         true,
	})

	if acl.allServers {
		t.Fatalf("expected allServers to remain false when the caller is not admin-scoped")
	}
	if _, ok := acl.allowedServerIDs["srv-1"]; !ok {
		t.Fatalf("expected srv-1 to be in the accessible set")
	}
	if !acl.allNodes {
		t.Fatalf("expected allNodes to default true (no nodeIds filter in the request)")
	}
}

func TestBuildPanelAcl_ServerIDsFilterNarrowsToIntersection(t *testing.T) {
	acl := buildPanelAcl(&services.PanelSubscribeRequest{ServerIds: []string{"srv-2", "srv-3"}}, panelAclInputs{
		canReadServers:       true,
		accessibleAllServers: false,
		accessibleServerIDs:  []string{"srv-1", "srv-2"},
	})

	if _, ok := acl.allowedServerIDs["srv-2"]; !ok {
		t.Fatalf("srv-2 is both accessible and requested, must be allowed")
	}
	if _, ok := acl.allowedServerIDs["srv-3"]; ok {
		t.Fatalf("srv-3 was requested but not accessible, must not be allowed")
	}
	if _, ok := acl.allowedServerIDs["srv-1"]; ok {
		t.Fatalf("srv-1 is accessible but not requested, must be excluded by the explicit filter")
	}
}

func TestBuildPanelAcl_ServerIDsFilterWithAdminBypass(t *testing.T) {
	acl := buildPanelAcl(&services.PanelSubscribeRequest{ServerIds: []string{"srv-9"}}, panelAclInputs{
		canReadServers:       true,
		accessibleAllServers: true, // admin bypass
	})

	if acl.allServers {
		t.Fatalf("an explicit serverIds filter must narrow even an admin's allServers scope")
	}
	if _, ok := acl.allowedServerIDs["srv-9"]; !ok {
		t.Fatalf("expected the requested server to be allowed under admin bypass")
	}
}

func TestBuildPanelAcl_NodeIDsFilter(t *testing.T) {
	acl := buildPanelAcl(&services.PanelSubscribeRequest{NodeIds: []string{"node-1"}}, panelAclInputs{
		canReadNodes: true,
	})
	if acl.allNodes {
		t.Fatalf("an explicit nodeIds filter must turn off allNodes")
	}
	if _, ok := acl.allowedNodeIDs["node-1"]; !ok {
		t.Fatalf("expected node-1 to be in the allow-list")
	}
}

func TestBuildPanelAcl_IncludeJobsRequiresPermission(t *testing.T) {
	acl := buildPanelAcl(&services.PanelSubscribeRequest{IncludeJobs: true}, panelAclInputs{canReadJobs: false})
	if acl.includeJobs {
		t.Fatalf("includeJobs must require canReadJobs")
	}

	acl = buildPanelAcl(&services.PanelSubscribeRequest{IncludeJobs: true}, panelAclInputs{canReadJobs: true})
	if !acl.includeJobs {
		t.Fatalf("includeJobs should be true when requested and permitted")
	}
}

func TestMatchesPanelSubscription_ServerACLDenied(t *testing.T) {
	acl := &panelAcl{canReadServers: false}
	if matchesPanelSubscription(statusEvent("srv-1"), &services.PanelSubscribeRequest{}, acl) {
		t.Fatalf("a server event must be dropped when the caller cannot read servers")
	}
}

func TestMatchesPanelSubscription_ServerNotInAllowedSet(t *testing.T) {
	acl := &panelAcl{canReadServers: true, allowedServerIDs: setOf([]string{"srv-2"})}
	if matchesPanelSubscription(statusEvent("srv-1"), &services.PanelSubscribeRequest{}, acl) {
		t.Fatalf("a server event outside the allowed set must be dropped")
	}
	if !matchesPanelSubscription(statusEvent("srv-2"), &services.PanelSubscribeRequest{}, acl) {
		t.Fatalf("a server event inside the allowed set must be delivered")
	}
}

func TestMatchesPanelSubscription_AllServersBypassesAllowedSet(t *testing.T) {
	acl := &panelAcl{canReadServers: true, allServers: true, allowedServerIDs: map[string]struct{}{}}
	if !matchesPanelSubscription(statusEvent("srv-anything"), &services.PanelSubscribeRequest{}, acl) {
		t.Fatalf("allServers must bypass the allow-list")
	}
}

func TestMatchesPanelSubscription_ExplicitServerIDsRequestFilter(t *testing.T) {
	acl := &panelAcl{canReadServers: true, allServers: true}
	req := &services.PanelSubscribeRequest{ServerIds: []string{"srv-1"}}
	if !matchesPanelSubscription(statusEvent("srv-1"), req, acl) {
		t.Fatalf("expected the explicitly requested server to match")
	}
	if matchesPanelSubscription(statusEvent("srv-2"), req, acl) {
		t.Fatalf("expected a server outside the request's serverIds filter to be dropped")
	}
}

func TestMatchesPanelSubscription_GroupACL(t *testing.T) {
	acl := &panelAcl{canReadGroups: true, allowedGroupIDs: setOf([]string{"grp-1"})}
	if !matchesPanelSubscription(groupEvent("grp-1"), &services.PanelSubscribeRequest{}, acl) {
		t.Fatalf("expected an accessible group event to match")
	}
	if matchesPanelSubscription(groupEvent("grp-2"), &services.PanelSubscribeRequest{}, acl) {
		t.Fatalf("expected an inaccessible group event to be dropped")
	}
}

func TestMatchesPanelSubscription_NodeHardwareRequiresUnfilteredNodeAccess(t *testing.T) {
	acl := &panelAcl{canReadNodes: true, allNodes: true}
	if !matchesPanelSubscription(nodeHardwareEvent(), &services.PanelSubscribeRequest{}, acl) {
		t.Fatalf("nodeHardware should be visible when the caller can read all nodes")
	}

	scoped := &panelAcl{canReadNodes: true, allNodes: false, allowedNodeIDs: setOf([]string{"node-1"})}
	if matchesPanelSubscription(nodeHardwareEvent(), &services.PanelSubscribeRequest{}, scoped) {
		t.Fatalf("nodeHardware carries no nodeId, so a node-scoped caller must not receive it")
	}
}

func TestMatchesPanelSubscription_NodeHeartbeatScoped(t *testing.T) {
	acl := &panelAcl{canReadNodes: true, allowedNodeIDs: setOf([]string{"node-1"})}
	if !matchesPanelSubscription(nodeHeartbeatEvent("node-1"), &services.PanelSubscribeRequest{}, acl) {
		t.Fatalf("expected the allowed node's heartbeat to match")
	}
	if matchesPanelSubscription(nodeHeartbeatEvent("node-2"), &services.PanelSubscribeRequest{}, acl) {
		t.Fatalf("expected a non-allowed node's heartbeat to be dropped")
	}
}

func TestMatchesPanelSubscription_JobUpdatedGatedByIncludeJobs(t *testing.T) {
	if matchesPanelSubscription(jobUpdatedEvent(), &services.PanelSubscribeRequest{}, &panelAcl{includeJobs: false}) {
		t.Fatalf("jobUpdated must be dropped when includeJobs is false")
	}
	if !matchesPanelSubscription(jobUpdatedEvent(), &services.PanelSubscribeRequest{}, &panelAcl{includeJobs: true}) {
		t.Fatalf("jobUpdated must be delivered when includeJobs is true")
	}
}

func TestMatchesLogFilter(t *testing.T) {
	entry := &types.LogEntry{
		Source:   types.LogSource_LOG_SOURCE_RPC,
		Level:    types.LogLevel_LOG_LEVEL_INFO,
		NodeId:   strPtr("node-1"),
		ServerId: strPtr("srv-1"),
	}

	if !matchesLogFilter(entry, nil) {
		t.Fatalf("a nil filter should match everything")
	}

	if !matchesLogFilter(entry, &types.LogQueryParams{Source: []types.LogSource{types.LogSource_LOG_SOURCE_RPC}}) {
		t.Fatalf("expected a matching source filter to pass")
	}
	if matchesLogFilter(entry, &types.LogQueryParams{Source: []types.LogSource{types.LogSource_LOG_SOURCE_DAEMON}}) {
		t.Fatalf("expected a non-matching source filter to reject")
	}

	if !matchesLogFilter(entry, &types.LogQueryParams{Level: []types.LogLevel{types.LogLevel_LOG_LEVEL_INFO}}) {
		t.Fatalf("expected a matching level filter to pass")
	}
	if matchesLogFilter(entry, &types.LogQueryParams{Level: []types.LogLevel{types.LogLevel_LOG_LEVEL_ERROR}}) {
		t.Fatalf("expected a non-matching level filter to reject")
	}

	if !matchesLogFilter(entry, &types.LogQueryParams{NodeId: strPtr("node-1")}) {
		t.Fatalf("expected a matching nodeId filter to pass")
	}
	if matchesLogFilter(entry, &types.LogQueryParams{NodeId: strPtr("node-2")}) {
		t.Fatalf("expected a non-matching nodeId filter to reject")
	}

	if !matchesLogFilter(entry, &types.LogQueryParams{ServerId: strPtr("srv-1")}) {
		t.Fatalf("expected a matching serverId filter to pass")
	}
	if matchesLogFilter(entry, &types.LogQueryParams{ServerId: strPtr("srv-2")}) {
		t.Fatalf("expected a non-matching serverId filter to reject")
	}
}

func strPtr(s string) *string { return &s }
