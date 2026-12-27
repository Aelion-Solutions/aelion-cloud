// acl.go ports the ACL-scoping helpers from backend/rpc/panel-service.ts:
// resolvePanelSubscribeAcl, matchesPanelSubscription, matchesLogFilter and
// the event field extractors used to scope the Subscribe/SubscribeLogs
// streams to what the caller is allowed to see.
package panelservice

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// panelAcl mirrors PanelSubscribeAcl. It is owned by a single Subscribe
// call's consuming goroutine, which may mutate allowedServerIDs in place
// when a serverCreated event is observed (ports the push closure's
// "newly created servers are not in the ACL snapshot from subscribe time"
// handling) - no locking is needed as long as only that goroutine touches it.
type panelAcl struct {
	userID string

	canReadServers   bool
	allServers       bool
	allowedServerIDs map[string]struct{}

	canReadGroups   bool
	allGroups       bool
	allowedGroupIDs map[string]struct{}

	canReadNodes   bool
	allNodes       bool
	allowedNodeIDs map[string]struct{}

	includeJobs    bool
	includeAllJobs bool
}

func setOf(ids []string) map[string]struct{} {
	m := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		m[id] = struct{}{}
	}
	return m
}

func containsStr(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

// resolvePanelSubscribeAcl ports resolvePanelSubscribeAcl: the impure shell
// that performs the permission/ACL lookups, then delegates to buildPanelAcl
// (pure, unit-testable) for the composition logic.
func (s *Service) resolvePanelSubscribeAcl(ctx context.Context, user *auth.Claims, req *services.PanelSubscribeRequest) (*panelAcl, error) {
	canReadServers, err := s.hasCallerPermission(ctx, user, "servers.read")
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	canReadGroups, err := s.hasCallerPermission(ctx, user, "server_groups.read")
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	canReadNodes, err := s.hasCallerPermission(ctx, user, "nodes.read")
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	canReadJobs, err := s.hasCallerPermission(ctx, user, "jobs.read")
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	canReadAllJobs, err := s.hasCallerPermission(ctx, user, "jobs.read.all")
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	if req.GetIncludeJobs() && !canReadJobs {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("permission denied: jobs.read required"))
	}

	var allServers bool
	var allowedServerIDs []string
	if canReadServers {
		var err error
		allServers, allowedServerIDs, err = s.access.AccessibleServerIDs(ctx, user.UserID, servers.AccessViewer)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
	}

	// NOTE: group CRUD/membership management is not ported to Go yet
	// (Go backend has no `groups` service), so no PanelEvent currently
	// carries a groupId - matchesPanelSubscription's group branch is
	// therefore dead code in practice today. The ACL resolution itself
	// (AccessibleGroupIDs, ported from getAccessibleGroupIds) is fully
	// wired against the existing server_groups/group_members tables so it
	// activates automatically once group events are published.
	var allGroups bool
	var allowedGroupIDs []string
	if canReadGroups {
		var err error
		allGroups, allowedGroupIDs, err = s.access.AccessibleGroupIDs(ctx, user.UserID, servers.AccessViewer)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
	}

	return buildPanelAcl(req, panelAclInputs{
		userID:               user.UserID,
		canReadServers:       canReadServers,
		accessibleAllServers: allServers,
		accessibleServerIDs:  allowedServerIDs,
		canReadGroups:        canReadGroups,
		allGroups:            allGroups,
		accessibleGroupIDs:   allowedGroupIDs,
		canReadNodes:         canReadNodes,
		canReadJobs:          canReadJobs,
		canReadAllJobs:       canReadAllJobs,
	}), nil
}

// panelAclInputs carries the already-resolved permission/ACL query results
// into the pure composition step (buildPanelAcl), keeping the branching
// logic in resolvePanelSubscribeAcl unit-testable without a database.
type panelAclInputs struct {
	userID               string
	canReadServers       bool
	accessibleAllServers bool
	accessibleServerIDs  []string
	canReadGroups        bool
	allGroups            bool
	accessibleGroupIDs   []string
	canReadNodes         bool
	canReadJobs          bool
	canReadAllJobs       bool
}

// buildPanelAcl ports the pure composition tail of resolvePanelSubscribeAcl:
// narrowing accessible-server IDs by the request's explicit serverIds
// filter, and turning the request's nodeIds into an explicit allow-list.
func buildPanelAcl(req *services.PanelSubscribeRequest, in panelAclInputs) *panelAcl {
	allServers := in.accessibleAllServers
	allowedServerIDs := setOf(in.accessibleServerIDs)

	if in.canReadServers && len(req.GetServerIds()) > 0 {
		filtered := make(map[string]struct{})
		for _, id := range req.GetServerIds() {
			if allServers {
				filtered[id] = struct{}{}
				continue
			}
			if _, ok := allowedServerIDs[id]; ok {
				filtered[id] = struct{}{}
			}
		}
		allowedServerIDs = filtered
		allServers = false
	}

	allNodes := in.canReadNodes
	allowedNodeIDs := map[string]struct{}{}
	if in.canReadNodes && len(req.GetNodeIds()) > 0 {
		allowedNodeIDs = setOf(req.GetNodeIds())
		allNodes = false
	}

	return &panelAcl{
		userID:           in.userID,
		canReadServers:   in.canReadServers,
		allServers:       allServers,
		allowedServerIDs: allowedServerIDs,
		canReadGroups:    in.canReadGroups,
		allGroups:        in.allGroups,
		allowedGroupIDs:  setOf(in.accessibleGroupIDs),
		canReadNodes:     in.canReadNodes,
		allNodes:         allNodes,
		allowedNodeIDs:   allowedNodeIDs,
		includeJobs:      req.GetIncludeJobs() && in.canReadJobs,
		includeAllJobs:   req.GetIncludeAllJobs() && in.canReadAllJobs,
	}
}

// extractServerID ports extractServerId.
func extractServerID(event *services.PanelEvent) string {
	switch e := event.GetEvent().(type) {
	case *services.PanelEvent_ServerStatusChanged:
		return e.ServerStatusChanged.GetServerId()
	case *services.PanelEvent_ServerStats:
		return e.ServerStats.GetServerId()
	case *services.PanelEvent_ServerCreated:
		return e.ServerCreated.GetId()
	case *services.PanelEvent_ServerUpdated:
		return e.ServerUpdated.GetId()
	case *services.PanelEvent_ServerDeleted:
		return e.ServerDeleted
	case *services.PanelEvent_ProvisionProgress:
		return e.ProvisionProgress.GetServerId()
	case *services.PanelEvent_TemplateApplyProgress:
		return e.TemplateApplyProgress.GetServerId()
	default:
		return ""
	}
}

// extractGroupID ports extractGroupId.
func extractGroupID(event *services.PanelEvent) string {
	switch e := event.GetEvent().(type) {
	case *services.PanelEvent_GroupCreated:
		return e.GroupCreated.GetId()
	case *services.PanelEvent_GroupUpdated:
		return e.GroupUpdated.GetId()
	case *services.PanelEvent_GroupDeleted:
		return e.GroupDeleted
	default:
		return ""
	}
}

// extractNodeID ports extractNodeId.
func extractNodeID(event *services.PanelEvent) string {
	switch e := event.GetEvent().(type) {
	case *services.PanelEvent_NodeStatusChanged:
		return e.NodeStatusChanged.GetNodeId()
	case *services.PanelEvent_NodeHeartbeat:
		return e.NodeHeartbeat.GetNodeId()
	case *services.PanelEvent_NodeConnected:
		return e.NodeConnected
	case *services.PanelEvent_NodeDisconnected:
		return e.NodeDisconnected
	case *services.PanelEvent_NodeRegistered:
		return e.NodeRegistered.GetNodeId()
	case *services.PanelEvent_NodeLocked:
		return e.NodeLocked.GetNodeId()
	case *services.PanelEvent_NodeUpdated:
		return e.NodeUpdated.GetId()
	case *services.PanelEvent_ProvisionProgress:
		return e.ProvisionProgress.GetNodeId()
	case *services.PanelEvent_TemplateSyncProgress:
		return e.TemplateSyncProgress.GetNodeId()
	case *services.PanelEvent_TemplateApplyProgress:
		return e.TemplateApplyProgress.GetNodeId()
	default:
		return ""
	}
}

// isNodeHardware reports the 'nodeHardware' oneof case.
func isNodeHardware(event *services.PanelEvent) bool {
	_, ok := event.GetEvent().(*services.PanelEvent_NodeHardware)
	return ok
}

// isJobUpdated reports the 'jobUpdated' oneof case.
func isJobUpdated(event *services.PanelEvent) bool {
	_, ok := event.GetEvent().(*services.PanelEvent_JobUpdated)
	return ok
}

// matchesPanelSubscription ports matchesPanelSubscription exactly,
// including its redundant-looking final filter pass (kept for parity with
// the source's branching so future TS changes are easy to diff against).
func matchesPanelSubscription(event *services.PanelEvent, req *services.PanelSubscribeRequest, acl *panelAcl) bool {
	if isJobUpdated(event) {
		if !acl.includeJobs {
			return false
		}
		if acl.includeAllJobs {
			return true
		}
		if acl.userID == "" {
			return true
		}
		createdBy := event.GetJobUpdated().GetCreatedBy()
		return createdBy != "" && createdBy == acl.userID
	}

	serverID := extractServerID(event)
	groupID := extractGroupID(event)
	nodeID := extractNodeID(event)

	if serverID != "" {
		if !acl.canReadServers {
			return false
		}
		if !acl.allServers {
			if _, ok := acl.allowedServerIDs[serverID]; !ok {
				return false
			}
		}
	}

	if groupID != "" {
		if !acl.canReadGroups {
			return false
		}
		if !acl.allGroups {
			if _, ok := acl.allowedGroupIDs[groupID]; !ok {
				return false
			}
		}
	}

	if nodeID != "" && serverID == "" {
		if !acl.canReadNodes {
			return false
		}
		if !acl.allNodes {
			if _, ok := acl.allowedNodeIDs[nodeID]; !ok {
				return false
			}
		}
	}

	if isNodeHardware(event) {
		if !acl.canReadNodes {
			return false
		}
		if !acl.allNodes && len(acl.allowedNodeIDs) > 0 {
			return false
		}
	}

	if serverID == "" && groupID == "" && nodeID == "" && !isNodeHardware(event) {
		return acl.canReadServers || acl.canReadGroups || acl.canReadNodes
	}

	serverFilter := len(req.GetServerIds()) > 0
	nodeFilter := len(req.GetNodeIds()) > 0

	if !serverFilter && !nodeFilter {
		return true
	}

	if serverID != "" {
		if serverFilter && !containsStr(req.GetServerIds(), serverID) {
			return false
		}
		if nodeID != "" && nodeFilter && !containsStr(req.GetNodeIds(), nodeID) {
			return false
		}
		return serverFilter || (nodeID != "" && nodeFilter)
	}

	if nodeID != "" {
		return nodeFilter && containsStr(req.GetNodeIds(), nodeID)
	}

	if groupID != "" {
		return true
	}

	return false
}

// matchesLogFilter ports matchesLogFilter.
func matchesLogFilter(entry *types.LogEntry, filter *types.LogQueryParams) bool {
	if filter == nil {
		return true
	}
	if len(filter.GetSource()) > 0 {
		match := false
		for _, s := range filter.GetSource() {
			if s == entry.GetSource() {
				match = true
				break
			}
		}
		if !match {
			return false
		}
	}
	if len(filter.GetLevel()) > 0 {
		match := false
		for _, l := range filter.GetLevel() {
			if l == entry.GetLevel() {
				match = true
				break
			}
		}
		if !match {
			return false
		}
	}
	if filter.GetNodeId() != "" && entry.GetNodeId() != filter.GetNodeId() {
		return false
	}
	if filter.GetServerId() != "" && entry.GetServerId() != filter.GetServerId() {
		return false
	}
	return true
}
