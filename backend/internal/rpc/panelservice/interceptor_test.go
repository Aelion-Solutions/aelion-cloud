package panelservice

import (
	"context"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services/cloudv2connect"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
)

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
