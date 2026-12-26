package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	metricssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/metrics"
	notifsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	schedsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/schedules"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type obsTestResolver struct{}

func (obsTestResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if host == "hooks.example.com" {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	}
	return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
}

type obsRoundTrip func(*http.Request) (*http.Response, error)

func (f obsRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// obsMockDB provides a zero-socket in-memory db.DBTX covering auth, notifications,
// metrics, schedules, servers, and nodes for route handler tests.
type obsMockDB struct {
	channels   map[string]db.NotificationChannel
	deliveries []db.NotificationDelivery
	tasks      map[string]db.ScheduledTask
	runs       []db.ScheduledTaskRun
	apiKeys    map[string]db.ApiKey
	users      map[string]db.GetUserWithRoleByIDRow
	roles      []db.Role
}

func newObsMockDB() *obsMockDB {
	adminRole := "admin"
	adminRoleID := "role_admin"
	return &obsMockDB{
		channels: map[string]db.NotificationChannel{},
		tasks:    map[string]db.ScheduledTask{},
		apiKeys:  map[string]db.ApiKey{},
		users: map[string]db.GetUserWithRoleByIDRow{
			"usr_admin": {
				ID:       "usr_admin",
				Username: "admin",
				IsActive: true,
				RoleID:   &adminRoleID,
				RoleSlug: &adminRole,
			},
		},
		roles: []db.Role{
			{ID: adminRoleID, Name: "Admin", Slug: adminRole, Permissions: []byte(`["*"]`)},
		},
	}
}

func (m *obsMockDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	switch extractQueryName(sql) {
	case "DeleteNotificationChannel":
		id := args[0].(string)
		if _, ok := m.channels[id]; ok {
			delete(m.channels, id)
			return pgconn.NewCommandTag("DELETE 1"), nil
		}
		return pgconn.NewCommandTag("DELETE 0"), nil
	case "DeleteScheduledTask":
		id := args[0].(string)
		if _, ok := m.tasks[id]; ok {
			delete(m.tasks, id)
			return pgconn.NewCommandTag("DELETE 1"), nil
		}
		return pgconn.NewCommandTag("DELETE 0"), nil
	}
	return pgconn.NewCommandTag("OK 1"), nil
}

func (m *obsMockDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	now := time.Now().UTC()
	switch extractQueryName(sql) {
	case "GetActiveAPIKeyByHash":
		hash := args[0].(string)
		k, ok := m.apiKeys[hash]
		if !ok {
			return &mockRow{err: pgx.ErrNoRows}
		}
		return &mockRow{val: k}
	case "GetUserWithRoleByID":
		u, ok := m.users[args[0].(string)]
		if !ok {
			return &mockRow{err: pgx.ErrNoRows}
		}
		return &mockRow{val: u}
	case "GetServerByID":
		if args[0].(string) == "srv_1" {
			return &mockRow{val: db.Server{ID: "srv_1", Name: "lobby-1", NodeID: "node_1", Status: db.ServerStatusRUNNING}}
		}
		return &mockRow{err: pgx.ErrNoRows}
	case "GetServerAccessContext":
		ownerID := "usr_admin"
		return &mockRow{val: db.GetServerAccessContextRow{ServerOwnerID: &ownerID}}
	case "GetNodeByID":
		if args[0].(string) == "node_1" {
			return &mockRow{val: db.Node{ID: "node_1", Name: "eu-1"}}
		}
		return &mockRow{err: pgx.ErrNoRows}
	case "InsertNotificationChannel":
		ch := db.NotificationChannel{
			ID: args[0].(string), Name: args[1].(string), Type: args[2].(string),
			UrlEncrypted: args[3].(string), UrlDisplay: args[4].(string),
			SecretEncrypted: args[5].(*string), Events: args[6].([]string),
			Enabled: args[7].(bool), MinSeverity: args[8].(string), CooldownSec: args[9].(int32),
			CreatedAt: now, UpdatedAt: now,
		}
		m.channels[ch.ID] = ch
		return &mockRow{val: ch}
	case "GetNotificationChannelByID":
		ch, ok := m.channels[args[0].(string)]
		if !ok {
			return &mockRow{err: pgx.ErrNoRows}
		}
		return &mockRow{val: ch}
	case "UpdateNotificationChannel":
		id := args[0].(string)
		prev, ok := m.channels[id]
		if !ok {
			return &mockRow{err: pgx.ErrNoRows}
		}
		ch := db.NotificationChannel{
			ID: id, Name: args[1].(string), Type: args[2].(string),
			UrlEncrypted: args[3].(string), UrlDisplay: args[4].(string),
			SecretEncrypted: args[5].(*string), Events: args[6].([]string),
			Enabled: args[7].(bool), MinSeverity: args[8].(string), CooldownSec: args[9].(int32),
			CreatedAt: prev.CreatedAt, UpdatedAt: now,
		}
		m.channels[id] = ch
		return &mockRow{val: ch}
	case "InsertNotificationDelivery":
		d := db.NotificationDelivery{
			ID: args[0].(string), ChannelID: args[1].(*string), ChannelName: args[2].(string),
			EventType: args[3].(string), Severity: args[4].(string), ResourceID: args[5].(*string),
			PayloadSummary: args[6].(string), Status: args[7].(string), HttpStatus: args[8].(*int32),
			Attempts: args[9].(int32), Error: args[10].(*string), DeliveredAt: args[11].(time.Time),
		}
		m.deliveries = append([]db.NotificationDelivery{d}, m.deliveries...)
		return &mockRow{val: d}
	case "InsertScheduledTask":
		t := db.ScheduledTask{
			ID: args[0].(string), Name: args[1].(string), CronExpr: args[2].(string),
			Timezone: args[3].(string), TargetType: args[4].(string), TargetID: args[5].(*string),
			Action: args[6].(string), PayloadJson: args[7].([]byte), Enabled: args[8].(bool),
			NextRunAt: args[9].(*time.Time), CreatedAt: now, UpdatedAt: now,
		}
		m.tasks[t.ID] = t
		return &mockRow{val: t}
	case "GetScheduledTaskByID":
		t, ok := m.tasks[args[0].(string)]
		if !ok {
			return &mockRow{err: pgx.ErrNoRows}
		}
		return &mockRow{val: t}
	case "UpdateScheduledTask":
		id := args[0].(string)
		prev, ok := m.tasks[id]
		if !ok {
			return &mockRow{err: pgx.ErrNoRows}
		}
		t := db.ScheduledTask{
			ID: id, Name: args[1].(string), CronExpr: args[2].(string),
			Timezone: args[3].(string), TargetType: args[4].(string), TargetID: args[5].(*string),
			Action: args[6].(string), PayloadJson: args[7].([]byte), Enabled: args[8].(bool),
			NextRunAt: args[9].(*time.Time), CreatedAt: prev.CreatedAt, UpdatedAt: now,
		}
		m.tasks[id] = t
		return &mockRow{val: t}
	case "InsertScheduledTaskRun":
		r := db.ScheduledTaskRun{
			ID: args[0].(string), TaskID: args[1].(string), StartedAt: args[2].(time.Time),
			Status: args[3].(string), TargetsTotal: args[4].(int32), TriggeredBy: args[5].(string),
		}
		m.runs = append([]db.ScheduledTaskRun{r}, m.runs...)
		return &mockRow{val: r}
	case "CompleteScheduledTaskRun":
		id := args[0].(string)
		for i := range m.runs {
			if m.runs[i].ID == id {
				m.runs[i].FinishedAt = args[1].(*time.Time)
				m.runs[i].Status = args[2].(string)
				m.runs[i].TargetsTotal = args[3].(int32)
				m.runs[i].TargetsSucceeded = args[4].(int32)
				m.runs[i].TargetsFailed = args[5].(int32)
				m.runs[i].Output = args[6].(*string)
				m.runs[i].Error = args[7].(*string)
				return &mockRow{val: m.runs[i]}
			}
		}
		return &mockRow{err: pgx.ErrNoRows}
	}
	return &mockRow{err: pgx.ErrNoRows}
}

func (m *obsMockDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	now := time.Now().UTC().Truncate(time.Minute)
	switch extractQueryName(sql) {
	case "ListRolesByHierarchy":
		return newMockRows(m.roles), nil
	case "ListNotificationChannels":
		out := make([]db.NotificationChannel, 0, len(m.channels))
		for _, c := range m.channels {
			out = append(out, c)
		}
		return newMockRows(out), nil
	case "ListNotificationDeliveries":
		return newMockRows(m.deliveries), nil
	case "ListScheduledTasks":
		out := make([]db.ScheduledTask, 0, len(m.tasks))
		for _, t := range m.tasks {
			out = append(out, t)
		}
		return newMockRows(out), nil
	case "ListScheduledTaskRuns":
		return newMockRows(m.runs), nil
	case "ListServerMetricsSamples":
		tps := 19.7
		return newMockRows([]db.ServerMetricsSample{{
			ServerID: "srv_1", SampledAt: now, CpuPercent: 12.5, MemoryBytes: 512 * 1024 * 1024, Players: 4, Tps: &tps,
		}}), nil
	case "ListNodeMetricsHourly":
		return newMockRows([]db.NodeMetricsHourly{{
			NodeID: "node_1", BucketHour: now.Truncate(time.Hour), CpuAvg: 22.0, MemoryUsedAvgMb: 2048, MemoryTotalMb: 8192, DiskUsedAvgMb: 10000, DiskTotalMb: 50000, ServerCountMax: 2, PlayerCountMax: 10,
		}}), nil
	case "ListNodes":
		return newMockRows([]db.Node{{ID: "node_1", Name: "eu-1"}}), nil
	case "ListNodeResources":
		return newMockRows([]db.NodeResource{{ID: "nr_1", NodeID: "node_1", TotalMemoryMb: 8192, AllocatedMemoryMb: 2048}}), nil
	case "ListServers":
		return newMockRows([]db.Server{{ID: "srv_1", Name: "lobby-1", NodeID: "node_1", Status: db.ServerStatusRUNNING, CurrentPlayers: 4}}), nil
	case "ListServerGroups":
		return newMockRows([]db.ListServerGroupsRow{}), nil
	case "JobStatusCounts":
		return newMockRows([]db.JobStatusCountsRow{{Status: db.JobStatusCOMPLETED, Count: 5}}), nil
	}
	return newMockRows(nil), nil
}

func buildObsTestRouter(t *testing.T) (*chi.Mux, *Deps, string, *obsMockDB) {
	t.Helper()
	applog.InitTest()
	mdb := newObsMockDB()
	st := &store.Store{Queries: db.New(mdb)}
	cfg := &config.Config{
		Server:  config.Server{Env: config.EnvTest},
		JWT:     config.JWT{Secret: testJWTSecret, ExpiresIn: "15m"},
		Metrics: config.Metrics{PrometheusEnabled: true, Token: "prom-secret-token-123"},
	}
	rolesSvc := roles.NewService(st)
	authMW := auth.NewMiddleware(cfg, st, rolesSvc, nil)
	accessSvc := serverssvc.NewAccessService(st, rolesSvc)

	notif := notifsvc.NewService(
		st.Queries,
		notifsvc.NewCrypto(nil, testJWTSecret),
		notifsvc.Options{
			HTTPClient: &http.Client{Transport: obsRoundTrip(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: make(http.Header)}, nil
			})},
			Resolver:  obsTestResolver{},
			BackoffFn: func(int) time.Duration { return 0 },
		},
	)
	metricsSvc := metricssvc.NewService(st.Queries, serverssvc.NewStatsCache(), nil, nil)
	sched := schedsvc.NewService(schedsvc.Deps{Queries: st.Queries})

	d := &Deps{
		Cfg:           cfg,
		Store:         st,
		Auth:          authMW,
		Roles:         rolesSvc,
		ServersAccess: accessSvc,
		Notifications: notif,
		Metrics:       metricsSvc,
		Schedules:     sched,
	}

	root := chi.NewRouter()
	root.Mount("/metrics", d.PrometheusHandler())
	root.Route("/api", func(api chi.Router) {
		api.Group(func(r chi.Router) {
			d.RegisterMetrics(r)
			// Mount dummy /servers and /nodes subrouters to prove zero chi collision.
			r.Route("/servers", func(sr chi.Router) {
				sr.Get("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			})
			r.Route("/nodes", func(nr chi.Router) {
				nr.Get("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			})
			d.RegisterNotifications(r)
			d.RegisterSchedules(r)
		})
	})

	tok, err := auth.SignAccessToken(testJWTSecret, auth.Claims{
		UserID:      "usr_admin",
		Username:    "admin",
		Role:        "admin",
		RoleID:      "role_admin",
		Permissions: []string{"*"},
	}, 15*time.Minute)
	if err != nil {
		t.Fatalf("SignAccessToken: %v", err)
	}
	return root, d, tok, mdb
}

func doObsReq(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		buf = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestNotificationsRoutesContract(t *testing.T) {
	root, _, tok, _ := buildObsTestRouter(t)

	// POST /api/notifications/channels
	rec := doObsReq(t, root, http.MethodPost, "/api/notifications/channels", tok, map[string]any{
		"name":        "Ops Hook",
		"type":        "webhook",
		"url":         "https://hooks.example.com/secret/verySensitiveToken999",
		"secret":      "hmac-secret-xyz",
		"events":      []string{"node.offline"},
		"minSeverity": "warning",
		"cooldownSec": 60,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST channel status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "verySensitiveToken999") || strings.Contains(rec.Body.String(), "hmac-secret-xyz") {
		t.Fatalf("response leaked secret or full URL: %s", rec.Body.String())
	}
	var env struct {
		Data struct {
			ID        string `json:"id"`
			HasSecret bool   `json:"hasSecret"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Data.ID == "" || !env.Data.HasSecret {
		t.Fatalf("unexpected create response: %s", rec.Body.String())
	}
	chID := env.Data.ID

	// GET /api/notifications/channels
	rec = doObsReq(t, root, http.MethodGet, "/api/notifications/channels", tok, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), chID) {
		t.Fatalf("GET channels status=%d body=%s", rec.Code, rec.Body.String())
	}

	// PATCH /api/notifications/channels/{id}
	rec = doObsReq(t, root, http.MethodPatch, "/api/notifications/channels/"+chID, tok, map[string]any{
		"name":        "Ops Hook Updated",
		"clearSecret": true,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"hasSecret":false`) {
		t.Fatalf("PATCH channel status=%d body=%s", rec.Code, rec.Body.String())
	}

	// POST /api/notifications/channels/{id}/test
	rec = doObsReq(t, root, http.MethodPost, "/api/notifications/channels/"+chID+"/test", tok, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"delivered":true`) {
		t.Fatalf("POST test status=%d body=%s", rec.Code, rec.Body.String())
	}

	// GET /api/notifications/deliveries?limit=10
	rec = doObsReq(t, root, http.MethodGet, "/api/notifications/deliveries?limit=10", tok, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"delivered"`) {
		t.Fatalf("GET deliveries status=%d body=%s", rec.Code, rec.Body.String())
	}

	// DELETE /api/notifications/channels/{id}
	rec = doObsReq(t, root, http.MethodDelete, "/api/notifications/channels/"+chID, tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE channel status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestMetricsAndPrometheusRoutesContract(t *testing.T) {
	root, _, tok, mdb := buildObsTestRouter(t)

	// Verify sibling /api/servers and /api/nodes still route cleanly.
	if rec := doObsReq(t, root, http.MethodGet, "/api/servers/", tok, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /api/servers/ status=%d", rec.Code)
	}
	if rec := doObsReq(t, root, http.MethodGet, "/api/nodes/", tok, nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /api/nodes/ status=%d", rec.Code)
	}

	// GET /api/servers/{id}/metrics?range=1h
	rec := doObsReq(t, root, http.MethodGet, "/api/servers/srv_1/metrics?range=1h", tok, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"resolution":"1m"`) || !strings.Contains(rec.Body.String(), `"tps":19.7`) {
		t.Fatalf("GET server metrics status=%d body=%s", rec.Code, rec.Body.String())
	}

	// GET /api/nodes/{id}/metrics?range=7d
	rec = doObsReq(t, root, http.MethodGet, "/api/nodes/node_1/metrics?range=7d", tok, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"resolution":"1h"`) || !strings.Contains(rec.Body.String(), `"memoryUsedMb":2048`) {
		t.Fatalf("GET node metrics status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Invalid range -> 400; POST -> 405
	if rec := doObsReq(t, root, http.MethodGet, "/api/servers/srv_1/metrics?range=99y", tok, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid range status=%d", rec.Code)
	}
	if rec := doObsReq(t, root, http.MethodPost, "/api/servers/srv_1/metrics", tok, nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST metrics status=%d", rec.Code)
	}

	// Prometheus /metrics auth checks:
	// 1. Unauthenticated -> 401
	if rec := doObsReq(t, root, http.MethodGet, "/metrics", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth /metrics status=%d", rec.Code)
	}
	// 2. Wrong bearer -> 401
	if rec := doObsReq(t, root, http.MethodGet, "/metrics", "wrong-token", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token /metrics status=%d", rec.Code)
	}
	// 3. Valid METRICS_TOKEN -> 200 text/plain Prometheus exposition
	rec = doObsReq(t, root, http.MethodGet, "/metrics", "prom-secret-token-123", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "text/plain") || !strings.Contains(rec.Body.String(), "aelion_nodes_connected") {
		t.Fatalf("bearer /metrics status=%d ct=%q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	// 4. API key with system.metrics.read -> 200
	goodKey := "ael_goodmetricskey1234567890"
	mdb.apiKeys[auth.HashAPIKey(auth.StripAPIKeyPrefix(goodKey))] = db.ApiKey{
		ID: "key_1", UserID: "usr_admin", Permissions: []byte(`["system.metrics.read"]`),
	}
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("X-API-Key", goodKey)
	rec = httptest.NewRecorder()
	root.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "aelion_server_up") {
		t.Fatalf("api key /metrics status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 5. API key via Authorization: Bearer ael_... -> 200
	rec = doObsReq(t, root, http.MethodGet, "/metrics", goodKey, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("bearer api key /metrics status=%d", rec.Code)
	}
	// 6. API key WITHOUT system.metrics.read -> 403
	badKey := "ael_nometricskey1234567890"
	mdb.apiKeys[auth.HashAPIKey(auth.StripAPIKeyPrefix(badKey))] = db.ApiKey{
		ID: "key_2", UserID: "usr_admin", Permissions: []byte(`["servers.read"]`),
	}
	req = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("X-API-Key", badKey)
	rec = httptest.NewRecorder()
	root.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unauthorized api key /metrics status=%d", rec.Code)
	}
}

func TestSchedulesRoutesContract(t *testing.T) {
	root, _, tok, _ := buildObsTestRouter(t)

	// POST /api/schedules
	rec := doObsReq(t, root, http.MethodPost, "/api/schedules", tok, map[string]any{
		"name":       "Hourly Plugin Check",
		"cronExpr":   "@hourly",
		"timezone":   "UTC",
		"targetType": "fleet",
		"action":     "plugin_update_check",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST schedule status=%d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Data.ID == "" {
		t.Fatalf("unexpected schedule create response: %s", rec.Body.String())
	}
	id := env.Data.ID

	// GET /api/schedules
	rec = doObsReq(t, root, http.MethodGet, "/api/schedules", tok, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), id) {
		t.Fatalf("GET schedules status=%d body=%s", rec.Code, rec.Body.String())
	}

	// PATCH /api/schedules/{id}
	rec = doObsReq(t, root, http.MethodPatch, "/api/schedules/"+id, tok, map[string]any{
		"name":     "Daily Plugin Check",
		"cronExpr": "@daily",
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Daily Plugin Check"`) {
		t.Fatalf("PATCH schedule status=%d body=%s", rec.Code, rec.Body.String())
	}

	// POST /api/schedules/{id}/run
	rec = doObsReq(t, root, http.MethodPost, "/api/schedules/"+id+"/run", tok, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"triggeredBy":"manual:admin"`) {
		t.Fatalf("POST run status=%d body=%s", rec.Code, rec.Body.String())
	}

	// GET /api/schedules/{id}/runs?limit=10
	rec = doObsReq(t, root, http.MethodGet, "/api/schedules/"+id+"/runs?limit=10", tok, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"taskId":"`+id+`"`) {
		t.Fatalf("GET runs status=%d body=%s", rec.Code, rec.Body.String())
	}

	// DELETE /api/schedules/{id}
	rec = doObsReq(t, root, http.MethodDelete, "/api/schedules/"+id, tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE schedule status=%d body=%s", rec.Code, rec.Body.String())
	}
}
