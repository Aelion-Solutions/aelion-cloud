package daemonauth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"connectrpc.com/connect"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services/cloudv2connect"
)

type contextKeyType struct{}

var contextKey contextKeyType

// FromContext returns the authenticated daemon context set by the interceptor.
func FromContext(ctx context.Context) (*Context, error) {
	dctx, ok := ctx.Value(contextKey).(*Context)
	if !ok || dctx == nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("daemon context missing"))
	}
	return dctx, nil
}

// WithContext injects a daemon context (used by tests).
func WithContext(ctx context.Context, dctx *Context) context.Context {
	return context.WithValue(ctx, contextKey, dctx)
}

// HTTPFromContext returns the daemon identity for HTTP /api/daemon/* routes.
func HTTPFromContext(ctx context.Context) *Context {
	dctx, _ := ctx.Value(contextKey).(*Context)
	return dctx
}

// HTTPMiddleware authenticates daemon HTTP routes (ports requireDaemonAuth).
func (a *Authenticator) HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := ReadHeaders(r.Header)
		if h == nil {
			respond.Error(w, http.StatusUnauthorized, "MISSING_HEADERS", "Missing daemon authentication metadata")
			return
		}
		h.ClientIP = normalizeClientIP(r.RemoteAddr)
		dctx, failure := a.Authenticate(r.Context(), h)
		if failure != nil {
			respond.Error(w, failure.HTTPStatus, string(failure.Code), failure.Message)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithContext(r.Context(), dctx)))
	})
}

// connectCode ports connectCodeForFailure.
func connectCode(code FailureCode) connect.Code {
	switch code {
	case FailNodeNotFound:
		return connect.CodeNotFound
	case FailRateLimited:
		return connect.CodeResourceExhausted
	case FailServiceUnavailable:
		return connect.CodeUnavailable
	case FailVersionInvalid, FailVersionTooOld, FailVersionTooNew, FailVersionPinMismatch,
		FailNodeNotRegistered, FailNodeLocked, FailKeyRotationOverdue, FailNodeLockedAfterFailures:
		return connect.CodePermissionDenied
	default:
		return connect.CodeUnauthenticated
	}
}

// Interceptor is the Connect interceptor applying daemon auth to the
// DaemonService (ports daemonAuthInterceptor).
type Interceptor struct {
	auth *Authenticator
}

func NewInterceptor(auth *Authenticator) *Interceptor {
	return &Interceptor{auth: auth}
}

var _ connect.Interceptor = (*Interceptor)(nil)

func isDaemonService(procedure string) bool {
	return strings.HasPrefix(procedure, "/"+cloudv2connect.DaemonServiceName+"/")
}

func (i *Interceptor) authenticate(ctx context.Context, header http.Header, peerAddr string, opts AuthOptions) (context.Context, error) {
	h := ReadHeaders(header)
	if h == nil {
		return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("missing daemon authentication metadata"))
	}
	h.ClientIP = normalizeClientIP(peerAddr)
	dctx, failure := i.auth.AuthenticateWithOptions(ctx, h, opts)
	if failure != nil {
		return ctx, connect.NewError(connectCode(failure.Code), errors.New(failure.Message))
	}
	return WithContext(ctx, dctx), nil
}

func (i *Interceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if !isDaemonService(req.Spec().Procedure) {
			return next(ctx, req)
		}
		opts := AuthOptions{
			AllowOverdueKeyRotation: req.Spec().Procedure == cloudv2connect.DaemonServiceRotateDaemonKeysProcedure,
		}
		ctx, err := i.authenticate(ctx, req.Header(), req.Peer().Addr, opts)
		if err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (i *Interceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i *Interceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if !isDaemonService(conn.Spec().Procedure) {
			return next(ctx, conn)
		}
		ctx, err := i.authenticate(ctx, conn.RequestHeader(), conn.Peer().Addr, AuthOptions{})
		if err != nil {
			return err
		}
		return next(ctx, conn)
	}
}
