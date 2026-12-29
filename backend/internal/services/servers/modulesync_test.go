package servers

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type startOrder struct {
	mu    sync.Mutex
	steps []string
}

func (o *startOrder) add(step string) {
	o.mu.Lock()
	o.steps = append(o.steps, step)
	o.mu.Unlock()
}

func (o *startOrder) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return strings.Join(o.steps, ",")
}

// SyncBeforeStart fails on purpose: a server must start anyway.
func (o *startOrder) SyncBeforeStart(_ context.Context, serverID string) error {
	o.add("sync " + serverID)
	return errors.New("sync failed")
}

func TestModulesAreSyncedBeforeEveryStart(t *testing.T) {
	applog.InitTest()
	ctx := context.Background()
	server := db.Server{ID: "s1", Name: "Lobby", NodeID: "n1", Software: db.ServerSoftwarePAPER, Version: "1.21.4", Status: db.ServerStatusSTOPPED}
	cases := []struct {
		name string
		want string
		run  func(t *testing.T, q *db.Queries, mgr *nodes.Manager, order *startOrder)
	}{
		{"start", "sync s1,start", func(t *testing.T, q *db.Queries, mgr *nodes.Manager, order *startOrder) {
			svc := NewLifecycleService(q, mgr, nil, events.NopPublisher{})
			svc.SetModuleSyncer(order)
			if _, _, err := svc.PerformAction(ctx, server, ActionStart); err != nil {
				t.Fatal(err)
			}
		}},
		{"restart", "sync s1,restart", func(t *testing.T, q *db.Queries, mgr *nodes.Manager, order *startOrder) {
			svc := NewLifecycleService(q, mgr, nil, events.NopPublisher{})
			svc.SetModuleSyncer(order)
			if _, _, err := svc.PerformAction(ctx, server, ActionRestart); err != nil {
				t.Fatal(err)
			}
		}},
		{"stop", "", func(t *testing.T, q *db.Queries, mgr *nodes.Manager, order *startOrder) {
			svc := NewLifecycleService(q, mgr, nil, events.NopPublisher{})
			svc.SetModuleSyncer(order)
			if _, _, err := svc.PerformAction(ctx, server, ActionStop); err != nil {
				t.Fatal(err)
			}
		}},
		{"version change", "sync s1,start", func(t *testing.T, q *db.Queries, mgr *nodes.Manager, order *startOrder) {
			svc := NewChangeVersionService(q, mgr, nil, nil)
			svc.SetModuleSyncer(order)
			if _, err := svc.startServerAfterVersionChange(ctx, server); err != nil {
				t.Fatal(err)
			}
		}},
		{"proxy mode change", "sync s1,start", func(t *testing.T, q *db.Queries, mgr *nodes.Manager, order *startOrder) {
			svc := NewProxyModeService(q, mgr, nil)
			svc.SetModuleSyncer(order)
			if err := svc.startServerAfterProxyConfig(ctx, server); err != nil {
				t.Fatal(err)
			}
		}},
		{"node reconnect", "sync s1,start", func(_ *testing.T, q *db.Queries, mgr *nodes.Manager, order *startOrder) {
			svc := NewDesiredSync(q, mgr, nil, nil)
			svc.SetModuleSyncer(order)
			svc.ensureDesiredServersRunning("n1", []DesiredSyncServer{{ID: "s1", Status: db.ServerStatusRUNNING}}, nil, &DesiredSyncResult{})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			order := &startOrder{}
			q := db.New(&lifecycleRevertStubDB{servers: map[string]db.Server{"s1": server}})
			reg := sessionregistry.New()
			reg.Register("n1", func(ev *servicespb.ControlEvent) error {
				if ev.GetStartServer() != nil {
					order.add("start")
				}
				if ev.GetRestartServer() != nil {
					order.add("restart")
				}
				go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{Event: &servicespb.DaemonEvent_ControlResponse{
					ControlResponse: sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", nil),
				}})
				return nil
			}, func() {})
			mgr := nodes.NewManager(reg, q, nil, 2*time.Second)
			mgr.RegisterNode("n1")
			tc.run(t, q, mgr, order)
			deadline := time.Now().Add(2 * time.Second)
			for order.String() != tc.want && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			if got := order.String(); got != tc.want {
				t.Fatalf("steps = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOnlyStandaloneServersCopyTheTemplateModules(t *testing.T) {
	list := []byte(`[{"id":"signs"}]`)
	templateID, group := "tpl-1", "GROUP"
	st := &store.Store{Queries: db.New(&svcFlowStubDB{templates: map[string]db.GetTemplateDefaultsByIDRow{
		templateID: {DefaultRam: 1024, DefaultDisk: 1024, DefaultCores: 1, Revision: 1, Modules: list},
	}})}
	svc := NewService(st, nodes.NewManager(sessionregistry.New(), st.Queries, nil, 0), settings.NewService(st, &config.Config{}), nil, nil, nil)
	for _, tc := range []struct {
		managementType *string
		want           string
	}{{nil, string(list)}, {&group, ""}} {
		in, svcErr := svc.resolveCreateInput(context.Background(), CreateInput{Name: "s", TemplateID: &templateID, ManagementType: tc.managementType})
		if svcErr != nil {
			t.Fatal(svcErr)
		}
		if string(in.modules) != tc.want {
			t.Fatalf("modules = %s, want %s", in.modules, tc.want)
		}
	}
}
