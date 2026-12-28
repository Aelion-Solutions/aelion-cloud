package nodes

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// registrationClaims is the one-time node registration JWT payload.
type registrationClaims struct {
	Type     string `json:"type"`
	NodeID   string `json:"nodeId"`
	NodeName string `json:"nodeName"`
	jwt.RegisteredClaims
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func registrationSigningKey(secret string) []byte {
	sum := sha256.Sum256([]byte("aelion:node-registration:v1:" + secret))
	return sum[:]
}

func (s *Service) signRegistrationToken(nodeID, nodeName string, lifetime time.Duration) (string, error) {
	now := time.Now()
	claims := registrationClaims{
		Type:     "node_registration",
		NodeID:   nodeID,
		NodeName: nodeName,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(lifetime)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(registrationSigningKey(s.cfg.JWT.Secret))
}

func (s *Service) verifyRegistrationToken(token string) (*registrationClaims, error) {
	claims := &registrationClaims{}
	_, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method %v", t.Header["alg"])
		}
		return registrationSigningKey(s.cfg.JWT.Secret), nil
	})
	if err != nil {
		return nil, err
	}
	return claims, nil
}

const (
	errCodeInvalidKey = "INVALID_KEY"
	minRSAPublicBits  = 2048
	maxRSAPublicBits  = 4096
)

// validatePublicKey parses the PEM-encoded PKIX RSA public key and enforces
// key length strictly in [2048, 4096] bits to prevent weak keys and huge-key
// modular-exponentiation CPU DoS.
func validatePublicKey(publicKey string) *common.ServiceError {
	block, _ := pem.Decode([]byte(publicKey))
	if block == nil || block.Type != "PUBLIC KEY" {
		return common.Err("Invalid public key format (expected PEM)", errCodeInvalidKey)
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return common.Err("Invalid public key format (expected PEM)", errCodeInvalidKey)
	}
	rsaKey, ok := parsed.(*rsa.PublicKey)
	if !ok || rsaKey.N == nil || rsaKey.N.BitLen() < minRSAPublicBits || rsaKey.N.BitLen() > maxRSAPublicBits {
		return common.Err("Invalid public key (expected RSA 2048-4096 bits)", errCodeInvalidKey)
	}
	return nil
}

func (s *Service) hasFingerprintConflict(ctx context.Context, nodeID, fingerprint string) (bool, error) {
	_, err := s.q.FindNodeSecurityFingerprintConflict(ctx, db.FindNodeSecurityFingerprintConflictParams{
		NodeID:         nodeID,
		KeyFingerprint: &fingerprint,
	})
	if err == nil {
		return true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return false, err
}

// GenerateRegistrationToken ports auth.generateRegistrationToken.
func (s *Service) GenerateRegistrationToken(ctx context.Context, id string) (map[string]any, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("generateRegistrationToken error", "error", err)
		return nil, common.Err("Failed to generate registration token", "TOKEN_ERROR")
	}

	expirySeconds := s.settings.GetNumber(ctx, "node.registrationTokenExpiry", 3600)
	expiresAt := time.Now().Add(time.Duration(expirySeconds) * time.Second)

	token, err := s.signRegistrationToken(node.ID, node.Name, time.Duration(expirySeconds)*time.Second)
	if err != nil {
		s.log.Error("generateRegistrationToken error", "error", err)
		return nil, common.Err("Failed to generate registration token", "TOKEN_ERROR")
	}

	tokenHash := hashToken(token)
	if err := s.q.UpsertNodeSecurityRegistrationToken(ctx, db.UpsertNodeSecurityRegistrationTokenParams{
		ID:                store.NewID(),
		NodeID:            id,
		RegistrationToken: &tokenHash,
		TokenExpiresAt:    &expiresAt,
	}); err != nil {
		s.log.Error("generateRegistrationToken error", "error", err)
		return nil, common.Err("Failed to generate registration token", "TOKEN_ERROR")
	}

	return map[string]any{
		"token":     token,
		"expiresAt": common.ISO(expiresAt),
		"nodeName":  node.Name,
	}, nil
}

// Register ports auth.register (daemon exchanges token + public key).
func (s *Service) Register(ctx context.Context, token, publicKey string) (map[string]any, *common.ServiceError) {
	claims, err := s.verifyRegistrationToken(token)
	if err != nil {
		return nil, common.Err("Invalid or expired registration token", "INVALID_TOKEN")
	}
	if claims.Type != "node_registration" {
		return nil, common.Err("Invalid token type", "INVALID_TOKEN")
	}

	node, err := s.q.GetNodeByID(ctx, claims.NodeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("register error", "error", err)
		return nil, common.Err("Failed to register node", "REGISTRATION_ERROR")
	}

	security, err := s.q.GetNodeSecurityByNodeID(ctx, node.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node security record not found", "NOT_FOUND")
		}
		s.log.Error("register error", "error", err)
		return nil, common.Err("Failed to register node", "REGISTRATION_ERROR")
	}

	tokenHash := hashToken(token)
	if security.RegistrationToken == nil || *security.RegistrationToken != tokenHash {
		return nil, common.Err("Registration token already used or invalid", "TOKEN_USED")
	}
	if security.TokenExpiresAt != nil && security.TokenExpiresAt.Before(time.Now()) {
		return nil, common.Err("Registration token has expired", "TOKEN_EXPIRED")
	}

	if svcErr := validatePublicKey(publicKey); svcErr != nil {
		return nil, svcErr
	}

	fingerprint := secrets.KeyFingerprint(publicKey)
	conflict, err := s.hasFingerprintConflict(ctx, node.ID, fingerprint)
	if err != nil {
		s.log.Error("register error", "error", err)
		return nil, common.Err("Failed to register node", "REGISTRATION_ERROR")
	}
	if conflict {
		return nil, common.Err("Public key is already registered to another node", "KEY_CONFLICT")
	}

	backendPublicKey, backendPrivateKey, err := secrets.GenerateNodeKeyPair()
	if err != nil {
		s.log.Error("register error", "error", err)
		return nil, common.Err("Failed to register node", "REGISTRATION_ERROR")
	}

	if !s.secrets.HasMasterSecret() {
		s.log.Error("Master secret not available - secrets not initialized")
		return nil, common.Err("Server not properly initialized", "SERVER_ERROR")
	}
	masterSecret, err := s.secrets.MasterSecret()
	if err != nil {
		return nil, common.Err("Server not properly initialized", "SERVER_ERROR")
	}
	encryptedPrivateKey, err := secrets.EncryptNodePrivateKey(backendPrivateKey, masterSecret, node.ID)
	if err != nil {
		s.log.Error("register error", "error", err)
		return nil, common.Err("Failed to register node", "REGISTRATION_ERROR")
	}

	rotationDays := s.settings.GetNumber(ctx, "node.keyRotationDays", 90)
	now := time.Now()
	keyRotationDue := now.Add(time.Duration(rotationDays) * 24 * time.Hour)

	rowsAffected, err := s.q.RegisterNodeSecurity(ctx, db.RegisterNodeSecurityParams{
		NodeID:                    node.ID,
		PublicKey:                 &publicKey,
		BackendPublicKey:          &backendPublicKey,
		BackendPrivateKey:         &encryptedPrivateKey,
		KeyFingerprint:            &fingerprint,
		KeyCreatedAt:              &now,
		KeyRotationDue:            &keyRotationDue,
		LastAuthAt:                &now,
		ExpectedRegistrationToken: tokenHash,
	})
	if err != nil {
		s.log.Error("register error", "error", err)
		return nil, common.Err("Failed to register node", "REGISTRATION_ERROR")
	}
	if rowsAffected == 0 {
		return nil, common.Err("Registration token already used or expired", "TOKEN_USED")
	}

	s.log.Info(fmt.Sprintf("Node registered: %s (%s)", node.Name, node.ID))
	hostname := node.Hostname
	if hostname == "" {
		hostname = node.Name
	}
	s.events.OnNodeRegistered(node.ID, hostname)

	return map[string]any{
		"nodeId":           node.ID,
		"nodeName":         node.Name,
		"backendPublicKey": backendPublicKey,
		"keyRotationDue":   common.ISO(keyRotationDue),
	}, nil
}

// RotateKeys ports auth.rotateKeys.
func (s *Service) RotateKeys(ctx context.Context, id, newPublicKey string) (map[string]any, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("rotateKeys error", "error", err)
		return nil, common.Err("Failed to rotate keys", "ROTATION_ERROR")
	}

	security, err := s.q.GetNodeSecurityByNodeID(ctx, id)
	if err != nil || !security.IsRegistered {
		return nil, common.Err("Node is not registered", "NOT_REGISTERED")
	}

	if svcErr := validatePublicKey(newPublicKey); svcErr != nil {
		return nil, svcErr
	}

	fingerprint := secrets.KeyFingerprint(newPublicKey)
	conflict, err := s.hasFingerprintConflict(ctx, id, fingerprint)
	if err != nil {
		s.log.Error("rotateKeys error", "error", err)
		return nil, common.Err("Failed to rotate keys", "ROTATION_ERROR")
	}
	if conflict {
		return nil, common.Err("Public key is already registered to another node", "KEY_CONFLICT")
	}

	backendPublicKey, backendPrivateKey, err := secrets.GenerateNodeKeyPair()
	if err != nil {
		s.log.Error("rotateKeys error", "error", err)
		return nil, common.Err("Failed to rotate keys", "ROTATION_ERROR")
	}

	if !s.secrets.HasMasterSecret() {
		return nil, common.Err("Server not properly initialized", "SERVER_ERROR")
	}
	masterSecret, err := s.secrets.MasterSecret()
	if err != nil {
		return nil, common.Err("Server not properly initialized", "SERVER_ERROR")
	}
	encryptedPrivateKey, err := secrets.EncryptNodePrivateKey(backendPrivateKey, masterSecret, id)
	if err != nil {
		s.log.Error("rotateKeys error", "error", err)
		return nil, common.Err("Failed to rotate keys", "ROTATION_ERROR")
	}

	rotationDays := s.settings.GetNumber(ctx, "node.keyRotationDays", 90)
	now := time.Now()
	keyRotationDue := now.Add(time.Duration(rotationDays) * 24 * time.Hour)

	if err := s.q.RotateNodeSecurityKeys(ctx, db.RotateNodeSecurityKeysParams{
		NodeID:            id,
		PublicKey:         &newPublicKey,
		BackendPublicKey:  &backendPublicKey,
		BackendPrivateKey: &encryptedPrivateKey,
		KeyFingerprint:    &fingerprint,
		KeyCreatedAt:      &now,
		KeyRotationDue:    &keyRotationDue,
	}); err != nil {
		s.log.Error("rotateKeys error", "error", err)
		return nil, common.Err("Failed to rotate keys", "ROTATION_ERROR")
	}

	s.log.Info(fmt.Sprintf("Keys rotated for node: %s (%s)", node.Name, id))

	return map[string]any{
		"backendPublicKey": backendPublicKey,
		"keyRotationDue":   common.ISO(keyRotationDue),
		"nodeName":         node.Name,
	}, nil
}

// Revoke ports auth.revoke.
func (s *Service) Revoke(ctx context.Context, id string) (map[string]any, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("revoke error", "error", err)
		return nil, common.Err("Failed to revoke node", "REVOKE_ERROR")
	}

	if s.st != nil && s.st.Pool != nil {
		tx, err := s.st.Pool.Begin(ctx)
		if err != nil {
			s.log.Error("revoke error", "error", err)
			return nil, common.Err("Failed to revoke node", "REVOKE_ERROR")
		}
		defer func() { _ = tx.Rollback(ctx) }()
		qtx := s.q.WithTx(tx)

		if err := qtx.RevokeNodeSecurity(ctx, id); err != nil {
			s.log.Error("revoke error", "error", err)
			return nil, common.Err("Failed to revoke node", "REVOKE_ERROR")
		}
		if err := qtx.UpdateNodeStatus(ctx, db.UpdateNodeStatusParams{ID: id, Status: nil}); err != nil {
			s.log.Error("revoke error", "error", err)
			return nil, common.Err("Failed to revoke node", "REVOKE_ERROR")
		}
		if err := tx.Commit(ctx); err != nil {
			s.log.Error("revoke error", "error", err)
			return nil, common.Err("Failed to revoke node", "REVOKE_ERROR")
		}
	} else {
		if err := s.q.RevokeNodeSecurity(ctx, id); err != nil {
			s.log.Error("revoke error", "error", err)
			return nil, common.Err("Failed to revoke node", "REVOKE_ERROR")
		}
		if err := s.q.UpdateNodeStatus(ctx, db.UpdateNodeStatusParams{ID: id, Status: nil}); err != nil {
			s.log.Error("revoke error", "error", err)
			return nil, common.Err("Failed to revoke node", "REVOKE_ERROR")
		}
	}

	if s.manager != nil {
		s.manager.RevokeConnection(id, "Node revoked")
	}

	s.log.Info(fmt.Sprintf("Node revoked: %s (%s)", node.Name, id))
	return map[string]any{"nodeName": node.Name}, nil
}

// AuthStatus ports auth.getAuthStatus.
func (s *Service) AuthStatus(ctx context.Context, id string) (map[string]any, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("getAuthStatus error", "error", err)
		return nil, common.Err("Failed to fetch authentication status", "FETCH_ERROR")
	}

	var security *db.NodeSecurity
	if row, err := s.q.GetNodeSecurityByNodeID(ctx, id); err == nil {
		security = &row
	} else if !errors.Is(err, pgx.ErrNoRows) {
		s.log.Error("getAuthStatus error", "error", err)
		return nil, common.Err("Failed to fetch authentication status", "FETCH_ERROR")
	}

	now := time.Now()
	out := map[string]any{
		"nodeId":             node.ID,
		"nodeName":           node.Name,
		"isRegistered":       false,
		"keyFingerprint":     nil,
		"keyCreatedAt":       nil,
		"keyRotationDue":     nil,
		"keyRotationOverdue": false,
		"lastAuthAt":         nil,
		"authFailures":       0,
		"isLocked":           false,
		"lockedUntil":        nil,
		"hasPendingToken":    false,
		"tokenExpiresAt":     nil,
	}
	if security != nil {
		out["isRegistered"] = security.IsRegistered
		if security.KeyFingerprint != nil {
			out["keyFingerprint"] = *security.KeyFingerprint
		}
		out["keyCreatedAt"] = isoOrNil(security.KeyCreatedAt)
		out["keyRotationDue"] = isoOrNil(security.KeyRotationDue)
		out["keyRotationOverdue"] = security.KeyRotationDue != nil && security.KeyRotationDue.Before(now)
		out["lastAuthAt"] = isoOrNil(security.LastAuthAt)
		out["authFailures"] = security.AuthFailures
		out["isLocked"] = security.LockedUntil != nil && security.LockedUntil.After(now)
		out["lockedUntil"] = isoOrNil(security.LockedUntil)
		out["hasPendingToken"] = security.TokenExpiresAt != nil && security.TokenExpiresAt.After(now)
		out["tokenExpiresAt"] = isoOrNil(security.TokenExpiresAt)
	}
	return out, nil
}

// Migrate ports auth.migrate (re-register a node on a new machine).
func (s *Service) Migrate(ctx context.Context, id, backendURL string) (map[string]any, *common.ServiceError) {
	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		s.log.Error("migrate error", "error", err)
		return nil, common.Err("Failed to initiate machine migration", "MIGRATION_ERROR")
	}

	if s.manager.GetConnection(id) != nil {
		s.manager.RevokeConnection(id, "Machine migration initiated")
	}

	if !s.secrets.HasMasterSecret() {
		s.log.Error("Master secret not available - secrets not initialized")
		return nil, common.Err("Server not properly initialized", "SERVER_ERROR")
	}
	masterSecret, err := s.secrets.MasterSecret()
	if err != nil {
		return nil, common.Err("Server not properly initialized", "SERVER_ERROR")
	}

	newBackendPublicKey, newBackendPrivateKey, err := secrets.GenerateNodeKeyPair()
	if err != nil {
		s.log.Error("migrate error", "error", err)
		return nil, common.Err("Failed to initiate machine migration", "MIGRATION_ERROR")
	}
	encryptedPrivateKey, err := secrets.EncryptNodePrivateKey(newBackendPrivateKey, masterSecret, id)
	if err != nil {
		s.log.Error("migrate error", "error", err)
		return nil, common.Err("Failed to initiate machine migration", "MIGRATION_ERROR")
	}

	tokenExpiryHours := s.settings.GetNumber(ctx, "nodes.tokenExpiryHours", 24)
	expiresAt := time.Now().Add(time.Duration(tokenExpiryHours) * time.Hour)

	registrationToken, err := s.signRegistrationToken(node.ID, node.Name, time.Duration(tokenExpiryHours)*time.Hour)
	if err != nil {
		s.log.Error("migrate error", "error", err)
		return nil, common.Err("Failed to initiate machine migration", "MIGRATION_ERROR")
	}
	tokenHash := hashToken(registrationToken)

	if err := s.q.MigrateNodeSecurity(ctx, db.MigrateNodeSecurityParams{
		NodeID:            id,
		BackendPublicKey:  &newBackendPublicKey,
		BackendPrivateKey: &encryptedPrivateKey,
		RegistrationToken: &tokenHash,
		TokenExpiresAt:    &expiresAt,
	}); err != nil {
		s.log.Error("migrate error", "error", err)
		return nil, common.Err("Failed to initiate machine migration", "MIGRATION_ERROR")
	}

	s.log.Info(fmt.Sprintf("Machine migration initiated for node %s", node.Name), "source", "api", "nodeId", node.ID)

	return map[string]any{
		"token":        registrationToken,
		"expiresAt":    common.ISO(expiresAt),
		"nodeName":     node.Name,
		"instructions": fmt.Sprintf("aelion-daemon register --token %q --panel-url %q", registrationToken, backendURL),
	}, nil
}
