// Package panelservice ports backend/rpc/panel-service.ts: the
// PanelService Connect handlers (Subscribe, OpenConsole, SendConsoleCommand,
// SubscribeLogs) that back the dashboard's live event stream, console tab
// and admin log viewer.
package panelservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services/cloudv2connect"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Service implements cloudv2connect.PanelServiceHandler (ports
// panelServiceHandlers).
type Service struct {
	q       *db.Queries
	roles   *roles.Service
	access  *servers.AccessService
	console *console.Service
	stats   *servers.StatsCache
	nodes   *nodes.Manager
	bus     *eventbus.Bus
	limiter *servers.ConsoleCommandLimiter
	audit   *audit.Logger
	log     *slog.Logger
}

func New(
	q *db.Queries,
	rolesSvc *roles.Service,
	accessSvc *servers.AccessService,
	consoleSvc *console.Service,
	stats *servers.StatsCache,
	nodeManager *nodes.Manager,
	bus *eventbus.Bus,
	limiter *servers.ConsoleCommandLimiter,
	auditLogger *audit.Logger,
) *Service {
	return &Service{
		q:       q,
		roles:   rolesSvc,
		access:  accessSvc,
		console: consoleSvc,
		stats:   stats,
		nodes:   nodeManager,
		bus:     bus,
		limiter: limiter,
		audit:   auditLogger,
		log:     applog.With("rpc"),
	}
}

var _ cloudv2connect.PanelServiceHandler = (*Service)(nil)

// Subscribe ports panelServiceHandlers.subscribe: an ACL-scoped fan-out of
// the panel event bus, replaying cached server stats before switching to
// live events.
func (s *Service) Subscribe(ctx context.Context, req *connect.Request[services.PanelSubscribeRequest], stream *connect.ServerStream[services.PanelEvent]) error {
	user, err := UserFromContext(ctx)
	if err != nil {
		return err
	}

	acl, err := s.resolvePanelSubscribeAcl(ctx, user, req.Msg)
	if err != nil {
		return err
	}

	ch, unsubscribe := s.bus.SubscribePanelForUser(eventbus.PanelSubscribeOpts{
		UserID:         user.UserID,
		IncludeJobs:    acl.includeJobs,
		IncludeAllJobs: acl.includeAllJobs,
	})
	defer unsubscribe()

	s.log.Info(fmt.Sprintf("%s subscribed to panel RPC stream", user.Username), "source", "rpc", "userId", user.UserID)

	// Replay last known daemon stats so Metrics is not blank until the next push.
	if acl.canReadServers {
		cached := s.stats.List(func(serverID string) bool {
			if acl.allServers {
				return true
			}
			_, ok := acl.allowedServerIDs[serverID]
			return ok
		})
		for _, stat := range cached {
			if err := stream.Send(&services.PanelEvent{Event: &services.PanelEvent_ServerStats{ServerStats: stat}}); err != nil {
				return nil
			}
		}
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-ch:
			if !ok {
				return nil
			}
			s.reconcileLivePanelAcl(ctx, user.UserID, event, acl)
			if !matchesPanelSubscription(event, req.Msg, acl) {
				continue
			}
			if err := stream.Send(event); err != nil {
				return nil
			}
			pruneDeletedFromPanelAcl(event, acl)
		}
	}
}

// reconcileLivePanelAcl updates a non-admin subscriber's in-memory ACL cache
// against live DB authorization checks when servers or groups are created or
// updated, preventing cross-tenant live event leaks (P0-12).
func (s *Service) reconcileLivePanelAcl(ctx context.Context, userID string, event *services.PanelEvent, acl *panelAcl) {
	switch ev := event.GetEvent().(type) {
	case *services.PanelEvent_ServerCreated:
		if !acl.canReadServers || acl.allServers {
			return
		}
		if id := ev.ServerCreated.GetId(); id != "" {
			if ok, err := s.access.CanAccessServer(ctx, userID, id, servers.AccessViewer); err == nil && ok {
				acl.allowedServerIDs[id] = struct{}{}
			}
		}
	case *services.PanelEvent_ServerUpdated:
		if !acl.canReadServers || acl.allServers {
			return
		}
		if id := ev.ServerUpdated.GetId(); id != "" {
			ok, err := s.access.CanAccessServer(ctx, userID, id, servers.AccessViewer)
			if err != nil {
				return
			}
			if ok {
				acl.allowedServerIDs[id] = struct{}{}
			} else {
				delete(acl.allowedServerIDs, id)
			}
		}
	case *services.PanelEvent_GroupCreated:
		if !acl.canReadGroups || acl.allGroups {
			return
		}
		if id := ev.GroupCreated.GetId(); id != "" {
			if ok, err := s.access.CanAccessGroup(ctx, userID, id, servers.AccessViewer); err == nil && ok {
				acl.allowedGroupIDs[id] = struct{}{}
			}
		}
	case *services.PanelEvent_GroupUpdated:
		if !acl.canReadGroups || acl.allGroups {
			return
		}
		if id := ev.GroupUpdated.GetId(); id != "" {
			ok, err := s.access.CanAccessGroup(ctx, userID, id, servers.AccessViewer)
			if err != nil {
				return
			}
			if ok {
				acl.allowedGroupIDs[id] = struct{}{}
			} else {
				delete(acl.allowedGroupIDs, id)
			}
		}
	}
}

func pruneDeletedFromPanelAcl(event *services.PanelEvent, acl *panelAcl) {
	switch ev := event.GetEvent().(type) {
	case *services.PanelEvent_ServerDeleted:
		if ev.ServerDeleted != "" {
			delete(acl.allowedServerIDs, ev.ServerDeleted)
		}
	case *services.PanelEvent_GroupDeleted:
		if ev.GroupDeleted != "" {
			delete(acl.allowedGroupIDs, ev.GroupDeleted)
		}
	}
}

// consoleAccess mirrors getConsoleAccessContext's return shape.
type consoleAccess struct {
	allowed bool
	error   string
	server  *consoleServerInfo
}

type consoleServerInfo struct {
	id     string
	name   string
	nodeID string
}

// hasCallerPermission checks whether the authenticated caller holds perm.
// For API-key callers, ONLY the key's explicit scoped permissions are checked
// (never inheriting the owner's role permissions).
func (s *Service) hasCallerPermission(ctx context.Context, user *auth.Claims, perm string) (bool, error) {
	if p := PrincipalFromContext(ctx); p != nil && p.Method == auth.MethodAPIKey {
		return auth.HasAllPermissions([]string{perm}, p.Permissions), nil
	}
	return s.roles.HasPermission(ctx, user.UserID, perm)
}

func (s *Service) hasAnyCallerPermission(ctx context.Context, user *auth.Claims, perms ...string) (bool, error) {
	for _, perm := range perms {
		ok, err := s.hasCallerPermission(ctx, user, perm)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

func isAPIKeyCaller(ctx context.Context) bool {
	p := PrincipalFromContext(ctx)
	return p != nil && p.Method == auth.MethodAPIKey
}

// getConsoleAccessContext validates RBAC + per-server ACL for OpenConsole
// (readOnly=true) or SendConsoleCommand (readOnly=false).
func (s *Service) getConsoleAccessContext(ctx context.Context, user *auth.Claims, serverID string, header http.Header, readOnly bool) (consoleAccess, error) {
	apiKey := isAPIKeyCaller(ctx)
	var hasPermission bool
	var err error
	var requiredPermLabel string
	var requiredAccessLevel types.ServerAccessLevel

	if apiKey {
		if readOnly {
			hasPermission, err = s.hasAnyCallerPermission(ctx, user, "servers.read", "servers.console")
			requiredPermLabel = "servers.read"
			requiredAccessLevel = servers.AccessViewer
		} else {
			hasPermission, err = s.hasCallerPermission(ctx, user, "servers.execute")
			requiredPermLabel = "servers.execute"
			requiredAccessLevel = servers.AccessOperator
		}
	} else {
		hasPermission, err = s.roles.HasPermission(ctx, user.UserID, "servers.console")
		requiredPermLabel = "servers.console"
		requiredAccessLevel = servers.AccessOperator
	}
	if err != nil {
		return consoleAccess{}, connect.NewError(connect.CodeInternal, err)
	}
	if !hasPermission {
		return consoleAccess{allowed: false, error: "Permission denied: " + requiredPermLabel + " required"}, nil
	}

	row, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return consoleAccess{allowed: false, error: "Server not found"}, nil
	}
	if err != nil {
		return consoleAccess{}, connect.NewError(connect.CodeInternal, err)
	}
	info := &consoleServerInfo{id: row.ID, name: row.Name, nodeID: row.NodeID}

	hasACL, err := s.access.CanAccessServer(ctx, user.UserID, serverID, requiredAccessLevel)
	if err != nil {
		return consoleAccess{}, connect.NewError(connect.CodeInternal, err)
	}
	if !hasACL {
		reason := "server ACL denied: operator access required"
		errMsg := "Server console access denied. Operator or owner access is required for this server."
		if requiredAccessLevel == servers.AccessViewer {
			reason = "server ACL denied: viewer access required"
			errMsg = "Server console access denied. Viewer access is required for this server."
		}
		s.audit.Log(audit.Entry{
			UserID:     user.UserID,
			Username:   user.Username,
			Action:     "unauthorized_console_access",
			Resource:   "servers",
			ResourceID: serverID,
			Details: map[string]any{
				"attempted":  "console_access",
				"serverName": info.name,
				"reason":     reason,
			},
			UserAgent: header.Get("user-agent"),
		})
		return consoleAccess{
			allowed: false,
			error:   errMsg,
			server:  info,
		}, nil
	}

	return consoleAccess{allowed: true, server: info}, nil
}

// consoleTimestampLayout matches console.Message.Timestamp's format
// (rowToMessage in internal/services/console).
const consoleTimestampLayout = "2006-01-02T15:04:05.000Z"

// toConsoleLine ports toConsoleLine.
func toConsoleLine(message console.Message) *types.ConsoleLine {
	ts, err := time.Parse(consoleTimestampLayout, message.Timestamp)
	if err != nil {
		ts = time.Now().UTC()
	}
	return &types.ConsoleLine{
		ServerId:  message.ServerID,
		Timestamp: timestamppb.New(ts),
		Type:      message.Type,
		Content:   message.Content,
	}
}

// OpenConsole ports panelServiceHandlers.openConsole: auth + operator ACL,
// then DB history followed by live console-bus events.
func (s *Service) OpenConsole(ctx context.Context, req *connect.Request[types.ConsoleOpenRequest], stream *connect.ServerStream[types.ConsoleEvent]) error {
	user, err := UserFromContext(ctx)
	if err != nil {
		return err
	}
	serverID := req.Msg.GetServerId()

	access, err := s.getConsoleAccessContext(ctx, user, serverID, req.Header(), true)
	if err != nil {
		return err
	}
	if !access.allowed {
		errMsg := access.error
		if errMsg == "" {
			errMsg = "Console access denied"
		}
		_ = stream.Send(&types.ConsoleEvent{Event: &types.ConsoleEvent_Error{Error: &types.Error{
			Code:    "FORBIDDEN",
			Message: errMsg,
			Details: map[string]string{},
		}}})
		return nil
	}

	latest, err := s.console.GetLatestMessages(ctx, serverID, 100)
	if err != nil {
		return connect.NewError(connect.CodeInternal, err)
	}
	ch, unsubscribe := s.bus.SubscribeConsole(serverID)
	defer unsubscribe()

	lines := make([]*types.ConsoleLine, 0, len(latest.Messages))
	for _, m := range latest.Messages {
		lines = append(lines, toConsoleLine(m))
	}
	if err := stream.Send(&types.ConsoleEvent{Event: &types.ConsoleEvent_History{History: &types.ConsoleHistory{Lines: lines}}}); err != nil {
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(event); err != nil {
				return nil
			}
		}
	}
}

// SendConsoleCommand ports panelServiceHandlers.sendConsoleCommand:
// operator-ACL + rate-limit gated command dispatch, echoing the command
// line to the console bus before the daemon round-trip.
func (s *Service) SendConsoleCommand(ctx context.Context, req *connect.Request[types.ConsoleCommand]) (*connect.Response[types.ActionResult], error) {
	user, err := UserFromContext(ctx)
	if err != nil {
		return nil, err
	}
	serverID := req.Msg.GetServerId()

	access, err := s.getConsoleAccessContext(ctx, user, serverID, req.Header(), false)
	if err != nil {
		return nil, err
	}
	if !access.allowed || access.server == nil {
		errMsg := access.error
		if errMsg == "" {
			errMsg = "Console access denied"
		}
		return connect.NewResponse(&types.ActionResult{Success: false, Error: &errMsg}), nil
	}

	if !s.limiter.Allow(ctx, user.UserID, serverID) {
		errMsg := fmt.Sprintf("Too many console commands. Max %d commands per %d seconds.",
			servers.ConsoleCommandMaxPerWindow, int(servers.ConsoleCommandWindow/time.Second))
		return connect.NewResponse(&types.ActionResult{Success: false, Error: &errMsg}), nil
	}

	commandText := strings.TrimSpace(req.Msg.GetCommand())
	if commandText == "" {
		errMsg := "Command cannot be empty"
		return connect.NewResponse(&types.ActionResult{Success: false, Error: &errMsg}), nil
	}

	echoedLine := &types.ConsoleLine{
		ServerId:  serverID,
		Timestamp: timestamppb.New(time.Now()),
		Type:      types.ConsoleLineType_CONSOLE_LINE_COMMAND,
		Content:   "> " + commandText,
	}

	if err := s.console.AddMessage(ctx, serverID, types.ConsoleLineType_CONSOLE_LINE_COMMAND, "> "+commandText); err != nil {
		s.log.Error("Failed to persist console command echo", "serverId", serverID, "error", err)
	}
	s.bus.PublishConsole(serverID, &types.ConsoleEvent{Event: &types.ConsoleEvent_Line{Line: echoedLine}})

	result := s.nodes.RequestNodeControl(ctx, access.server.nodeID, controls.ConsoleCommandFromPayload(serverID, commandText, user.UserID), 0, false)

	actionResult := &types.ActionResult{}
	if result == nil {
		actionResult.Success = false
		notConnected := "Node not connected"
		actionResult.Error = &notConnected
	} else {
		actionResult.Success = result.Success
		if result.Error != "" {
			actionResult.Error = &result.Error
		}
	}

	s.audit.Log(audit.Entry{
		UserID:     user.UserID,
		Username:   user.Username,
		Action:     "command",
		Resource:   "console",
		ResourceID: serverID,
		Details:    map[string]any{"command": commandText},
		UserAgent:  req.Header().Get("user-agent"),
	})

	return connect.NewResponse(actionResult), nil
}

// SubscribeLogs ports panelServiceHandlers.subscribeLogs: a logs.read-gated
// stream of the system-log bus, filtered by the request's LogQueryParams.
func (s *Service) SubscribeLogs(ctx context.Context, req *connect.Request[types.SubscribeLogsRequest], stream *connect.ServerStream[types.LogEntry]) error {
	user, err := UserFromContext(ctx)
	if err != nil {
		return err
	}

	canReadLogs, err := s.hasAnyCallerPermission(ctx, user, "logs.read", "logs.audit")
	if err != nil {
		return connect.NewError(connect.CodeInternal, err)
	}
	if !canReadLogs {
		return connect.NewError(connect.CodePermissionDenied, errors.New("permission denied: logs.read required"))
	}

	ch, unsubscribe := s.bus.SubscribeLogs()
	defer unsubscribe()

	s.log.Info(fmt.Sprintf("%s subscribed to RPC log stream", user.Username), "source", "rpc", "userId", user.UserID)

	filter := req.Msg.GetFilter()
	for {
		select {
		case <-ctx.Done():
			return nil
		case entry, ok := <-ch:
			if !ok {
				return nil
			}
			if !matchesLogFilter(entry, filter) {
				continue
			}
			if err := stream.Send(entry); err != nil {
				return nil
			}
		}
	}
}
