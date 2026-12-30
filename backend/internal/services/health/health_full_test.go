package health

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/testutil/redistest"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

// startFakePGServer runs a minimal in-process PostgreSQL v3 wire server that
// accepts connections and satisfies pgxpool.Pool.Ping without live Postgres.
func startFakePGServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake pg: %v", err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		for _, c := range conns {
			_ = c.Close()
		}
		mu.Unlock()
	})

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, conn)
			mu.Unlock()
			go handleFakePGConn(conn)
		}
	}()
	return ln.Addr().String()
}

func writePGMsg(w io.Writer, msgType byte, payload []byte) error {
	hdr := make([]byte, 5)
	hdr[0] = msgType
	binary.BigEndian.PutUint32(hdr[1:], uint32(len(payload)+4))
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	if len(payload) > 0 {
		_, err := w.Write(payload)
		return err
	}
	return nil
}

func handleFakePGConn(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	for {
		var lenBuf [4]byte
		if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(lenBuf[:])
		if n < 4 || n > 65536 {
			return
		}
		body := make([]byte, n-4)
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}
		if len(body) >= 4 && binary.BigEndian.Uint32(body[:4]) == 80877103 {
			// SSLRequest -> decline SSL.
			_, _ = conn.Write([]byte{'N'})
			continue
		}
		// StartupMessage -> AuthenticationOk + ReadyForQuery.
		if err := writePGMsg(conn, 'R', []byte{0, 0, 0, 0}); err != nil {
			return
		}
		if err := writePGMsg(conn, 'Z', []byte{'I'}); err != nil {
			return
		}
		break
	}

	for {
		var hdr [5]byte
		if _, err := io.ReadFull(conn, hdr[:]); err != nil {
			return
		}
		msgType := hdr[0]
		n := binary.BigEndian.Uint32(hdr[1:])
		if n < 4 || n > 65536 {
			return
		}
		if n > 4 {
			if _, err := io.CopyN(io.Discard, conn, int64(n-4)); err != nil {
				return
			}
		}
		switch msgType {
		case 'Q':
			_ = writePGMsg(conn, 'I', nil)
			_ = writePGMsg(conn, 'Z', []byte{'I'})
		case 'P':
			_ = writePGMsg(conn, '1', nil)
		case 'B':
			_ = writePGMsg(conn, '2', nil)
		case 'D':
			_ = writePGMsg(conn, 'n', nil)
		case 'E':
			_ = writePGMsg(conn, 'C', []byte{0})
		case 'S':
			_ = writePGMsg(conn, 'Z', []byte{'I'})
		case 'X':
			return
		}
	}
}

func newTestPool(t *testing.T, addr string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://test:test@" + addr + "/test?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatalf("parse pgxpool config: %v", err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("new pgxpool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type countRow struct {
	val int64
	err error
}

func (r countRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*int64)) = r.val
	return nil
}

type fullHealthStubDB struct {
	nodeCount         int64
	serverCount       int64
	activeServerCount int64
	queryErr          error
}

func (d *fullHealthStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (d *fullHealthStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if d.queryErr != nil {
		return nil, d.queryErr
	}
	return &healthRows{}, nil
}
func (d *fullHealthStubDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "FROM nodes") {
		return countRow{val: d.nodeCount}
	}
	if strings.Contains(sql, "status = 'RUNNING'") {
		return countRow{val: d.activeServerCount}
	}
	if strings.Contains(sql, "FROM servers") {
		return countRow{val: d.serverCount}
	}
	return countRow{err: pgx.ErrNoRows}
}

func TestDetailedAndReadyWithFakePGAndMiniredis(t *testing.T) {
	applog.InitTest()
	ClearCache()
	t.Cleanup(ClearCache)

	pgAddr := startFakePGServer(t)
	healthyPool := newTestPool(t, pgAddr)

	// Closed port for unhealthy DB test.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()
	unhealthyPool := newTestPool(t, closedAddr)

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	stub := &fullHealthStubDB{nodeCount: 2, serverCount: 5, activeServerCount: 3}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, time.Second)

	ctx := context.Background()

	// 1. Healthy DB, 2 registered nodes, 0 connected -> Detailed is "degraded".
	ClearCache()
	checker := New(healthyPool, q, rdb, mgr)
	d1 := checker.Detailed(ctx)
	if d1.Status != "degraded" || d1.TotalNodes != 2 || d1.TotalServers != 5 || d1.ActiveServers != 3 || d1.ConnectedNodes != 0 {
		t.Fatalf("expected degraded with 0 connected nodes and activeServers=3, got %+v", d1)
	}
	if len(d1.StatusIssues) != 1 || d1.StatusIssues[0].Message != "No nodes connected" {
		t.Fatalf("unexpected issues: %+v", d1.StatusIssues)
	}

	// Second call within 60s returns cached copy.
	stub.nodeCount = 99
	dCached := checker.Detailed(ctx)
	if dCached.TotalNodes != 2 {
		t.Fatalf("expected cached TotalNodes=2, got %d", dCached.TotalNodes)
	}

	// 2. Connect a node and clear cache -> Detailed is "healthy".
	stub.nodeCount = 1
	reg.Register("n-1", func(*services.ControlEvent) error { return nil }, func() {})
	mgr.RegisterNode("n-1")
	ClearCache()
	dHealthy := checker.Detailed(ctx)
	if dHealthy.Status != "healthy" || dHealthy.ConnectedNodes != 1 || len(dHealthy.StatusIssues) != 0 {
		t.Fatalf("expected healthy, got %+v", dHealthy)
	}

	// 3. Ready when DB, Redis, and daemon connections are healthy.
	ready, checks := checker.Ready(ctx)
	if !ready || checks["database"]["ok"] != true || checks["redis"]["ok"] != true || checks["daemonConnections"]["ok"] != true {
		t.Fatalf("expected ready=true, got ready=%v checks=%+v", ready, checks)
	}

	// 4. Ready with 0 total nodes reports "No nodes registered yet" and stays ready.
	stub.nodeCount = 0
	readyNoNodes, checksNoNodes := checker.Ready(ctx)
	if !readyNoNodes || checksNoNodes["daemonConnections"]["detail"] != "No nodes registered yet" {
		t.Fatalf("unexpected zero-node ready: ready=%v checks=%+v", readyNoNodes, checksNoNodes)
	}

	// 5. Unhealthy DB + unavailable Redis -> Detailed is "unhealthy" and Ready is false.
	ClearCache()
	redistest.TakeDown(t, mr)
	stub.nodeCount = 1
	mgrEmpty := nodes.NewManager(sessionregistry.New(), q, nil, time.Second)
	badChecker := New(unhealthyPool, q, rdb, mgrEmpty)
	shortCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	dUnhealthy := badChecker.Detailed(shortCtx)
	if dUnhealthy.Status != "unhealthy" || dUnhealthy.Database["connected"] != false {
		t.Fatalf("expected unhealthy, got %+v", dUnhealthy)
	}

	readyFail, checksFail := badChecker.Ready(shortCtx)
	if readyFail || checksFail["database"]["ok"] != false || checksFail["redis"]["ok"] != false || checksFail["daemonConnections"]["ok"] != false {
		t.Fatalf("expected ready=false across all checks, got ready=%v checks=%+v", readyFail, checksFail)
	}

	// 6. NodeHealth query error propagates.
	stub.queryErr = errors.New("nodes query failed")
	if _, err := checker.NodeHealth(ctx); err == nil {
		t.Fatal("expected NodeHealth error")
	}
}

func TestHostInfoParseEdgeCases(t *testing.T) {
	t.Parallel()

	// parseCPUInfoModelName: Processor fallback, blank value, and no match.
	if got := parseCPUInfoModelName("Processor : ARMv8 Processor\n"); got != "ARMv8 Processor" {
		t.Fatalf("Processor fallback = %q", got)
	}
	if got := parseCPUInfoModelName("model name :\nHardware :  \nother : x\n"); got != "" {
		t.Fatalf("expected empty for blank/unmatched cpuinfo, got %q", got)
	}

	// parseMemInfo: fallback without MemAvailable, zero MemTotal, malformed lines, available > total.
	noAvail := "short\nMemTotal: bad kB\nMemTotal: 1000 kB\nMemFree: 200 kB\nBuffers: 100 kB\nCached: 100 kB\n"
	got := parseMemInfo(noAvail)
	if got.Total != 1000*1024 || got.Used != 600*1024 {
		t.Fatalf("parseMemInfo fallback = %+v", got)
	}

	if zero := parseMemInfo("MemFree: 100 kB\n"); zero.Total != 0 || zero.Used != 0 {
		t.Fatalf("expected zero struct when MemTotal missing, got %+v", zero)
	}

	availExceeds := parseMemInfo("MemTotal: 100 kB\nMemAvailable: 200 kB\n")
	if availExceeds.Used != 0 || availExceeds.Total != 100*1024 {
		t.Fatalf("available > total should clamp Used=0, got %+v", availExceeds)
	}
}
