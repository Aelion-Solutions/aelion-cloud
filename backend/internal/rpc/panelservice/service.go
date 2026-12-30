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
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/types/known/timestamppb"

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
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services/cloudv2connect"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	defaultStreamReauthInterval = 30 * time.Second
	defaultMaxStreamsPerUser    = 16
	defaultMaxStreamsGlobal     = 1024
	maxConsoleCommandBytes      = 4096
	maxConsolesPerStream        = 32
)

// Service implements cloudv2connect.PanelServiceHandler (ports
// panelServiceHandlers).
type Service struct {
	q                 *db.Queries
	rdb               *redis.Client
	strictAuth        bool
	customAuthBackend bool
	reauthInterval    time.Duration
	roles             *roles.Service
	access            *servers.AccessService
	console           *console.Service
	stats             *servers.StatsCache
	nodes             *nodes.Manager
	bus               *eventbus.Bus
	limiter           *servers.ConsoleCommandLimiter
	audit             *audit.Logger
	log               *slog.Logger

	streamMu          sync.Mutex
	maxStreamsPerUser int
	maxStreamsGlobal  int
	globalStreams     int
	userStreams       map[string]int
}

// SetStreamLimits overrides the per-user and global concurrent stream caps
// (defaults: 16 per user, 1024 global).
func (s *Service) SetStreamLimits(perUser, global int) {
	if s == nil {
		return
	}
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	if perUser > 0 {
		s.maxStreamsPerUser = perUser
	}
	if global > 0 {
		s.maxStreamsGlobal = global
	}
}

func (s *Service) acquireStreamSlot(userID string) (func(), error) {
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	maxPerUser := s.maxStreamsPerUser
	if maxPerUser <= 0 {
		maxPerUser = defaultMaxStreamsPerUser
	}
	maxGlobal := s.maxStreamsGlobal
	if maxGlobal <= 0 {
		maxGlobal = defaultMaxStreamsGlobal
	}
	if s.userStreams == nil {
		s.userStreams = make(map[string]int)
	}
	if s.globalStreams >= maxGlobal || (userID != "" && s.userStreams[userID] >= maxPerUser) {
		return nil, connect.NewError(connect.CodeResourceExhausted, errors.New("maximum concurrent stream limit reached"))
	}
	s.globalStreams++
	if userID != "" {
		s.userStreams[userID]++
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			s.streamMu.Lock()
			defer s.streamMu.Unlock()
			if s.globalStreams > 0 {
				s.globalStreams--
			}
			if userID != "" {
				if n := s.userStreams[userID]; n <= 1 {
					delete(s.userStreams, userID)
				} else {
					s.userStreams[userID] = n - 1
				}
			}
		})
	}, nil
}

// SetReauthInterval overrides the periodic authentication/ACL re-verification
// interval for long-lived Connect-RPC streams (defaults to 30s).
func (s *Service) SetReauthInterval(d time.Duration) {
	if s != nil && d > 0 {
		s.reauthInterval = d
	}
}

// SetAuthBackend configures an explicit Redis client and strict missing-user
// policy for stream re-authentication checks (falls back to auth.ProcessAuthBackend).
func (s *Service) SetAuthBackend(rdb *redis.Client, strictAuth bool) {
	if s != nil {
		s.rdb = rdb
		s.strictAuth = strictAuth
		s.customAuthBackend = true
	}
}

func (s *Service) streamReauthInterval() time.Duration {
	if s != nil && s.reauthInterval > 0 {
		return s.reauthInterval
	}
	return defaultStreamReauthInterval
}

func (s *Service) verifyStreamAuth(ctx context.Context, user *auth.Claims) error {
	if user == nil {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	q := s.q
	var rdb *redis.Client
	var strict bool
	if s.customAuthBackend {
		rdb = s.rdb
		strict = s.strictAuth
	} else {
		pq, prdb, pstrict := auth.ProcessAuthBackend()
		if q == nil {
			q = pq
		}
		rdb = prdb
		strict = pstrict
	}

	if p := PrincipalFromContext(ctx); p != nil && p.Method == auth.MethodAPIKey {
		if q == nil {
			return nil
		}
		if p.APIKeyID != "" {
			keyRec, err := q.GetAPIKeyByID(ctx, p.APIKeyID)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!keyRec.IsActive || (keyRec.ExpiresAt != nil && keyRec.ExpiresAt.Before(time.Now())))) {
				return connect.NewError(connect.CodeUnauthenticated, errors.New("API key has been revoked or expired"))
			}
			if err != nil {
				return connect.NewError(connect.CodeInternal, err)
			}
		}
		isActive, err := q.GetUserAuthStatus(ctx, user.UserID)
		if err == nil {
			if !isActive {
				return connect.NewError(connect.CodeUnauthenticated, errors.New("user account is inactive"))
			}
			return nil
		}
		if errors.Is(err, pgx.ErrNoRows) {
			if strict {
				return connect.NewError(connect.CodeUnauthenticated, errors.New("user account is inactive"))
			}
			return nil
		}
		return connect.NewError(connect.CodeInternal, err)
	}

	if user.ExpiresAt != nil && time.Now().After(user.ExpiresAt.Time) {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("access token has expired"))
	}
	if err := auth.ValidateJWTStatus(ctx, user, q, rdb, strict); err != nil {
		switch {
		case errors.Is(err, auth.ErrUserInactive):
			return connect.NewError(connect.CodeUnauthenticated, errors.New("user account is inactive"))
		case errors.Is(err, auth.ErrTokenRevoked):
			return connect.NewError(connect.CodeUnauthenticated, errors.New("token has been revoked"))
		case errors.Is(err, auth.ErrRevocationCheckFailed):
			return connect.NewError(connect.CodeUnavailable, errors.New("authentication service temporarily unavailable"))
		default:
			return connect.NewError(connect.CodeInternal, err)
		}
	}
	return nil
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

// nginx holds back small stream messages unless a response opts out.
const noProxyBufferingHeader = "X-Accel-Buffering"

// Subscribe ports panelServiceHandlers.subscribe: an ACL-scoped fan-out of
// the panel event bus, replaying cached server stats before switching to
// live events.
func (s *Service) Subscribe(ctx context.Context, req *connect.Request[services.PanelSubscribeRequest], stream *connect.ServerStream[services.PanelEvent]) error {
	stream.ResponseHeader().Set(noProxyBufferingHeader, "no")
	user, err := UserFromContext(ctx)
	if err != nil {
		return err
	}

	acl, err := s.resolvePanelSubscribeAcl(ctx, user, req.Msg)
	if err != nil {
		return err
	}

	releaseSlot, err := s.acquireStreamSlot(user.UserID)
	if err != nil {
		return err
	}
	defer releaseSlot()

	ch, unsubscribe := s.bus.SubscribePanelForUser(eventbus.PanelSubscribeOpts{
		UserID:         user.UserID,
		IncludeJobs:    acl.includeJobs,
		IncludeAllJobs: acl.includeAllJobs,
	})
	defer unsubscribe()

	s.log.Info(fmt.Sprintf("%s subscribed to panel RPC stream", user.Username), "userId", user.UserID)

	// Replay last known daemon stats so Metrics is not blank until the next push,
	// honoring the same subscription filter as live events.
	if acl.canReadServers {
		cached := s.stats.List(func(serverID string) bool {
			if acl.allServers {
				return true
			}
			_, ok := acl.allowedServerIDs[serverID]
			return ok
		})
		for _, stat := range cached {
			ev := &services.PanelEvent{Event: &services.PanelEvent_ServerStats{ServerStats: stat}}
			if !matchesPanelSubscription(ev, req.Msg, acl) {
				continue
			}
			if err := stream.Send(ev); err != nil {
				return nil
			}
		}
	}

	reauthTicker := time.NewTicker(s.streamReauthInterval())
	defer reauthTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-reauthTicker.C:
			if err := s.verifyStreamAuth(ctx, user); err != nil {
				return err
			}
			refreshedACL, err := s.resolvePanelSubscribeAcl(ctx, user, req.Msg)
			if err != nil {
				return err
			}
			*acl = *refreshedACL
			if !acl.canReadServers && !acl.canReadGroups && !acl.canReadNodes && !acl.includeJobs {
				return connect.NewError(connect.CodePermissionDenied, errors.New("subscription permissions revoked"))
			}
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
// For API-key callers, the key's explicit scoped permissions are intersected
// with the owner's live DB role permissions so role downgrades take effect
// immediately without allowing scoped keys to inherit ungranted permissions.
func (s *Service) hasCallerPermission(ctx context.Context, user *auth.Claims, perm string) (bool, error) {
	if p := PrincipalFromContext(ctx); p != nil && p.Method == auth.MethodAPIKey {
		if !auth.HasAllPermissions([]string{perm}, p.Permissions) {
			return false, nil
		}
		if s.roles != nil {
			return s.roles.HasPermission(ctx, user.UserID, perm)
		}
		return true, nil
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

// consoleServerIDs merges server_id and server_ids without duplicates.
func consoleServerIDs(req *types.ConsoleOpenRequest) []string {
	ids := make([]string, 0, len(req.GetServerIds())+1)
	seen := make(map[string]struct{}, len(req.GetServerIds())+1)
	for _, id := range append([]string{req.GetServerId()}, req.GetServerIds()...) {
		if _, dup := seen[id]; dup || (id == "" && len(req.GetServerIds()) > 0) {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func consoleErrorEvent(serverID, message string) *types.ConsoleEvent {
	return &types.ConsoleEvent{
		ServerId: serverID,
		Event: &types.ConsoleEvent_Error{Error: &types.Error{
			Code:    "FORBIDDEN",
			Message: message,
			Details: map[string]string{},
		}},
	}
}

// OpenConsole ports panelServiceHandlers.openConsole: auth + operator ACL,
// then DB history followed by live console-bus events. One stream can carry
// several consoles; access is checked per server, so a denied server only
// yields an error event while the others keep streaming.
func (s *Service) OpenConsole(ctx context.Context, req *connect.Request[types.ConsoleOpenRequest], stream *connect.ServerStream[types.ConsoleEvent]) error {
	stream.ResponseHeader().Set(noProxyBufferingHeader, "no")
	user, err := UserFromContext(ctx)
	if err != nil {
		return err
	}
	requested := consoleServerIDs(req.Msg)
	if len(requested) > maxConsolesPerStream {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("at most %d consoles per stream", maxConsolesPerStream))
	}

	// open holds the servers whose console the caller may currently read.
	open := make(map[string]struct{}, len(requested))
	serverIDs := make([]string, 0, len(requested))
	for _, serverID := range requested {
		access, err := s.getConsoleAccessContext(ctx, user, serverID, req.Header(), true)
		if err != nil {
			return err
		}
		if !access.allowed {
			errMsg := access.error
			if errMsg == "" {
				errMsg = "Console access denied"
			}
			if err := stream.Send(consoleErrorEvent(serverID, errMsg)); err != nil {
				return nil
			}
			continue
		}
		open[serverID] = struct{}{}
		serverIDs = append(serverIDs, serverID)
	}
	if len(serverIDs) == 0 {
		return nil
	}

	releaseSlot, err := s.acquireStreamSlot(user.UserID)
	if err != nil {
		return err
	}
	defer releaseSlot()

	ch, unsubscribe := s.bus.SubscribeConsole(serverIDs...)
	defer unsubscribe()

	for _, serverID := range serverIDs {
		latest, err := s.console.GetLatestMessages(ctx, serverID, 100)
		if err != nil {
			return connect.NewError(connect.CodeInternal, err)
		}
		lines := make([]*types.ConsoleLine, 0, len(latest.Messages))
		for _, m := range latest.Messages {
			lines = append(lines, toConsoleLine(m))
		}
		if err := stream.Send(&types.ConsoleEvent{
			ServerId: serverID,
			Event:    &types.ConsoleEvent_History{History: &types.ConsoleHistory{Lines: lines}},
		}); err != nil {
			return nil
		}
	}

	reauthTicker := time.NewTicker(s.streamReauthInterval())
	defer reauthTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-reauthTicker.C:
			if err := s.verifyStreamAuth(ctx, user); err != nil {
				return err
			}
			for _, serverID := range serverIDs {
				if _, ok := open[serverID]; !ok {
					continue
				}
				freshAccess, err := s.getConsoleAccessContext(ctx, user, serverID, req.Header(), true)
				if err != nil {
					return err
				}
				if freshAccess.allowed {
					continue
				}
				errMsg := freshAccess.error
				if errMsg == "" {
					errMsg = "Console access revoked"
				}
				delete(open, serverID)
				if len(open) == 0 {
					return connect.NewError(connect.CodePermissionDenied, errors.New(errMsg))
				}
				if err := stream.Send(consoleErrorEvent(serverID, errMsg)); err != nil {
					return nil
				}
			}
		case event, ok := <-ch:
			if !ok {
				return nil
			}
			// Every bus event is a console line, which names its server.
			if _, ok := open[event.GetLine().GetServerId()]; !ok {
				continue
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
	if len(commandText) > maxConsoleCommandBytes || strings.ContainsAny(commandText, "\r\n") {
		errMsg := "Invalid console command"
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
	stream.ResponseHeader().Set(noProxyBufferingHeader, "no")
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

	releaseSlot, err := s.acquireStreamSlot(user.UserID)
	if err != nil {
		return err
	}
	defer releaseSlot()

	ch, unsubscribe := s.bus.SubscribeLogs()
	defer unsubscribe()

	s.log.Info(fmt.Sprintf("%s subscribed to RPC log stream", user.Username), "userId", user.UserID)

	reauthTicker := time.NewTicker(s.streamReauthInterval())
	defer reauthTicker.Stop()

	filter := req.Msg.GetFilter()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-reauthTicker.C:
			if err := s.verifyStreamAuth(ctx, user); err != nil {
				return err
			}
			canReadLogs, err := s.hasAnyCallerPermission(ctx, user, "logs.read", "logs.audit")
			if err != nil {
				return connect.NewError(connect.CodeInternal, err)
			}
			if !canReadLogs {
				return connect.NewError(connect.CodePermissionDenied, errors.New("permission denied: logs.read required"))
			}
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
