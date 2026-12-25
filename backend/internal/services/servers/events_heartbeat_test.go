package servers

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type heartbeatResDB struct {
	res *db.NodeResource
	err error
}

func (d *heartbeatResDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (d *heartbeatResDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &srvRows{}, nil
}

func (d *heartbeatResDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "GetNodeResourcesByNodeID") {
		if d.err != nil {
			return srvRow{scan: func(...any) error { return d.err }}
		}
		if d.res == nil {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		row := *d.res
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(row, dest) }}
	}
	return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

type captureHeartbeatPublisher struct {
	events.NopPublisher
	heartbeats []*types.NodeHeartbeat
}

func (c *captureHeartbeatPublisher) PublishNodeHeartbeat(_ string, hb *types.NodeHeartbeat, _ time.Time) {
	c.heartbeats = append(c.heartbeats, hb)
}

func TestOnHeartbeatPreservesAuthoritativePanelAllocatedResources(t *testing.T) {
	applog.InitTest()
	stub := &heartbeatResDB{
		res: &db.NodeResource{
			NodeID:            "node-1",
			TotalCpuCores:     16,
			TotalMemoryMb:     32768,
			TotalDiskMb:       204800,
			AllocatedCpuCores: 22,
			AllocatedMemoryMb: 12288,
			AllocatedDiskMb:   112640,
		},
	}
	q := db.New(stub)
	pub := &captureHeartbeatPublisher{}
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	ev := NewEvents(q, mgr, NewStatsCache(), nil, console.New(q), nil, nil, nil, nil, pub)

	// Daemon reports cpu=0, disk=0 and only running memory.
	rawHB := &types.NodeHeartbeat{
		NodeId:             "node-1",
		RunningServers:     []string{"srv-1", "srv-2"},
		Resources:          &types.NodeResources{Cpu: 16, Memory: 32768, Disk: 204800},
		AllocatedResources: &types.NodeResources{Cpu: 0, Memory: 8192, Disk: 0},
	}

	ev.OnHeartbeat(context.Background(), "node-1", rawHB, time.Now())

	if len(pub.heartbeats) != 1 {
		t.Fatalf("published heartbeats = %d, want 1", len(pub.heartbeats))
	}
	published := pub.heartbeats[0]
	if published == nil || published.AllocatedResources == nil {
		t.Fatalf("expected authoritative AllocatedResources, got %+v", published)
	}
	if published.AllocatedResources.Cpu != 22 ||
		published.AllocatedResources.Memory != 12288 ||
		published.AllocatedResources.Disk != 112640 {
		t.Fatalf("published allocated = %+v, want cpu=22 mem=12288 disk=112640", published.AllocatedResources)
	}
	// Must not mutate the original daemon heartbeat.
	if rawHB.AllocatedResources.Disk != 0 || rawHB.AllocatedResources.Cpu != 0 {
		t.Fatalf("raw daemon heartbeat was mutated: %+v", rawHB.AllocatedResources)
	}
}

func TestOnHeartbeatStripsDaemonAllocatedResourcesOnDBMissOrError(t *testing.T) {
	applog.InitTest()
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "not found", err: pgx.ErrNoRows},
		{name: "db error", err: errors.New("connection lost")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &heartbeatResDB{err: tc.err}
			q := db.New(stub)
			pub := &captureHeartbeatPublisher{}
			mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
			ev := NewEvents(q, mgr, NewStatsCache(), nil, console.New(q), nil, nil, nil, nil, pub)

			rawHB := &types.NodeHeartbeat{
				NodeId:             "node-1",
				AllocatedResources: &types.NodeResources{Cpu: 0, Memory: 12288, Disk: 0},
			}
			ev.OnHeartbeat(context.Background(), "node-1", rawHB, time.Now())

			if len(pub.heartbeats) != 1 {
				t.Fatalf("published heartbeats = %d, want 1", len(pub.heartbeats))
			}
			if pub.heartbeats[0].AllocatedResources != nil {
				t.Fatalf("expected nil AllocatedResources on DB miss/error, got %+v", pub.heartbeats[0].AllocatedResources)
			}
		})
	}
}
