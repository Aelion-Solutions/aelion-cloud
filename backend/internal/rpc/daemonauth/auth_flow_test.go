package daemonauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services/cloudv2connect"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type authStubDB struct {
	node          *db.Node
	nodeErr       error
	security      *db.NodeSecurity
	secErr        error
	settings      map[string]string
	execCalls     []string
	lockedUntil   *time.Time
	recordedFails int32
	resetCalled   bool
}

type authStubRow struct {
	scan func(dest ...any) error
}

func (r authStubRow) Scan(dest ...any) error { return r.scan(dest...) }

func (d *authStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.execCalls = append(d.execCalls, sql)
	switch {
	case strings.Contains(sql, "LockNodeSecurity"):
		if len(args) >= 3 {
			if n, ok := args[1].(int32); ok {
				d.recordedFails = n
			}
			if t, ok := args[2].(*time.Time); ok {
				d.lockedUntil = t
			}
		}
	case strings.Contains(sql, "UpdateNodeSecurityAuthFailures"):
		if len(args) >= 2 {
			if n, ok := args[1].(int32); ok {
				d.recordedFails = n
			}
		}
	case strings.Contains(sql, "ResetNodeSecurityAuth"):
		d.resetCalled = true
	}
	return pgconn.CommandTag{}, nil
}

func (d *authStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

func (d *authStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "GetSettingByKey"):
		return authStubRow{scan: func(dest ...any) error {
			if len(args) > 0 {
				if key, ok := args[0].(string); ok {
					if val, found := d.settings[key]; found {
						*dest[0].(*string) = key
						*dest[1].(*string) = val
						*dest[2].(*string) = "string"
						*dest[3].(*string) = "nodes"
						return nil
					}
				}
			}
			return pgx.ErrNoRows
		}}
	case strings.Contains(sql, "GetNodeByID"):
		return authStubRow{scan: func(dest ...any) error {
			if d.nodeErr != nil {
				return d.nodeErr
			}
			if d.node == nil {
				return pgx.ErrNoRows
			}
			n := d.node
			*dest[0].(*string) = n.ID
			*dest[1].(*string) = n.Name
			*dest[2].(*string) = n.Hostname
			*dest[3].(**db.PersistedNodeStatus) = n.Status
			*dest[4].(*bool) = n.IsDraining
			*dest[5].(**time.Time) = n.DrainStartedAt
			*dest[6].(**string) = n.DrainReason
			*dest[7].(**string) = n.Location
			*dest[8].(*[]byte) = n.Tags
			*dest[9].(**time.Time) = n.LastHeartbeat
			*dest[10].(*time.Time) = n.CreatedAt
			*dest[11].(*time.Time) = n.UpdatedAt
			return nil
		}}
	case strings.Contains(sql, "GetNodeSecurityByNodeID"):
		return authStubRow{scan: func(dest ...any) error {
			if d.secErr != nil {
				return d.secErr
			}
			if d.security == nil {
				return pgx.ErrNoRows
			}
			s := d.security
			*dest[0].(*string) = s.ID
			*dest[1].(*string) = s.NodeID
			*dest[2].(**string) = s.PublicKey
			*dest[3].(**string) = s.BackendPublicKey
			*dest[4].(**string) = s.BackendPrivateKey
			*dest[5].(**string) = s.RegistrationToken
			*dest[6].(**time.Time) = s.TokenExpiresAt
			*dest[7].(*bool) = s.IsRegistered
			*dest[8].(**time.Time) = s.LastAuthAt
			*dest[9].(*int32) = s.AuthFailures
			*dest[10].(**time.Time) = s.LockedUntil
			*dest[11].(**string) = s.KeyFingerprint
			*dest[12].(**time.Time) = s.KeyCreatedAt
			*dest[13].(**time.Time) = s.KeyRotationDue
			*dest[14].(*time.Time) = s.CreatedAt
			*dest[15].(*time.Time) = s.UpdatedAt
			return nil
		}}
	default:
		return authStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type spyLockEvents struct {
	events.Nop
	lockedCount int
	lastReason  string
}

func (s *spyLockEvents) OnNodeLocked(_ string, reason string, _ time.Time) {
	s.lockedCount++
	s.lastReason = reason
}

func generateTestRSA(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("MarshalPKIXPublicKey: %v", err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	return key, pubPEM
}

func newTestAuthEnv(t *testing.T, stub *authStubDB) (*Authenticator, *miniredis.Miniredis, *spyLockEvents) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	st := &store.Store{Queries: db.New(stub)}
	setSvc := settings.NewService(st, nil)
	ev := &spyLockEvents{}
	a := New(st, rdb, setSvc, ev)
	return a, mr, ev
}

func TestAuthenticateFlows(t *testing.T) {
	priv, pubPEM := generateTestRSA(t)
	fixedNow := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	tsMs := float64(fixedNow.UnixMilli())
	entropy := "0123456789abcdef0123456789abcdef"
	validChallenge := fmt.Sprintf("node-1:%d:%s", fixedNow.UnixMilli(), entropy)
	validSig := signChallenge(t, priv, validChallenge)

	makeHeaders := func() *Headers {
		return &Headers{
			NodeID:        "node-1",
			Challenge:     validChallenge,
			Signature:     validSig,
			Timestamp:     tsMs,
			DaemonVersion: "0.6.0",
		}
	}

	t.Run("success and replay rejection", func(t *testing.T) {
		rotDue := fixedNow.Add(24 * time.Hour)
		stub := &authStubDB{
			node:     &db.Node{ID: "node-1", Name: "eu-west-1"},
			security: &db.NodeSecurity{NodeID: "node-1", IsRegistered: true, PublicKey: &pubPEM, KeyRotationDue: &rotDue},
		}
		a, _, _ := newTestAuthEnv(t, stub)
		a.now = func() time.Time { return fixedNow }

		ctx := context.Background()
		dctx, f := a.Authenticate(ctx, makeHeaders())
		if f != nil || dctx == nil {
			t.Fatalf("expected auth success, got dctx=%+v fail=%+v", dctx, f)
		}
		if dctx.NodeID != "node-1" || dctx.NodeName != "eu-west-1" || dctx.DaemonVersion != "0.6.0" {
			t.Fatalf("unexpected context: %+v", dctx)
		}
		if !stub.resetCalled {
			t.Fatal("expected ResetNodeSecurityAuth to be called")
		}

		// Second attempt with identical challenge must be rejected as replay.
		_, f2 := a.Authenticate(ctx, makeHeaders())
		if f2 == nil || f2.Code != FailChallengeReused || f2.Error() == "" {
			t.Fatalf("expected replay failure, got %+v", f2)
		}
	})

	t.Run("validation and state failure cases", func(t *testing.T) {
		ctx := context.Background()
		rotDue := fixedNow.Add(time.Hour)
		pastDue := fixedNow.Add(-time.Hour)
		futureLock := fixedNow.Add(10 * time.Minute)

		cases := []struct {
			name     string
			mutate   func(h *Headers, stub *authStubDB)
			wantCode FailureCode
		}{
			{"bad challenge", func(h *Headers, _ *authStubDB) { h.Challenge = "bad" }, FailInvalidChallenge},
			{"node mismatch", func(h *Headers, _ *authStubDB) { h.NodeID = "other-node" }, FailChallengeMismatch},
			{"timestamp mismatch", func(h *Headers, _ *authStubDB) { h.Timestamp = tsMs + 1 }, FailInvalidTimestamp},
			{"version too old", func(h *Headers, _ *authStubDB) { h.DaemonVersion = "0.1.0" }, FailVersionTooOld},
			{"challenge expired", func(h *Headers, _ *authStubDB) {
				old := fixedNow.Add(-2 * time.Minute).UnixMilli()
				h.Timestamp = float64(old)
				h.Challenge = fmt.Sprintf("node-1:%d:%s", old, entropy)
			}, FailChallengeExpired},
			{"node not found", func(_ *Headers, stub *authStubDB) { stub.node = nil }, FailNodeNotFound},
			{"node db error", func(_ *Headers, stub *authStubDB) { stub.nodeErr = errors.New("boom") }, FailNodeNotFound},
			{"not registered", func(_ *Headers, stub *authStubDB) { stub.security.IsRegistered = false }, FailNodeNotRegistered},
			{"node locked", func(_ *Headers, stub *authStubDB) { stub.security.LockedUntil = &futureLock }, FailNodeLocked},
			{"key rotation overdue", func(_ *Headers, stub *authStubDB) { stub.security.KeyRotationDue = &pastDue }, FailKeyRotationOverdue},
			{"invalid signature increments failures", func(h *Headers, stub *authStubDB) {
				h.Signature = "aW52YWxpZA=="
				stub.security.AuthFailures = 1
			}, FailInvalidSignature},
			{"invalid signature locks at threshold", func(h *Headers, stub *authStubDB) {
				h.Signature = "aW52YWxpZA=="
				stub.security.AuthFailures = 4
			}, FailNodeLockedAfterFailures},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				stub := &authStubDB{
					node:     &db.Node{ID: "node-1", Name: "eu-west-1"},
					security: &db.NodeSecurity{NodeID: "node-1", IsRegistered: true, PublicKey: &pubPEM, KeyRotationDue: &rotDue},
				}
				a, _, ev := newTestAuthEnv(t, stub)
				a.now = func() time.Time { return fixedNow }
				h := makeHeaders()
				tc.mutate(h, stub)

				_, f := a.Authenticate(ctx, h)
				if f == nil || f.Code != tc.wantCode {
					t.Fatalf("got fail=%+v, want %s", f, tc.wantCode)
				}
				if tc.wantCode == FailNodeLockedAfterFailures && (stub.lockedUntil == nil || ev.lockedCount != 1) {
					t.Fatalf("expected lockout DB write and event, lockedUntil=%v lockedCount=%d", stub.lockedUntil, ev.lockedCount)
				}
				if tc.wantCode == FailInvalidSignature && stub.recordedFails != 2 {
					t.Fatalf("expected recordedFails=2, got %d", stub.recordedFails)
				}
			})
		}
	})

	t.Run("redis error fails closed", func(t *testing.T) {
		stub := &authStubDB{
			node:     &db.Node{ID: "node-1", Name: "eu-west-1"},
			security: &db.NodeSecurity{NodeID: "node-1", IsRegistered: true, PublicKey: &pubPEM},
		}
		a, mr, _ := newTestAuthEnv(t, stub)
		a.now = func() time.Time { return fixedNow }
		mr.Close()
		_, f := a.Authenticate(context.Background(), makeHeaders())
		if f == nil || f.Code != FailChallengeReused {
			t.Fatalf("expected fail-closed replay error on redis outage, got %+v", f)
		}
	})

	t.Run("concurrent replay is atomically rejected via SetNX", func(t *testing.T) {
		stub := &authStubDB{
			node:     &db.Node{ID: "node-1", Name: "eu-west-1"},
			security: &db.NodeSecurity{NodeID: "node-1", IsRegistered: true, PublicKey: &pubPEM},
		}
		a, _, _ := newTestAuthEnv(t, stub)
		a.now = func() time.Time { return fixedNow }

		const workers = 16
		start := make(chan struct{})
		var succeeded atomic.Int32
		var reused atomic.Int32
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				<-start
				dctx, f := a.Authenticate(context.Background(), makeHeaders())
				if f == nil && dctx != nil {
					succeeded.Add(1)
				} else if f != nil && f.Code == FailChallengeReused {
					reused.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()

		if got := succeeded.Load(); got != 1 {
			t.Fatalf("concurrent replay succeeded = %d, want exactly 1", got)
		}
		if got := reused.Load(); got != workers-1 {
			t.Fatalf("concurrent replay reused = %d, want %d", got, workers-1)
		}
	})
}

type fakeDaemonReq struct {
	connect.AnyRequest
	spec   connect.Spec
	header http.Header
}

func (f *fakeDaemonReq) Spec() connect.Spec  { return f.spec }
func (f *fakeDaemonReq) Header() http.Header { return f.header }

type fakeDaemonStream struct {
	connect.StreamingHandlerConn
	spec   connect.Spec
	header http.Header
}

func (f *fakeDaemonStream) Spec() connect.Spec         { return f.spec }
func (f *fakeDaemonStream) RequestHeader() http.Header { return f.header }

func TestHTTPMiddlewareAndInterceptor(t *testing.T) {
	priv, pubPEM := generateTestRSA(t)
	fixedNow := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	entropy1 := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	entropy2 := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	entropy3 := "cccccccccccccccccccccccccccccccc"

	stub := &authStubDB{
		node:     &db.Node{ID: "node-1", Name: "node-alpha"},
		security: &db.NodeSecurity{NodeID: "node-1", IsRegistered: true, PublicKey: &pubPEM},
	}
	a, _, _ := newTestAuthEnv(t, stub)
	a.now = func() time.Time { return fixedNow }

	signedHeader := func(entropy string) http.Header {
		ch := fmt.Sprintf("node-1:%d:%s", fixedNow.UnixMilli(), entropy)
		h := http.Header{}
		h.Set("x-node-id", "node-1")
		h.Set("x-challenge", ch)
		h.Set("x-signature", signChallenge(t, priv, ch))
		h.Set("x-timestamp", fmt.Sprintf("%d", fixedNow.UnixMilli()))
		h.Set("x-daemon-version", "0.6.0")
		return h
	}

	// HTTP middleware: missing headers -> 401
	mw := a.HTTPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dctx := HTTPFromContext(r.Context())
		if dctx == nil || dctx.NodeID != "node-1" {
			t.Fatalf("unexpected HTTPFromContext: %+v", dctx)
		}
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/daemon/test", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing headers status = %d, want 401", rec.Code)
	}

	// HTTP middleware: bad signature -> 401
	badReq := httptest.NewRequest(http.MethodGet, "/api/daemon/test", nil)
	badReq.Header = signedHeader(entropy1)
	badReq.Header.Set("x-signature", "bad")
	rec = httptest.NewRecorder()
	mw.ServeHTTP(rec, badReq)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad sig status = %d, want 401", rec.Code)
	}

	// HTTP middleware: valid -> 200
	okReq := httptest.NewRequest(http.MethodGet, "/api/daemon/test", nil)
	okReq.Header = signedHeader(entropy1)
	rec = httptest.NewRecorder()
	mw.ServeHTTP(rec, okReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid status = %d, want 200", rec.Code)
	}

	// Connect interceptor
	ic := NewInterceptor(a)
	daemonProc := "/" + cloudv2connect.DaemonServiceName + "/Session"
	otherProc := "/aelion.cloud.v2.PanelService/Subscribe"

	// Non-daemon bypass (unary & streaming)
	unary := ic.WrapUnary(func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if req.Spec().Procedure == daemonProc {
			dctx, err := FromContext(ctx)
			if err != nil || dctx.NodeID != "node-1" {
				t.Fatalf("FromContext: %+v err=%v", dctx, err)
			}
		}
		return nil, nil
	})
	if _, err := unary(context.Background(), &fakeDaemonReq{spec: connect.Spec{Procedure: otherProc}, header: http.Header{}}); err != nil {
		t.Fatalf("bypass unary err: %v", err)
	}
	if _, err := unary(context.Background(), &fakeDaemonReq{spec: connect.Spec{Procedure: daemonProc}, header: http.Header{}}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("missing headers unary code = %v", connect.CodeOf(err))
	}
	if _, err := unary(context.Background(), &fakeDaemonReq{spec: connect.Spec{Procedure: daemonProc}, header: signedHeader(entropy2)}); err != nil {
		t.Fatalf("valid unary err: %v", err)
	}

	// Streaming handler bypass, failure (permission denied for old version), and success
	streamFn := ic.WrapStreamingHandler(func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		return nil
	})
	if err := streamFn(context.Background(), &fakeDaemonStream{spec: connect.Spec{Procedure: otherProc}, header: http.Header{}}); err != nil {
		t.Fatalf("bypass stream err: %v", err)
	}
	oldHdr := signedHeader(entropy3)
	oldHdr.Set("x-daemon-version", "0.1.0")
	if err := streamFn(context.Background(), &fakeDaemonStream{spec: connect.Spec{Procedure: daemonProc}, header: oldHdr}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("old version stream code = %v, want PermissionDenied", connect.CodeOf(err))
	}
	if err := streamFn(context.Background(), &fakeDaemonStream{spec: connect.Spec{Procedure: daemonProc}, header: signedHeader(entropy3)}); err != nil {
		t.Fatalf("valid stream err: %v", err)
	}

	if ic.WrapStreamingClient(func(context.Context, connect.Spec) connect.StreamingClientConn { return nil }) == nil {
		t.Fatal("WrapStreamingClient returned nil")
	}
	if _, err := FromContext(context.Background()); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("FromContext missing = %v, want Internal", connect.CodeOf(err))
	}
	if connectCode(FailNodeNotFound) != connect.CodeNotFound {
		t.Fatal("FailNodeNotFound should map to CodeNotFound")
	}
	if connectCode(FailNodeLocked) != connect.CodePermissionDenied {
		t.Fatal("FailNodeLocked should map to CodePermissionDenied")
	}
	if connectCode(FailInvalidSignature) != connect.CodeUnauthenticated {
		t.Fatal("FailInvalidSignature should map to CodeUnauthenticated")
	}
}
