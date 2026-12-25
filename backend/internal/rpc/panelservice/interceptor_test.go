package panelservice

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services/cloudv2connect"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type interceptorBoolRow struct {
	val bool
	err error
}

func (r interceptorBoolRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*bool) = r.val
	return nil
}

type interceptorStubDB struct {
	active bool
	err    error
}

func (d *interceptorStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (d *interceptorStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, pgx.ErrNoRows
}
func (d *interceptorStubDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "GetUserAuthStatus") {
		return interceptorBoolRow{val: d.active, err: d.err}
	}
	return interceptorBoolRow{err: pgx.ErrNoRows}
}

type fakeAnyReq struct {
	connect.AnyRequest
	spec   connect.Spec
	header http.Header
}

func (f *fakeAnyReq) Spec() connect.Spec  { return f.spec }
func (f *fakeAnyReq) Header() http.Header { return f.header }

type fakeStreamConn struct {
	connect.StreamingHandlerConn
	spec   connect.Spec
	header http.Header
}

func (f *fakeStreamConn) Spec() connect.Spec         { return f.spec }
func (f *fakeStreamConn) RequestHeader() http.Header { return f.header }

func TestJWTAuthInterceptor(t *testing.T) {
	const secret = "test-panel-jwt-secret-32-chars-min!"
	interceptor := NewJWTAuthInterceptor(secret)

	validToken, err := auth.SignAccessToken(secret, auth.Claims{
		UserID:   "usr-1",
		Username: "alice",
		Role:     "admin",
	}, time.Hour)
	if err != nil {
		t.Fatalf("SignAccessToken: %v", err)
	}

	panelProc := "/" + cloudv2connect.PanelServiceName + "/SubscribeEvents"
	otherProc := "/aelion.cloud.v2.DaemonService/Connect"

	t.Run("unary bypasses non-panel service", func(t *testing.T) {
		called := false
		fn := interceptor.WrapUnary(func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			called = true
			return nil, nil
		})
		_, err := fn(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: otherProc},
			header: http.Header{},
		})
		if err != nil || !called {
			t.Fatalf("expected bypass: called=%v err=%v", called, err)
		}
	})

	t.Run("unary rejects missing and invalid bearer", func(t *testing.T) {
		fn := interceptor.WrapUnary(func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			t.Fatal("next should not be called")
			return nil, nil
		})
		_, err := fn(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: panelProc},
			header: http.Header{},
		})
		if connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("missing header code = %v, want Unauthenticated", connect.CodeOf(err))
		}

		badHdr := http.Header{}
		badHdr.Set("Authorization", "Bearer not-a-valid-jwt")
		_, err = fn(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: panelProc},
			header: badHdr,
		})
		if connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("bad token code = %v, want Unauthenticated", connect.CodeOf(err))
		}
	})

	t.Run("unary authenticates valid bearer and attaches claims", func(t *testing.T) {
		hdr := http.Header{}
		hdr.Set("Authorization", "Bearer "+validToken)
		fn := interceptor.WrapUnary(func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			claims, err := UserFromContext(ctx)
			if err != nil {
				t.Fatalf("UserFromContext: %v", err)
			}
			if claims.UserID != "usr-1" || claims.Username != "alice" {
				t.Fatalf("unexpected claims: %+v", claims)
			}
			return nil, nil
		})
		if _, err := fn(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: panelProc},
			header: hdr,
		}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("streaming handler bypass, reject, and authenticate", func(t *testing.T) {
		called := 0
		fn := interceptor.WrapStreamingHandler(func(ctx context.Context, conn connect.StreamingHandlerConn) error {
			called++
			if conn.Spec().Procedure == panelProc {
				claims, err := UserFromContext(ctx)
				if err != nil || claims.UserID != "usr-1" {
					t.Fatalf("claims=%+v err=%v", claims, err)
				}
			}
			return nil
		})

		if err := fn(context.Background(), &fakeStreamConn{spec: connect.Spec{Procedure: otherProc}, header: http.Header{}}); err != nil {
			t.Fatalf("other proc failed: %v", err)
		}
		if err := fn(context.Background(), &fakeStreamConn{spec: connect.Spec{Procedure: panelProc}, header: http.Header{}}); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("missing auth stream code = %v", connect.CodeOf(err))
		}
		hdr := http.Header{}
		hdr.Set("Authorization", "Bearer "+validToken)
		if err := fn(context.Background(), &fakeStreamConn{spec: connect.Spec{Procedure: panelProc}, header: hdr}); err != nil {
			t.Fatalf("valid stream failed: %v", err)
		}
		if called != 2 {
			t.Fatalf("called = %d, want 2", called)
		}
	})

	t.Run("streaming client passthrough and missing context error", func(t *testing.T) {
		base := func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn { return nil }
		if interceptor.WrapStreamingClient(base) == nil {
			t.Fatal("expected non-nil streaming client wrapper")
		}
		if _, err := UserFromContext(context.Background()); connect.CodeOf(err) != connect.CodeInternal {
			t.Fatalf("missing context code = %v, want Internal", connect.CodeOf(err))
		}
	})
}

func TestJWTAuthInterceptorInactiveAndRevokedUsers(t *testing.T) {
	const secret = "test-panel-jwt-secret-32-chars-min!"
	panelProc := "/" + cloudv2connect.PanelServiceName + "/SubscribeEvents"

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	tokenV0, err := auth.SignAccessToken(secret, auth.Claims{
		UserID: "usr-sec-1", Username: "alice", Role: "viewer", AuthVersion: 0,
	}, time.Hour)
	if err != nil {
		t.Fatalf("SignAccessToken: %v", err)
	}
	hdr := http.Header{"Authorization": []string{"Bearer " + tokenV0}}

	t.Run("rejects disabled user on unary and stream", func(t *testing.T) {
		ic := NewJWTAuthInterceptor(secret).WithAuthBackend(db.New(&interceptorStubDB{active: false}), rdb, true)
		unary := ic.WrapUnary(func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
			t.Fatal("next must not run for inactive user")
			return nil, nil
		})
		if _, err := unary(context.Background(), &fakeAnyReq{spec: connect.Spec{Procedure: panelProc}, header: hdr}); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("unary inactive code = %v, want Unauthenticated", connect.CodeOf(err))
		}
		stream := ic.WrapStreamingHandler(func(context.Context, connect.StreamingHandlerConn) error {
			t.Fatal("next must not run for inactive user")
			return nil
		})
		if err := stream(context.Background(), &fakeStreamConn{spec: connect.Spec{Procedure: panelProc}, header: hdr}); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("stream inactive code = %v, want Unauthenticated", connect.CodeOf(err))
		}
	})

	t.Run("rejects revoked token and accepts refreshed version", func(t *testing.T) {
		ic := NewJWTAuthInterceptor(secret).WithAuthBackend(db.New(&interceptorStubDB{active: true}), rdb, true)
		ver := auth.RevokeUserAuth(context.Background(), rdb, "usr-sec-1")

		unary := ic.WrapUnary(func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
			return nil, nil
		})
		if _, err := unary(context.Background(), &fakeAnyReq{spec: connect.Spec{Procedure: panelProc}, header: hdr}); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("revoked token code = %v, want Unauthenticated", connect.CodeOf(err))
		}

		freshTok, err := auth.SignAccessToken(secret, auth.Claims{
			UserID: "usr-sec-1", Username: "alice", Role: "viewer", AuthVersion: ver,
		}, time.Hour)
		if err != nil {
			t.Fatalf("SignAccessToken: %v", err)
		}
		freshHdr := http.Header{"Authorization": []string{"Bearer " + freshTok}}
		if _, err := unary(context.Background(), &fakeAnyReq{spec: connect.Spec{Procedure: panelProc}, header: freshHdr}); err != nil {
			t.Fatalf("fresh token failed: %v", err)
		}
	})

	t.Run("rejects node registration token and propagates DB error as Internal", func(t *testing.T) {
		ic := NewJWTAuthInterceptor(secret).WithAuthBackend(db.New(&interceptorStubDB{err: errors.New("db fail")}), rdb, true)
		unary := ic.WrapUnary(func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) { return nil, nil })

		nodeTok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"type": "node_registration", "nodeId": "n1", "exp": time.Now().Add(time.Hour).Unix(),
		}).SignedString([]byte(secret))
		if _, err := unary(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: panelProc},
			header: http.Header{"Authorization": []string{"Bearer " + nodeTok}},
		}); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("node token code = %v, want Unauthenticated", connect.CodeOf(err))
		}

		freshTok, _ := auth.SignAccessToken(secret, auth.Claims{UserID: "usr-db-err", Username: "bob", Role: "viewer"}, time.Hour)
		if _, err := unary(context.Background(), &fakeAnyReq{
			spec:   connect.Spec{Procedure: panelProc},
			header: http.Header{"Authorization": []string{"Bearer " + freshTok}},
		}); connect.CodeOf(err) != connect.CodeInternal {
			t.Fatalf("db err code = %v, want Internal", connect.CodeOf(err))
		}
	})
}
