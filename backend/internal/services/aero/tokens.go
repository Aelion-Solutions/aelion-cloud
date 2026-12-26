// tokens.go ports backend/services/aero/tokens.ts: server-scoped Aelion
// Aero tokens (panel Bearer + localhost control), encrypted at rest with the
// panel master secret via internal/secrets' enc:v1 recoverable-secret format.
package aero

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// DefaultAeroControlPort ports DEFAULT_CONTROL_PORT.
const DefaultAeroControlPort = 25580

// SoftwareSupportsAero ports softwareSupportsAero.
func SoftwareSupportsAero(software db.ServerSoftware) bool {
	switch software {
	case db.ServerSoftwarePAPER, db.ServerSoftwareSPIGOT, db.ServerSoftwareVELOCITY, db.ServerSoftwareBUNGEECORD:
		return true
	default:
		return false
	}
}

// AeroControlEnabledForSoftware ports aeroControlEnabledForSoftware
// (localhost control is used for proxy backend hot-apply + graceful stop).
func AeroControlEnabledForSoftware(software db.ServerSoftware) bool {
	return SoftwareSupportsAero(software)
}

// HashAeroToken ports hashAeroToken.
func HashAeroToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func randomBase64URL(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// GeneratedPanelToken ports generateAeroPanelToken's return shape.
type GeneratedPanelToken struct {
	Token  string
	Prefix string
	Hash   string
}

// GenerateAeroPanelToken ports generateAeroPanelToken.
func GenerateAeroPanelToken() GeneratedPanelToken {
	prefix := "aero_" + randomHex(4)
	secret := randomBase64URL(24)
	token := prefix + "_" + secret
	return GeneratedPanelToken{Token: token, Prefix: prefix, Hash: HashAeroToken(token)}
}

// GenerateAeroControlToken ports generateAeroControlToken.
func GenerateAeroControlToken() string {
	return "act_" + randomBase64URL(24)
}

// ResolveAeroControlPortFallback ports resolveAeroControlPortFallback.
func (s *Service) ResolveAeroControlPortFallback(ctx context.Context) int32 {
	port := s.settings.GetNumber(ctx, "aero.controlPort", DefaultAeroControlPort)
	if port > 0 && port < 65536 {
		return int32(port)
	}
	return DefaultAeroControlPort
}

// TokenBundle ports AeroTokenBundle.
type TokenBundle struct {
	AeroEnabled      bool
	AeroTokenHash    string
	AeroTokenPrefix  string
	AeroPanelToken   string
	AeroControlToken string
	AeroControlPort  int32
}

func hasCompleteAeroTokens(row db.Server) bool {
	return row.AeroEnabled && row.AeroTokenHash != nil && row.AeroPanelToken != nil && row.AeroControlToken != nil
}

// sealAeroSecret ports sealAeroSecret: plaintext fallback + warning when the
// master secret is unavailable, matching TS exactly.
func (s *Service) sealAeroSecret(plaintext, serverID, kind string) string {
	if !s.secrets.HasMasterSecret() {
		s.log.Warn("Master secret unavailable; storing Aero token without at-rest encryption", "serverId", serverID, "kind", kind)
		return plaintext
	}
	master, err := s.secrets.MasterSecret()
	if err != nil {
		s.log.Warn("Master secret unavailable; storing Aero token without at-rest encryption", "serverId", serverID, "kind", kind)
		return plaintext
	}
	sealed, err := secrets.EncryptRecoverableSecret(plaintext, master, fmt.Sprintf("aero-%s-%s", kind, serverID))
	if err != nil {
		s.log.Warn("Failed to encrypt Aero token; storing without at-rest encryption", "serverId", serverID, "kind", kind, "error", err)
		return plaintext
	}
	return sealed
}

// openAeroSecret ports openAeroSecret.
func (s *Service) openAeroSecret(value, serverID, kind string) (string, error) {
	if !secrets.IsRecoverableSecretCiphertext(value) {
		return value, nil
	}
	if !s.secrets.HasMasterSecret() {
		return "", errors.New("master secret required to decrypt Aero tokens")
	}
	master, err := s.secrets.MasterSecret()
	if err != nil {
		return "", errors.New("master secret required to decrypt Aero tokens")
	}
	return secrets.DecryptRecoverableSecret(value, master, fmt.Sprintf("aero-%s-%s", kind, serverID))
}

func (s *Service) toTokenBundle(row db.Server) (TokenBundle, *common.ServiceError) {
	panelToken, err := s.openAeroSecret(*row.AeroPanelToken, row.ID, "panel")
	if err != nil {
		return TokenBundle{}, common.Err("Failed to ensure Aero tokens", "AERO_TOKEN_ERROR")
	}
	controlToken, err := s.openAeroSecret(*row.AeroControlToken, row.ID, "control")
	if err != nil {
		return TokenBundle{}, common.Err("Failed to ensure Aero tokens", "AERO_TOKEN_ERROR")
	}
	controlPort := row.AeroControlPort
	if controlPort == 0 {
		controlPort = DefaultAeroControlPort
	}
	return TokenBundle{
		AeroEnabled:      true,
		AeroTokenHash:    *row.AeroTokenHash,
		AeroTokenPrefix:  derefOr(row.AeroTokenPrefix, ""),
		AeroPanelToken:   panelToken,
		AeroControlToken: controlToken,
		AeroControlPort:  controlPort,
	}, nil
}

func derefOr(s *string, fallback string) string {
	if s == nil {
		return fallback
	}
	return *s
}

// maybeReencryptLegacyTokens ports maybeReencryptLegacyTokens.
func (s *Service) maybeReencryptLegacyTokens(ctx context.Context, row db.Server) db.Server {
	if !s.secrets.HasMasterSecret() {
		return row
	}
	panelNeeds := row.AeroPanelToken != nil && !secrets.IsRecoverableSecretCiphertext(*row.AeroPanelToken)
	controlNeeds := row.AeroControlToken != nil && !secrets.IsRecoverableSecretCiphertext(*row.AeroControlToken)
	if !panelNeeds && !controlNeeds {
		return row
	}

	if panelNeeds {
		sealed := s.sealAeroSecret(*row.AeroPanelToken, row.ID, "panel")
		if err := s.q.SetServerAeroPanelToken(ctx, db.SetServerAeroPanelTokenParams{ID: row.ID, AeroPanelToken: &sealed}); err != nil {
			s.log.Error("Failed to migrate Aero panel token", "serverId", row.ID, "error", err)
			return row
		}
		row.AeroPanelToken = &sealed
	}
	if controlNeeds {
		sealed := s.sealAeroSecret(*row.AeroControlToken, row.ID, "control")
		if err := s.q.SetServerAeroControlToken(ctx, db.SetServerAeroControlTokenParams{ID: row.ID, AeroControlToken: &sealed}); err != nil {
			s.log.Error("Failed to migrate Aero control token", "serverId", row.ID, "error", err)
			return row
		}
		row.AeroControlToken = &sealed
	}
	s.log.Info("Migrated plaintext Aero tokens to encrypted at-rest storage", "serverId", row.ID)
	return row
}

// EnsureServerAeroTokens ports ensureServerAeroTokens: create (or return
// existing) Aero tokens for a server whose software supports the plugin.
// Returns (nil, nil) when the software does not support Aero.
func (s *Service) EnsureServerAeroTokens(ctx context.Context, serverID string) (*TokenBundle, *common.ServiceError) {
	server, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err("Failed to ensure Aero tokens", "AERO_TOKEN_ERROR")
	}
	if !SoftwareSupportsAero(server.Software) {
		return nil, nil
	}

	if hasCompleteAeroTokens(server) {
		migrated := s.maybeReencryptLegacyTokens(ctx, server)
		if AeroControlEnabledForSoftware(migrated.Software) {
			port, svcErr := s.EnsureAeroControlPortAllocation(ctx, migrated.ID, migrated.NodeID)
			if svcErr != nil {
				return nil, svcErr
			}
			migrated.AeroControlPort = port
		}
		bundle, svcErr := s.toTokenBundle(migrated)
		if svcErr != nil {
			return nil, svcErr
		}
		return &bundle, nil
	}

	panel := GenerateAeroPanelToken()
	control := GenerateAeroControlToken()
	controlPort := s.ResolveAeroControlPortFallback(ctx)
	if AeroControlEnabledForSoftware(server.Software) {
		// Mint tokens first so the row exists, then allocate a unique control port.
		controlPort = DefaultAeroControlPort
	}

	sealedPanel := s.sealAeroSecret(panel.Token, serverID, "panel")
	sealedControl := s.sealAeroSecret(control, serverID, "control")

	if _, err := s.q.ClaimServerAeroTokens(ctx, db.ClaimServerAeroTokensParams{
		ID:               serverID,
		AeroTokenHash:    &panel.Hash,
		AeroTokenPrefix:  &panel.Prefix,
		AeroPanelToken:   &sealedPanel,
		AeroControlToken: &sealedControl,
		AeroControlPort:  controlPort,
	}); err != nil {
		s.log.Error("ensureServerAeroTokens error", "error", err)
		return nil, common.Err("Failed to ensure Aero tokens", "AERO_TOKEN_ERROR")
	}

	current, err := s.q.GetServerByID(ctx, serverID)
	if err != nil || !hasCompleteAeroTokens(current) {
		return nil, common.Err("Failed to ensure Aero tokens", "AERO_TOKEN_ERROR")
	}

	if AeroControlEnabledForSoftware(current.Software) {
		port, svcErr := s.EnsureAeroControlPortAllocation(ctx, current.ID, current.NodeID)
		if svcErr != nil {
			return nil, svcErr
		}
		current.AeroControlPort = port
	}

	bundle, svcErr := s.toTokenBundle(current)
	if svcErr != nil {
		return nil, svcErr
	}
	s.log.Info("Generated Aelion Aero tokens for server", "serverId", serverID)
	return &bundle, nil
}

// RotateServerAeroTokens ports rotateServerAeroTokens.
func (s *Service) RotateServerAeroTokens(ctx context.Context, serverID string) (*TokenBundle, *common.ServiceError) {
	server, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err("Failed to rotate Aero tokens", "AERO_TOKEN_ROTATE_ERROR")
	}
	if !SoftwareSupportsAero(server.Software) {
		return nil, nil
	}

	panel := GenerateAeroPanelToken()
	control := GenerateAeroControlToken()
	sealedPanel := s.sealAeroSecret(panel.Token, serverID, "panel")
	sealedControl := s.sealAeroSecret(control, serverID, "control")

	if err := s.q.SetServerAeroTokens(ctx, db.SetServerAeroTokensParams{
		ID:               serverID,
		AeroTokenHash:    &panel.Hash,
		AeroTokenPrefix:  &panel.Prefix,
		AeroPanelToken:   &sealedPanel,
		AeroControlToken: &sealedControl,
	}); err != nil {
		s.log.Error("rotateServerAeroTokens error", "error", err)
		return nil, common.Err("Failed to rotate Aero tokens", "AERO_TOKEN_ROTATE_ERROR")
	}

	s.log.Info("Rotated Aelion Aero tokens for server", "serverId", serverID)
	s.InvalidateAllFleetCache()
	return s.EnsureServerAeroTokens(ctx, serverID)
}

// FindServerByAeroToken ports findServerByAeroToken.
type AeroTokenServerRef struct {
	ID       string
	Name     string
	Software string
	Status   string
}

func (s *Service) FindServerByAeroToken(ctx context.Context, token string) (*AeroTokenServerRef, error) {
	hash := HashAeroToken(token)
	now := time.Now()
	if s.cache != nil {
		s.cache.mu.RLock()
		ttl := s.cache.tokenTTL
		entry, ok := s.cache.tokenByHash[hash]
		s.cache.mu.RUnlock()
		if ok && ttl > 0 && now.Before(entry.expiresAt) {
			ref := entry.ref
			return &ref, nil
		}
	}

	row, err := s.q.FindServerByAeroTokenHash(ctx, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ref := AeroTokenServerRef{ID: row.ID, Name: row.Name, Software: string(row.Software), Status: string(row.Status)}
	if s.cache != nil {
		s.cache.mu.Lock()
		if s.cache.tokenTTL > 0 {
			s.cache.tokenByHash[hash] = cachedTokenEntry{
				ref:       ref,
				expiresAt: now.Add(s.cache.tokenTTL),
			}
		}
		s.cache.mu.Unlock()
	}
	return &ref, nil
}

// EnsureAeroControlPortAllocation ports ensureAeroControlPortAllocation:
// allocate (or return existing) hidden AERO_CONTROL port and sync
// Server.aeroControlPort.
func (s *Service) EnsureAeroControlPortAllocation(ctx context.Context, serverID, nodeID string) (int32, *common.ServiceError) {
	const maxAttempts = 5
	for attempt := 0; attempt < maxAttempts; attempt++ {
		existing, err := s.q.FindAeroControlPortAllocation(ctx, serverID)
		if err == nil {
			if setErr := s.q.SetServerAeroControlPort(ctx, db.SetServerAeroControlPortParams{ID: serverID, AeroControlPort: existing.Port}); setErr != nil {
				return 0, common.Err(setErr.Error(), "PORT_ALLOC_ERROR")
			}
			return existing.Port, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return 0, common.Err(err.Error(), "PORT_ALLOC_ERROR")
		}

		port, allocErr := s.findAvailablePort(ctx, nodeID)
		if allocErr != nil {
			return 0, common.Err(allocErr.Error(), "PORT_ALLOC_ERROR")
		}

		if _, err := s.q.CreateAeroControlPortAllocation(ctx, db.CreateAeroControlPortAllocationParams{
			ID:       newID(),
			ServerID: serverID,
			NodeID:   nodeID,
			Port:     port,
		}); err != nil {
			if isUniqueViolation(err) {
				// Another caller won the race (same server, or same node port) - retry.
				continue
			}
			return 0, common.Err(err.Error(), "PORT_ALLOC_ERROR")
		}

		if err := s.q.SetServerAeroControlPort(ctx, db.SetServerAeroControlPortParams{ID: serverID, AeroControlPort: port}); err != nil {
			return 0, common.Err(err.Error(), "PORT_ALLOC_ERROR")
		}
		return port, nil
	}
	return 0, common.Err("Failed to allocate Aero control port after retries", "PORT_ALLOC_ERROR")
}
