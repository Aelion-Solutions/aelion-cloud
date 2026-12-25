package eventbus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type stubPubDB struct {
	rowErr error
}

type stubPubRow struct{ err error }

func (r stubPubRow) Scan(...any) error { return r.err }

func (d stubPubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (d stubPubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, d.rowErr
}
func (d stubPubDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return stubPubRow{err: d.rowErr}
}

func drainAll[T any](ch <-chan T) []T {
	var out []T
	for {
		select {
		case v := <-ch:
			out = append(out, v)
		default:
			return out
		}
	}
}

func TestPublisherEvents(t *testing.T) {
	applog.InitTest()
	bus := NewBus()
	pub := NewPublisher(bus, db.New(stubPubDB{rowErr: pgx.ErrNoRows}))
	mgr := nodes.NewManager(sessionregistry.New(), db.New(stubPubDB{rowErr: pgx.ErrNoRows}), nil, 0)
	pub.SetNodeManager(mgr)

	panelCh, unsubPanel := bus.SubscribePanelForUser(PanelSubscribeOpts{
		UserID:         "user-1",
		IncludeJobs:    true,
		IncludeAllJobs: true,
	})
	defer unsubPanel()

	consoleCh, unsubConsole := bus.SubscribeConsole("srv-1")
	defer unsubConsole()

	logsCh, unsubLogs := bus.SubscribeLogs()
	defer unsubLogs()

	stage := "downloading"
	pub.PublishServerStatusChanged("srv-1", types.ServerStatus_SERVER_STATUS_RUNNING, "started")
	pub.PublishServerStats(&types.ServerStats{ServerId: "srv-1"})
	pub.PublishConsoleLine(&types.ConsoleLine{ServerId: "srv-1", Content: "Done!"})
	pub.PublishProvisionProgress(&types.ProvisionProgress{ServerId: "srv-1", Stage: &stage})
	pub.PublishTemplateSyncProgress(&types.TemplateSyncProgress{TemplateId: "tpl-1", NodeId: "node-1"})
	pub.PublishTemplateApplyProgress(&types.TemplateApplyProgress{ServerId: "srv-1", TemplateId: "tpl-1"})
	pub.PublishNodeHeartbeat("node-1", &types.NodeHeartbeat{NodeId: "node-1"}, time.Now())
	pub.PublishNodeHardware("node-1", &types.DetectedHardware{})
	pub.PublishServerDeleted("srv-1")
	pub.PublishGroupDeleted("grp-1")
	pub.PublishGroupCreated(groups.Data{ID: "grp-1", Name: "Lobby"})
	pub.PublishGroupCreated("wrong-type-ignored")
	pub.PublishGroupUpdated(groups.Data{ID: "grp-1", Name: "Lobby 2"})
	pub.PublishNodeConnected("node-1")
	pub.PublishNodeDisconnected("node-1")
	pub.PublishNodeRegistered("node-1", "edge-1.example.com")
	until := time.Now().Add(time.Hour)
	pub.PublishNodeLocked("node-1", "too many failures", &until)

	uid := "user-1"
	pub.PublishJobUpdated(&types.Job{Id: "job-1"}, &uid)
	pub.PublishJobUpdated(&types.Job{Id: "job-2"}, nil)

	// Missing rows / DB error paths for snapshot publishers should not panic or publish.
	pub.PublishServerCreated("missing-srv")
	pub.PublishServerUpdated("missing-srv")
	pub.PublishNodeUpdated("missing-node")

	errPub := NewPublisher(bus, db.New(stubPubDB{rowErr: errors.New("db down")}))
	errPub.PublishServerCreated("err-srv")
	errPub.PublishNodeUpdated("err-node")

	nid := "node-1"
	pub.PublishSystemLog(store.SystemLogRecord{
		ID:        "log-1",
		Source:    db.LogSourceNODE,
		Level:     db.LogLevelWARN,
		Message:   "disk high",
		NodeID:    &nid,
		Context:   []byte(`{"free":100}`),
		Timestamp: time.Now().UTC(),
	})

	gotConsole := drainAll(consoleCh)
	if len(gotConsole) != 1 || gotConsole[0].GetLine().GetContent() != "Done!" {
		t.Fatalf("unexpected console events: %+v", gotConsole)
	}
	gotLogs := drainAll(logsCh)
	if len(gotLogs) != 1 || gotLogs[0].GetId() != "log-1" || gotLogs[0].GetContext() != `{"free":100}` {
		t.Fatalf("unexpected log entries: %+v", gotLogs)
	}
	gotPanel := drainAll(panelCh)
	if len(gotPanel) != 19 {
		t.Fatalf("got %d panel events, want 19", len(gotPanel))
	}
	if gotPanel[0].GetServerStatusChanged().GetReason() != "started" {
		t.Fatalf("first event mismatch: %+v", gotPanel[0])
	}
}

type deadlineCheckDB struct {
	stubPubDB
	sawDeadlines []bool
}

func (d *deadlineCheckDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	_, hasDeadline := ctx.Deadline()
	d.sawDeadlines = append(d.sawDeadlines, hasDeadline)
	return d.stubPubDB.QueryRow(ctx, sql, args...)
}

func TestPublisherQueriesUseBoundedTimeoutContext(t *testing.T) {
	applog.InitTest()
	bus := NewBus()
	cdb := &deadlineCheckDB{stubPubDB: stubPubDB{rowErr: pgx.ErrNoRows}}
	pub := NewPublisher(bus, db.New(cdb))

	pub.PublishServerCreated("srv-1")
	pub.PublishServerUpdated("srv-1")
	pub.PublishNodeUpdated("node-1")

	if len(cdb.sawDeadlines) < 3 {
		t.Fatalf("expected at least 3 query calls, got %d", len(cdb.sawDeadlines))
	}
	for i, ok := range cdb.sawDeadlines {
		if !ok {
			t.Fatalf("query #%d used unbounded context without deadline", i)
		}
	}
}
