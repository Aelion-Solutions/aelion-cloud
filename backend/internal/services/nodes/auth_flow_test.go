package nodes

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type authFlowDB struct {
	nodeStubDB
	fpConflict bool
}

func (d *authFlowDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "FindNodeSecurityFingerprintConflict") {
		if d.fpConflict {
			return nodeStubRow{scan: func(dest ...any) error { *dest[0].(*string) = "other-node"; return nil }}
		}
		return nodeStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
	return d.nodeStubDB.QueryRow(ctx, sql, args...)
}

func TestNodeAuthFlows(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	fp := "SHA256:fp1"

	stub := &authFlowDB{
		nodeStubDB: nodeStubDB{
			nodesByID: map[string]db.Node{
				"n1": {ID: "n1", Name: "Edge-1", Hostname: "edge1.example.com"},
			},
			secByID: map[string]db.NodeSecurity{
				"n1": {NodeID: "n1", IsRegistered: false},
			},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	reg := sessionregistry.New()
	mgr := NewManager(reg, q, nil, 0)
	cfg := &config.Config{}
	cfg.JWT.Secret = "node-auth-test-jwt-secret-32-chars"
	sec := secrets.NewManager()
	svc := NewService(st, mgr, settings.NewService(st, cfg), sec, cfg, events.Nop{}, nil)
	ctx := context.Background()

	// GenerateRegistrationToken
	if _, err := svc.GenerateRegistrationToken(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing node token: %+v", err)
	}
	tokRes, svcErr := svc.GenerateRegistrationToken(ctx, "n1")
	if svcErr != nil || tokRes["token"] == "" || tokRes["nodeName"] != "Edge-1" {
		t.Fatalf("GenerateRegistrationToken: %+v err=%+v", tokRes, svcErr)
	}
	token := tokRes["token"].(string)
	tokHash := hashToken(token)

	// Register error cases: invalid token, token unused/mismatch, expired, invalid key, key conflict, missing master secret
	if _, err := svc.Register(ctx, "bad-jwt", "key"); err == nil || err.Code != "INVALID_TOKEN" {
		t.Fatalf("bad jwt: %+v", err)
	}
	if _, err := svc.Register(ctx, token, "key"); err == nil || err.Code != "TOKEN_USED" {
		t.Fatalf("missing stored hash: %+v", err)
	}

	stub.secByID["n1"] = db.NodeSecurity{NodeID: "n1", RegistrationToken: &tokHash, TokenExpiresAt: &past}
	if _, err := svc.Register(ctx, token, "key"); err == nil || err.Code != "TOKEN_EXPIRED" {
		t.Fatalf("expired token: %+v", err)
	}

	stub.secByID["n1"] = db.NodeSecurity{NodeID: "n1", RegistrationToken: &tokHash, TokenExpiresAt: &future}
	if _, err := svc.Register(ctx, token, "not-a-pem"); err == nil || err.Code != "INVALID_KEY" {
		t.Fatalf("bad pem: %+v", err)
	}

	pubKey, _, err := secrets.GenerateNodeKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	stub.fpConflict = true
	if _, err := svc.Register(ctx, token, pubKey); err == nil || err.Code != "KEY_CONFLICT" {
		t.Fatalf("key conflict: %+v", err)
	}
	stub.fpConflict = false

	if _, err := svc.Register(ctx, token, pubKey); err == nil || err.Code != "SERVER_ERROR" {
		t.Fatalf("missing master secret: %+v", err)
	}

	// Register success
	sec.SetMasterSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	regRes, svcErr := svc.Register(ctx, token, pubKey)
	if svcErr != nil || regRes["nodeId"] != "n1" || !strings.Contains(regRes["backendPublicKey"].(string), "BEGIN PUBLIC KEY") {
		t.Fatalf("Register success: %+v err=%+v", regRes, svcErr)
	}

	// RotateKeys: not registered, missing node, bad key, conflict, success
	if _, err := svc.RotateKeys(ctx, "missing", pubKey); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("RotateKeys missing: %+v", err)
	}
	if _, err := svc.RotateKeys(ctx, "n1", pubKey); err == nil || err.Code != "NOT_REGISTERED" {
		t.Fatalf("RotateKeys unregistered: %+v", err)
	}
	stub.secByID["n1"] = db.NodeSecurity{
		NodeID: "n1", IsRegistered: true, KeyFingerprint: &fp,
		KeyCreatedAt: &now, KeyRotationDue: &past, LastAuthAt: &now,
		AuthFailures: 2, LockedUntil: &future, TokenExpiresAt: &future,
	}
	if _, err := svc.RotateKeys(ctx, "n1", "bad"); err == nil || err.Code != "INVALID_KEY" {
		t.Fatalf("RotateKeys bad pem: %+v", err)
	}
	stub.fpConflict = true
	if _, err := svc.RotateKeys(ctx, "n1", pubKey); err == nil || err.Code != "KEY_CONFLICT" {
		t.Fatalf("RotateKeys conflict: %+v", err)
	}
	stub.fpConflict = false
	rotRes, svcErr := svc.RotateKeys(ctx, "n1", pubKey)
	if svcErr != nil || rotRes["nodeName"] != "Edge-1" {
		t.Fatalf("RotateKeys success: %+v err=%+v", rotRes, svcErr)
	}

	// AuthStatus
	stRes, svcErr := svc.AuthStatus(ctx, "n1")
	if svcErr != nil || stRes["isRegistered"] != true || stRes["isLocked"] != true || stRes["keyRotationOverdue"] != true || stRes["hasPendingToken"] != true {
		t.Fatalf("AuthStatus: %+v err=%+v", stRes, svcErr)
	}
	if _, err := svc.AuthStatus(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("AuthStatus missing: %+v", err)
	}

	// Migrate
	if _, err := svc.Migrate(ctx, "missing", "https://panel.example.com"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("Migrate missing: %+v", err)
	}
	migRes, svcErr := svc.Migrate(ctx, "n1", "https://panel.example.com")
	if svcErr != nil || !strings.Contains(migRes["instructions"].(string), "aelion-daemon register") {
		t.Fatalf("Migrate success: %+v err=%+v", migRes, svcErr)
	}
}
