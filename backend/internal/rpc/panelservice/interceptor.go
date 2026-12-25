package panelservice

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"connectrpc.com/connect"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services/cloudv2connect"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type userContextKeyType struct{}

var userContextKey userContextKeyType

// JWTAuthInterceptor ports backend/rpc/interceptors/jwt-auth.ts:
// requires a valid `Authorization: Bearer <jwt>` header on every
// PanelService call (unary or streaming) and attaches the verified claims
// to the request context.
type JWTAuthInterceptor struct {
	secret        string
	q             *db.Queries
	rdb           *redis.Client
	strictMissing bool
	customBackend bool
}

// NewJWTAuthInterceptor builds the interceptor using the panel JWT secret
// (the same secret internal/auth.VerifyAccessToken checks REST bearer
// tokens against).
func NewJWTAuthInterceptor(secret string) *JWTAuthInterceptor {
	return &JWTAuthInterceptor{secret: secret}
}

// WithAuthBackend configures explicit DB/Redis handles for active-user and
// revocation checks (used by tests or explicit wiring).
func (i *JWTAuthInterceptor) WithAuthBackend(q *db.Queries, rdb *redis.Client, strictMissing bool) *JWTAuthInterceptor {
	i.q = q
	i.rdb = rdb
	i.strictMissing = strictMissing
	i.customBackend = true
	return i
}

var _ connect.Interceptor = (*JWTAuthInterceptor)(nil)

func isPanelService(procedure string) bool {
	return strings.HasPrefix(procedure, "/"+cloudv2connect.PanelServiceName+"/")
}

func (i *JWTAuthInterceptor) authenticate(ctx context.Context, header http.Header) (context.Context, error) {
	authHeader := header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	token := strings.TrimPrefix(authHeader, "Bearer ")
	claims, err := auth.VerifyAccessToken(i.secret, token)
	if err != nil {
		return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("invalid or expired token"))
	}
	q, rdb, strict := i.q, i.rdb, i.strictMissing
	if !i.customBackend {
		q, rdb, strict = auth.ProcessAuthBackend()
	}
	if err := auth.ValidateJWTStatus(ctx, claims, q, rdb, strict); err != nil {
		switch {
		case errors.Is(err, auth.ErrUserInactive):
			return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("user account is inactive"))
		case errors.Is(err, auth.ErrTokenRevoked):
			return ctx, connect.NewError(connect.CodeUnauthenticated, errors.New("token has been revoked"))
		default:
			return ctx, connect.NewError(connect.CodeInternal, errors.New("authentication verification failed"))
		}
	}
	return context.WithValue(ctx, userContextKey, claims), nil
}

func (i *JWTAuthInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if !isPanelService(req.Spec().Procedure) {
			return next(ctx, req)
		}
		ctx, err := i.authenticate(ctx, req.Header())
		if err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (i *JWTAuthInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i *JWTAuthInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if !isPanelService(conn.Spec().Procedure) {
			return next(ctx, conn)
		}
		ctx, err := i.authenticate(ctx, conn.RequestHeader())
		if err != nil {
			return err
		}
		return next(ctx, conn)
	}
}

// UserFromContext ports getUserContext.
func UserFromContext(ctx context.Context) (*auth.Claims, error) {
	claims, ok := ctx.Value(userContextKey).(*auth.Claims)
	if !ok || claims == nil {
		return nil, connect.NewError(connect.CodeInternal, errors.New("user context missing"))
	}
	return claims, nil
}
