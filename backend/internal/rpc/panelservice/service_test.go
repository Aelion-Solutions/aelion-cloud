package panelservice

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services/cloudv2connect"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func scanPanelStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type panelRow struct{ scan func(...any) error }

func (r panelRow) Scan(dest ...any) error { return r.scan(dest...) }

type panelRows struct {
	items []any
	idx   int
}

func (r *panelRows) Close()                                       {}
func (r *panelRows) Err() error                                   { return nil }
func (r *panelRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *panelRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *panelRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *panelRows) Scan(dest ...any) error {
	if len(dest) == 1 {
		reflect.ValueOf(dest[0]).Elem().Set(reflect.ValueOf(r.items[r.idx-1]))
		return nil
	}
	return scanPanelStruct(r.items[r.idx-1], dest)
}
func (r *panelRows) Values() ([]any, error) { return nil, nil }
func (r *panelRows) RawValues() [][]byte    { return nil }
func (r *panelRows) Conn() *pgx.Conn        { return nil }

type panelStubDB struct {
	userPerms map[string]db.GetUserRoleAndPermissionsRow
	servers   map[string]db.Server
	logs      []db.ConsoleLog
	srvAccess map[string]db.GetServerAccessContextRow
}

func (d *panelStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (d *panelStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ListLatestConsoleMessages") {
		items := make([]any, len(d.logs))
		for i, l := range d.logs {
			items[i] = l
		}
		return &panelRows{items: items}, nil
	}
	return &panelRows{}, nil
}

func (d *panelStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	strArg := ""
	if len(args) > 0 {
		if s, ok := args[0].(string); ok {
			strArg = s
		}
	}
	switch {
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		row, ok := d.userPerms[strArg]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		srv, ok := d.servers[strArg]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(srv, dest) }}
	case strings.Contains(sql, "GetServerAccessContext"):
		row, ok := d.srvAccess[args[0].(string)+":"+args[1].(string)]
		if !ok {
			return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return panelRow{scan: func(dest ...any) error { return scanPanelStruct(row, dest) }}
	case strings.Contains(sql, "GetMaxConsoleLogID"):
		return panelRow{scan: func(dest ...any) error { *dest[0].(*int64) = 1; return nil }}
	default:
		return panelRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestPanelServiceHandlersAndStreams(t *testing.T) {
	applog.InitTest()
	const jwtSecret = "panel-service-test-jwt-secret-32c"
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	adminSlug := "admin"
	viewerSlug := "viewer"
	stub := &panelStubDB{
		userPerms: map[string]db.GetUserRoleAndPermissionsRow{
			"u-admin":  {RoleSlug: &adminSlug, Permissions: []byte(`["*"]`)},
			"u-viewer": {RoleSlug: &viewerSlug, Permissions: []byte(`["servers.console"]`)},
			"u-nolog":  {RoleSlug: &viewerSlug, Permissions: []byte(`[]`)},
		},
		servers: map[string]db.Server{
			"srv-1": {ID: "srv-1", Name: "Lobby", NodeID: "n1"},
			"srv-2": {ID: "srv-2", Name: "Survival", NodeID: "n1"},
		},
		logs: []db.ConsoleLog{
			{ID: 1, ServerID: "srv-1", Type: "STDOUT", Content: "Server started", Timestamp: time.Now().UTC()},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	roleSvc := roles.NewService(st)
	accSvc := servers.NewAccessService(st, roleSvc)
	conSvc := console.New(q)
	stats := servers.NewStatsCache()
	stats.Remember(&types.ServerStats{ServerId: "srv-1", Players: 3})
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	bus := eventbus.NewBus()
	limiter := servers.NewConsoleCommandLimiter(rdb)
	auditLog := audit.New(st)

	svc := New(q, roleSvc, accSvc, conSvc, stats, mgr, bus, limiter, auditLog)

	// Direct toConsoleLine check (valid + fallback timestamp)
	line := toConsoleLine(console.Message{ServerID: "srv-1", Timestamp: "not-a-ts", Content: "hi"})
	if line.GetServerId() != "srv-1" || line.GetTimestamp() == nil {
		t.Fatalf("toConsoleLine fallback: %+v", line)
	}

	// SendConsoleCommand direct tests
	adminCtx := context.WithValue(context.Background(), userContextKey, &auth.Claims{UserID: "u-admin", Username: "admin", Role: "admin"})
	viewerCtx := context.WithValue(context.Background(), userContextKey, &auth.Claims{UserID: "u-viewer", Username: "viewer", Role: "viewer"})
	noPermCtx := context.WithValue(context.Background(), userContextKey, &auth.Claims{UserID: "u-nolog", Username: "nolog", Role: "viewer"})

	// Missing user context
	if _, err := svc.SendConsoleCommand(context.Background(), connect.NewRequest(&types.ConsoleCommand{ServerId: "srv-1", Command: "list"})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("missing ctx code = %v", connect.CodeOf(err))
	}
	// Missing servers.console permission
	if resp, err := svc.SendConsoleCommand(noPermCtx, connect.NewRequest(&types.ConsoleCommand{ServerId: "srv-1", Command: "list"})); err != nil || resp.Msg.Success {
		t.Fatalf("missing perm: %+v err=%v", resp, err)
	}
	// Server not found
	if resp, err := svc.SendConsoleCommand(adminCtx, connect.NewRequest(&types.ConsoleCommand{ServerId: "missing", Command: "list"})); err != nil || resp.Msg.Success {
		t.Fatalf("missing server: %+v err=%v", resp, err)
	}
	// ACL denied (has servers.console but no operator ACL on srv-1)
	if resp, err := svc.SendConsoleCommand(viewerCtx, connect.NewRequest(&types.ConsoleCommand{ServerId: "srv-1", Command: "list"})); err != nil || resp.Msg.Success {
		t.Fatalf("ACL denied: %+v err=%v", resp, err)
	}
	// Empty command
	if resp, err := svc.SendConsoleCommand(adminCtx, connect.NewRequest(&types.ConsoleCommand{ServerId: "srv-1", Command: "   "})); err != nil || resp.Msg.Success {
		t.Fatalf("empty cmd: %+v err=%v", resp, err)
	}
	// Node offline
	if resp, err := svc.SendConsoleCommand(adminCtx, connect.NewRequest(&types.ConsoleCommand{ServerId: "srv-1", Command: "list"})); err != nil || resp.Msg.Success || resp.Msg.GetError() != "Node not connected" {
		t.Fatalf("offline node cmd: %+v err=%v", resp, err)
	}

	// Connect daemon and succeed
	reg.Register("n1", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true},
			},
		})
		return nil
	}, func() {})
	if resp, err := svc.SendConsoleCommand(adminCtx, connect.NewRequest(&types.ConsoleCommand{ServerId: "srv-1", Command: "say hello"})); err != nil || !resp.Msg.Success {
		t.Fatalf("connected cmd failed: %+v err=%v", resp, err)
	}

	// Real Connect HTTP/2 server for streaming RPCs: Subscribe, OpenConsole, SubscribeLogs
	mux := http.NewServeMux()
	path, handler := cloudv2connect.NewPanelServiceHandler(svc, connect.WithInterceptors(NewJWTAuthInterceptor(jwtSecret)))
	mux.Handle(path, handler)
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = protocols
	srv.Start()
	defer srv.Close()

	adminTok, err := auth.SignAccessToken(jwtSecret, auth.Claims{UserID: "u-admin", Username: "admin", Role: "admin"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	noLogTok, err := auth.SignAccessToken(jwtSecret, auth.Claims{UserID: "u-nolog", Username: "nolog", Role: "viewer"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	client := cloudv2connect.NewPanelServiceClient(srv.Client(), srv.URL)

	const streamTimeout = 10 * time.Second

	// 1) Subscribe: receives replayed ServerStats + live ServerCreated event
	subCtx, subCancel := context.WithTimeout(context.Background(), streamTimeout)
	defer subCancel()
	subReq := connect.NewRequest(&services.PanelSubscribeRequest{IncludeJobs: true, IncludeAllJobs: true})
	subReq.Header().Set("Authorization", "Bearer "+adminTok)
	subStream, err := client.Subscribe(subCtx, subReq)
	if err != nil {
		t.Fatalf("Subscribe open: %v", err)
	}
	if !subStream.Receive() || subStream.Msg().GetServerStats().GetServerId() != "srv-1" {
		t.Fatalf("expected replayed ServerStats, err=%v", subStream.Err())
	}
	if got := subStream.ResponseHeader().Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering = %q, nginx would hold back events", got)
	}
	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerCreated{ServerCreated: &types.Server{Id: "srv-new"}}})
	if !subStream.Receive() || subStream.Msg().GetServerCreated().GetId() != "srv-new" {
		t.Fatalf("expected live ServerCreated, err=%v", subStream.Err())
	}
	subCancel()
	_ = subStream.Close()

	// 2) OpenConsole: receives history + live line (and forbidden event for viewer)
	conCtx, conCancel := context.WithTimeout(context.Background(), streamTimeout)
	defer conCancel()
	conReq := connect.NewRequest(&types.ConsoleOpenRequest{ServerId: "srv-1"})
	conReq.Header().Set("Authorization", "Bearer "+adminTok)
	conStream, err := client.OpenConsole(conCtx, conReq)
	if err != nil {
		t.Fatalf("OpenConsole open: %v", err)
	}
	if !conStream.Receive() || len(conStream.Msg().GetHistory().GetLines()) != 1 {
		t.Fatalf("expected console history, err=%v", conStream.Err())
	}
	if got := conStream.ResponseHeader().Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering = %q, nginx would hold back events", got)
	}
	bus.PublishConsole("srv-1", &types.ConsoleEvent{Event: &types.ConsoleEvent_Line{Line: &types.ConsoleLine{ServerId: "srv-1", Content: "live!"}}})
	if !conStream.Receive() || conStream.Msg().GetLine().GetContent() != "live!" {
		t.Fatalf("expected live console line, err=%v", conStream.Err())
	}
	conCancel()
	_ = conStream.Close()

	// OpenConsole forbidden emits ConsoleEvent_Error
	forbCtx, forbCancel := context.WithTimeout(context.Background(), streamTimeout)
	defer forbCancel()
	forbReq := connect.NewRequest(&types.ConsoleOpenRequest{ServerId: "srv-1"})
	forbReq.Header().Set("Authorization", "Bearer "+noLogTok)
	forbStream, err := client.OpenConsole(forbCtx, forbReq)
	if err != nil {
		t.Fatalf("OpenConsole forbidden open: %v", err)
	}
	if !forbStream.Receive() || forbStream.Msg().GetError().GetCode() != "FORBIDDEN" {
		t.Fatalf("expected FORBIDDEN console event, err=%v", forbStream.Err())
	}
	forbCancel()
	_ = forbStream.Close()

	// One stream carries several consoles: a missing server only yields its own
	// error event, and lines of servers outside the request stay out.
	multiCtx, multiCancel := context.WithTimeout(context.Background(), streamTimeout)
	defer multiCancel()
	multiReq := connect.NewRequest(&types.ConsoleOpenRequest{ServerId: "srv-1", ServerIds: []string{"missing", "srv-1", "srv-2"}})
	multiReq.Header().Set("Authorization", "Bearer "+adminTok)
	multiStream, err := client.OpenConsole(multiCtx, multiReq)
	if err != nil {
		t.Fatalf("OpenConsole multi open: %v", err)
	}
	if !multiStream.Receive() || multiStream.Msg().GetServerId() != "missing" || multiStream.Msg().GetError().GetCode() != "FORBIDDEN" {
		t.Fatalf("expected error event for the missing server, got %v err=%v", multiStream.Msg(), multiStream.Err())
	}
	for _, want := range []string{"srv-1", "srv-2"} {
		if !multiStream.Receive() || multiStream.Msg().GetServerId() != want || multiStream.Msg().GetHistory() == nil {
			t.Fatalf("expected history of %s, got %v err=%v", want, multiStream.Msg(), multiStream.Err())
		}
	}
	for _, id := range []string{"missing", "srv-3", "srv-2", "srv-1"} {
		bus.PublishConsole(id, &types.ConsoleEvent{Event: &types.ConsoleEvent_Line{Line: &types.ConsoleLine{ServerId: id, Content: "from " + id}}})
	}
	for _, want := range []string{"from srv-2", "from srv-1"} {
		if !multiStream.Receive() || multiStream.Msg().GetLine().GetContent() != want {
			t.Fatalf("expected line %q, got %v err=%v", want, multiStream.Msg(), multiStream.Err())
		}
	}
	multiCancel()
	_ = multiStream.Close()

	tooMany := &types.ConsoleOpenRequest{}
	for i := range maxConsolesPerStream + 1 {
		tooMany.ServerIds = append(tooMany.ServerIds, fmt.Sprintf("srv-%d", i))
	}
	tooManyReq := connect.NewRequest(tooMany)
	tooManyReq.Header().Set("Authorization", "Bearer "+adminTok)
	tooManyStream, err := client.OpenConsole(context.Background(), tooManyReq)
	if err != nil {
		t.Fatalf("OpenConsole too many open: %v", err)
	}
	if tooManyStream.Receive() || connect.CodeOf(tooManyStream.Err()) != connect.CodeInvalidArgument {
		t.Fatalf("too many consoles: code = %v", connect.CodeOf(tooManyStream.Err()))
	}
	_ = tooManyStream.Close()

	// 3) SubscribeLogs: permission denied for u-nolog, filtered live delivery for admin
	denyLogCtx, denyLogCancel := context.WithTimeout(context.Background(), streamTimeout)
	defer denyLogCancel()
	denyLogReq := connect.NewRequest(&types.SubscribeLogsRequest{})
	denyLogReq.Header().Set("Authorization", "Bearer "+noLogTok)
	denyLogStream, err := client.SubscribeLogs(denyLogCtx, denyLogReq)
	if err == nil && denyLogStream.Receive() {
		t.Fatal("expected permission denied on SubscribeLogs")
	}
	denyLogCancel()
	if denyLogStream != nil {
		_ = denyLogStream.Close()
	}

	logCtx, logCancel := context.WithTimeout(context.Background(), streamTimeout)
	pubDone := make(chan struct{})
	defer func() {
		logCancel()
		<-pubDone
	}()
	go func() {
		defer close(pubDone)
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			bus.PublishLog(&types.LogEntry{Id: "skip-info", Level: types.LogLevel_LOG_LEVEL_INFO})
			bus.PublishLog(&types.LogEntry{Id: "want-err", Level: types.LogLevel_LOG_LEVEL_ERROR})
			select {
			case <-logCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	logReq := connect.NewRequest(&types.SubscribeLogsRequest{Filter: &types.LogQueryParams{Level: []types.LogLevel{types.LogLevel_LOG_LEVEL_ERROR}}})
	logReq.Header().Set("Authorization", "Bearer "+adminTok)
	logStream, err := client.SubscribeLogs(logCtx, logReq)
	if err != nil {
		t.Fatalf("SubscribeLogs open: %v", err)
	}
	if !logStream.Receive() || logStream.Msg().GetId() != "want-err" {
		_ = logStream.Close()
		t.Fatalf("expected filtered error log entry, err=%v", logStream.Err())
	}
	logCancel()
	_ = logStream.Close()
}
