package aero

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func i64p(v int64) *int64 { return &v }
func i32p(v int32) *int32 { return &v }

func TestAggregateLivePlayersDeduplicationAndFilters(t *testing.T) {
	grpLobbyID := "grp-lobby"
	grpLobbyName := "lobby"
	grpGameID := "grp-bw"
	grpGameName := "bedwars"

	tsEarly := time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC).UnixMilli()
	tsLater := time.Date(2026, 12, 26, 18, 5, 0, 0, time.UTC).UnixMilli()

	snapshots := []ServerPlayerSnapshot{
		{
			Server: LivePlayerServer{
				ID:       "proxy-1",
				Name:     "velocity-eu-1",
				NodeID:   "node-1",
				Software: db.ServerSoftwareVELOCITY,
			},
			Players: []AeroPlayerEntry{
				{UUID: "UUID-ALICE", Name: "Alice", PingMs: i64p(42), ProtocolVersion: i32p(767), ConnectedAtEpochMs: i64p(tsEarly)},
				{UUID: "uuid-proxy-only", Name: "Charlie", PingMs: i64p(19), ProtocolVersion: i32p(767), ConnectedAtEpochMs: i64p(tsLater)},
			},
		},
		{
			Server: LivePlayerServer{
				ID:        "srv-lobby-1",
				Name:      "lobby-1",
				NodeID:    "node-1",
				Software:  db.ServerSoftwarePAPER,
				GroupID:   &grpLobbyID,
				GroupName: &grpLobbyName,
			},
			Players: []AeroPlayerEntry{
				{UUID: "uuid-alice", Name: "Alice", PingMs: i64p(38), ProtocolVersion: i32p(767), ConnectedAtEpochMs: i64p(tsLater)},
			},
		},
		{
			Server: LivePlayerServer{
				ID:        "srv-bw-1",
				Name:      "bw-1",
				NodeID:    "node-2",
				Software:  db.ServerSoftwarePAPER,
				GroupID:   &grpGameID,
				GroupName: &grpGameName,
			},
			Players: []AeroPlayerEntry{
				{UUID: "uuid-bob", Name: "Bob", PingMs: i64p(-1), ProtocolVersion: i32p(-1), ConnectedAtEpochMs: i64p(0)},
			},
		},
	}

	all := AggregateLivePlayers(snapshots, LivePlayersFilter{})
	require.Equal(t, 3, all.Total)
	require.Len(t, all.Players, 3)

	// Sorted alphabetically: Alice, Bob, Charlie.
	alice := all.Players[0]
	assert.Equal(t, "Alice", alice.Username)
	assert.Equal(t, "srv-lobby-1", alice.ServerID)
	assert.Equal(t, "lobby-1", alice.ServerName)
	require.NotNil(t, alice.GroupID)
	assert.Equal(t, "grp-lobby", *alice.GroupID)
	require.NotNil(t, alice.GroupName)
	assert.Equal(t, "lobby", *alice.GroupName)
	require.NotNil(t, alice.ProxyServerID)
	assert.Equal(t, "proxy-1", *alice.ProxyServerID)
	require.NotNil(t, alice.ProxyServerName)
	assert.Equal(t, "velocity-eu-1", *alice.ProxyServerName)
	require.NotNil(t, alice.PingMs)
	assert.Equal(t, int64(38), *alice.PingMs)
	require.NotNil(t, alice.ProtocolVersion)
	assert.Equal(t, int32(767), *alice.ProtocolVersion)
	require.NotNil(t, alice.ConnectedAt)
	assert.Equal(t, "2026-12-26T18:00:00Z", *alice.ConnectedAt)
	assert.Equal(t, "proxy-1", alice.PreferredControlServerID())

	// Backend-only player with negative/zero telemetry omits optional fields.
	bob := all.Players[1]
	assert.Equal(t, "Bob", bob.Username)
	assert.Equal(t, "srv-bw-1", bob.ServerID)
	assert.Nil(t, bob.ProxyServerID)
	assert.Nil(t, bob.PingMs)
	assert.Nil(t, bob.ProtocolVersion)
	assert.Nil(t, bob.ConnectedAt)
	assert.Equal(t, "srv-bw-1", bob.PreferredControlServerID())

	// Proxy-only player keeps proxy as both serverId and proxyServerId.
	charlie := all.Players[2]
	assert.Equal(t, "Charlie", charlie.Username)
	assert.Equal(t, "proxy-1", charlie.ServerID)
	require.NotNil(t, charlie.ProxyServerID)
	assert.Equal(t, "proxy-1", *charlie.ProxyServerID)

	// Filters: search, serverId (proxy or backend), groupId.
	bySearch := AggregateLivePlayers(snapshots, LivePlayersFilter{Search: "bedwars"})
	require.Equal(t, 1, bySearch.Total)
	assert.Equal(t, "Bob", bySearch.Players[0].Username)

	byProxy := AggregateLivePlayers(snapshots, LivePlayersFilter{ServerID: "proxy-1"})
	assert.Equal(t, 2, byProxy.Total)

	byGroup := AggregateLivePlayers(snapshots, LivePlayersFilter{GroupID: "grp-lobby"})
	require.Equal(t, 1, byGroup.Total)
	assert.Equal(t, "Alice", byGroup.Players[0].Username)
}

func TestNormalizeAndFormatFallbackBroadcastCommands(t *testing.T) {
	norm, err := NormalizeBroadcastInput(BroadcastInput{
		Message:   "Hello\r\nWorld",
		Subtitle:  "Sub\nLine",
		FadeInMs:  i32p(-10),
		StayMs:    i32p(999999),
		FadeOutMs: i32p(500),
	})
	require.Nil(t, err)
	assert.Equal(t, BroadcastTypeChat, norm.Type)
	assert.Equal(t, "HelloWorld", norm.Message)
	assert.Equal(t, "SubLine", norm.Subtitle)
	assert.Equal(t, int32(0), *norm.FadeInMs)
	assert.Equal(t, int32(maxBroadcastTimingMs), *norm.StayMs)
	assert.Equal(t, int32(500), *norm.FadeOutMs)

	_, badType := NormalizeBroadcastInput(BroadcastInput{Type: "bossbar", Message: "hi"})
	require.NotNil(t, badType)
	assert.Equal(t, "VALIDATION_ERROR", badType.Code)

	_, emptyMsg := NormalizeBroadcastInput(BroadcastInput{Type: "chat", Message: "  \r\n "})
	require.NotNil(t, emptyMsg)

	// Paper chat, actionbar, and title commands.
	assert.Equal(t, []string{"say Maintenance soon"}, FormatFallbackBroadcastCommands(db.ServerSoftwarePAPER, BroadcastInput{
		Type: BroadcastTypeChat, Message: "Maintenance soon",
	}))
	assert.Equal(t, []string{`title @a actionbar {"text":"Restart in 10s"}`}, FormatFallbackBroadcastCommands(db.ServerSoftwarePAPER, BroadcastInput{
		Type: BroadcastTypeActionBar, Message: "Restart in 10s",
	}))
	titleCmds := FormatFallbackBroadcastCommands(db.ServerSoftwarePAPER, BroadcastInput{
		Type: BroadcastTypeTitle, Message: `Hello "Players"`, Subtitle: "Rebooting", FadeInMs: i32p(250), StayMs: i32p(2500), FadeOutMs: i32p(500),
	})
	assert.Equal(t, []string{
		"title @a times 5 50 10",
		`title @a subtitle {"text":"Rebooting"}`,
		`title @a title {"text":"Hello \"Players\""}`,
	}, titleCmds)

	// Bungee and Velocity fallbacks.
	assert.Equal(t, []string{"alert Maint - 10s"}, FormatFallbackBroadcastCommands(db.ServerSoftwareBUNGEECORD, BroadcastInput{
		Type: BroadcastTypeTitle, Message: "Maint", Subtitle: "10s",
	}))
	assert.Equal(t, []string{"say Maint"}, FormatFallbackBroadcastCommands(db.ServerSoftwareVELOCITY, BroadcastInput{
		Type: BroadcastTypeChat, Message: "Maint",
	}))
}

type broadcastStubDB struct {
	servers map[string]db.Server
}

func (b *broadcastStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK 1"), nil
}
func (b *broadcastStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, pgx.ErrNoRows
}
func (b *broadcastStubDB) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	id, _ := args[0].(string)
	srv, ok := b.servers[id]
	return &broadcastStubRow{srv: srv, ok: ok}
}

type broadcastStubRow struct {
	srv db.Server
	ok  bool
}

func (r *broadcastStubRow) Scan(dest ...any) error {
	if !r.ok {
		return pgx.ErrNoRows
	}
	// GetServerByID scans every column of db.Server in struct field order.
	return scanServerRow(r.srv, dest)
}

func scanServerRow(s db.Server, dest []any) error {
	rv := reflect.ValueOf(s)
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

func TestBroadcastToServerAeroAndFallbackAndLivePlayersQuery(t *testing.T) {
	applog.InitTest()
	stub := &broadcastStubDB{
		servers: map[string]db.Server{
			"srv-paper":   {ID: "srv-paper", Name: "lobby-1", NodeID: "node-1", Software: db.ServerSoftwarePAPER},
			"srv-vanilla": {ID: "srv-vanilla", Name: "vanilla-1", NodeID: "node-1", Software: db.ServerSoftwareVANILLA},
		},
	}

	reg := sessionregistry.New()
	var (
		mu             sync.Mutex
		failAeroBcast  bool
		consoleCmds    []string
		aeroBroadcasts []*servicespb.ControlEvent_AeroBroadcast
	)
	reg.Register("node-1", func(ev *servicespb.ControlEvent) error {
		mu.Lock()
		fail := failAeroBcast
		switch c := ev.Event.(type) {
		case *servicespb.ControlEvent_AeroBroadcast:
			aeroBroadcasts = append(aeroBroadcasts, c)
			mu.Unlock()
			resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), !fail, "unsupported", nil)
			go reg.HandleDaemonEvent("node-1", &servicespb.DaemonEvent{
				Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
			})
			return nil
		case *servicespb.ControlEvent_ConsoleCommand:
			consoleCmds = append(consoleCmds, c.ConsoleCommand.GetCommand())
			mu.Unlock()
			resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", nil)
			go reg.HandleDaemonEvent("node-1", &servicespb.DaemonEvent{
				Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
			})
			return nil
		case *servicespb.ControlEvent_AeroListPlayers:
			mu.Unlock()
			payload := map[string]any{
				"players": []map[string]any{
					{"uuid": "u-1", "name": "Alex", "pingMs": 25, "protocolVersion": 767, "connectedAtEpochMs": time.Now().UnixMilli()},
				},
			}
			resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", payload)
			go reg.HandleDaemonEvent("node-1", &servicespb.DaemonEvent{
				Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
			})
			return nil
		}
		mu.Unlock()
		return nil
	}, func() {})

	q := db.New(stub)
	nodeMgr := nodes.NewManager(reg, q, events.Nop{}, 5*time.Second)
	svc := NewService(q, nodeMgr, nil, nil, nil, nil)

	// 1. Aero broadcast succeeds.
	res, svcErr := svc.BroadcastToServer(context.Background(), "srv-paper", BroadcastInput{
		Type: BroadcastTypeTitle, Message: "Restarting", Subtitle: "In 30s", FadeInMs: i32p(200), StayMs: i32p(2000), FadeOutMs: i32p(400),
	})
	require.Nil(t, svcErr)
	assert.True(t, res.Delivered)
	assert.Equal(t, "aero", res.Method)
	assert.Equal(t, BroadcastTypeTitle, res.Type)
	assert.NoError(t, svc.BroadcastViaAeroOnly(context.Background(), "srv-paper", BroadcastInput{Type: "actionbar", Message: "Hi"}))

	// 2. Aero broadcast fails -> clean fallback to console title commands.
	mu.Lock()
	failAeroBcast = true
	mu.Unlock()
	resFallback, svcErr := svc.BroadcastToServer(context.Background(), "srv-paper", BroadcastInput{
		Type: BroadcastTypeActionBar, Message: "Backup done",
	})
	require.Nil(t, svcErr)
	assert.Equal(t, "console_fallback", resFallback.Method)
	assert.Error(t, svc.BroadcastViaAeroOnly(context.Background(), "srv-paper", BroadcastInput{Type: "chat", Message: "Hi"}))

	// 3. Vanilla server skips Aero and sends console fallback directly.
	resVan, svcErr := svc.BroadcastToServer(context.Background(), "srv-vanilla", BroadcastInput{
		Type: BroadcastTypeChat, Message: "Hello vanilla",
	})
	require.Nil(t, svcErr)
	assert.Equal(t, "console_fallback", resVan.Method)

	// 4. Not found server returns NOT_FOUND.
	_, notFoundErr := svc.BroadcastToServer(context.Background(), "missing", BroadcastInput{Message: "Hi"})
	require.NotNil(t, notFoundErr)
	assert.Equal(t, "NOT_FOUND", notFoundErr.Code)

	// 5. ListLiveNetworkPlayers + LocateLivePlayer against connected node.
	targets := []LivePlayerServer{{ID: "srv-paper", Name: "lobby-1", NodeID: "node-1", Software: db.ServerSoftwarePAPER}}
	live := svc.ListLiveNetworkPlayers(context.Background(), targets, LivePlayersFilter{})
	require.Equal(t, 1, live.Total)
	assert.Equal(t, "Alex", live.Players[0].Username)
	require.NotNil(t, live.Players[0].PingMs)
	assert.Equal(t, int64(25), *live.Players[0].PingMs)

	found := svc.LocateLivePlayer(context.Background(), targets, "U-1")
	require.NotNil(t, found)
	assert.Equal(t, "srv-paper", found.ServerID)
	assert.Nil(t, svc.LocateLivePlayer(context.Background(), targets, "missing"))

	mu.Lock()
	assert.Len(t, aeroBroadcasts, 4)
	assert.Contains(t, consoleCmds, `title @a actionbar {"text":"Backup done"}`)
	assert.Contains(t, consoleCmds, "say Hello vanilla")
	mu.Unlock()
}
