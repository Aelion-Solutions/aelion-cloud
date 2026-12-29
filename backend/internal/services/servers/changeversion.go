// changeversion.go ports backend/services/servers/change-version.ts and
// change-version-helpers.ts: stop the server if it is live, replace the JAR
// on the daemon, persist the new version/customJarUrl, and optionally start
// it again.
//
// Scope note (phase 3b): the live software-version catalog fetch
// (routes/software-versions.ts, which hits fill.papermc.io etc.) is out of
// scope. VersionCatalog is a seam that reports "unavailable" so
// validateTargetVersion always falls back to the same soft heuristic checks
// TS uses when the real catalog fetch fails (obviously-bogus versions only).
package servers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/netutil"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// Timing constants port STOP_WAIT_MS / STOP_POLL_MS / REPLACE_TIMEOUT_MS.
const (
	StopWaitTimeout    = 12 * time.Second
	StopPollInterval   = 500 * time.Millisecond
	ReplaceJarTimeout  = 180 * time.Second
	ChangeVersionStart = 15 * time.Second
)

var versionShapeRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._+\-]{0,63}$`)

// VersionCatalog resolves the known-good version list for a software family
// (ports listSoftwareVersions). Returning an error signals "catalog
// unavailable" (network/upstream failure), which triggers the same soft
// fallback checks as TS; a nil slice with no error means the software key is
// recognized but has no enumerable catalog (e.g. "custom").
type VersionCatalog interface {
	Versions(ctx context.Context, softwareJSON string) ([]string, error)
}

// NopVersionCatalog always reports the catalog as unavailable.
type NopVersionCatalog struct{}

func (NopVersionCatalog) Versions(context.Context, string) ([]string, error) {
	return nil, errors.New("version catalog unavailable")
}

// ChangeVersionInput mirrors ChangeServerVersionInput.
type ChangeVersionInput struct {
	Version      *string
	CustomJarURL *string
	StartAfter   bool
}

// ChangeVersionService implements changeServerVersion.
type ChangeVersionService struct {
	q       *db.Queries
	nodes   *nodes.Manager
	catalog VersionCatalog
	aero    AeroInjector
	mods    ModuleSyncer
	pub     events.Publisher
	log     *slog.Logger
}

// SetModuleSyncer wires the module list check before the start after a version change.
func (s *ChangeVersionService) SetModuleSyncer(m ModuleSyncer) { s.mods = m }

func NewChangeVersionService(q *db.Queries, nodeManager *nodes.Manager, catalog VersionCatalog, pub events.Publisher) *ChangeVersionService {
	if catalog == nil {
		catalog = NopVersionCatalog{}
	}
	if pub == nil {
		pub = events.NopPublisher{}
	}
	return &ChangeVersionService{
		q:       q,
		nodes:   nodeManager,
		catalog: catalog,
		aero:    NopAeroInjector{},
		pub:     pub,
		log:     applog.With("server"),
	}
}

// SetAero configures the Aero runtime config injector invoked before starting
// a server after version replacement.
func (s *ChangeVersionService) SetAero(aero AeroInjector) {
	if aero == nil {
		aero = NopAeroInjector{}
	}
	s.aero = aero
}

// validateTargetVersion ports validateTargetVersion.
func (s *ChangeVersionService) validateTargetVersion(ctx context.Context, software types.ServerSoftware, version string) *common.ServiceError {
	if !versionShapeRe.MatchString(version) {
		return common.Err("Invalid version format", "INVALID_VERSION")
	}

	softwareKey := mappers.ServerSoftwareToJSON(software)
	catalog, err := s.catalog.Versions(ctx, softwareKey)
	if err != nil {
		s.log.Warn("Software version catalog unavailable; applying soft version checks", "software", softwareKey, "version", version, "error", err)
		lower := strings.ToLower(version)
		if strings.Contains(lower, "does-not-exist") || strings.HasPrefix(version, "0.0.0") {
			return common.Err(fmt.Sprintf("Unknown version for %s: %s", softwareKey, version), "INVALID_VERSION")
		}
		return nil
	}
	if len(catalog) > 0 {
		found := false
		for _, v := range catalog {
			if v == version {
				found = true
				break
			}
		}
		if !found {
			return common.Err(fmt.Sprintf("Unknown version for %s: %s", softwareKey, version), "INVALID_VERSION")
		}
	}
	return nil
}

// validateVersionChangeRequest ports validateVersionChangeRequest. The
// INVALID_SOFTWARE case from TS (serverSoftwareFromDb throwing on an
// unrecognized DB value) is unreachable here since mappers.ServerSoftwareFromDb
// falls back to PAPER rather than throwing, and the DB CHECK constraint
// already restricts the column to known values.
func (s *ChangeVersionService) validateVersionChangeRequest(ctx context.Context, server db.Server, software types.ServerSoftware, version string, customJarURL *string) *common.ServiceError {
	if server.ManagementType == db.ServerManagementTypeGROUP {
		return common.Err("Version changes for group-managed servers must go through group / template rollout", "GROUP_MANAGED_SERVER")
	}

	if customJarURL != nil {
		if err := netutil.ValidatePublicHTTPURL(*customJarURL); err != nil {
			return common.Err("customJarUrl must not target private or local network addresses", "VALIDATION_ERROR")
		}
	}

	if software == types.ServerSoftware_SERVER_SOFTWARE_CUSTOM {
		if customJarURL == nil && server.CustomJarUrl == nil {
			return common.Err("customJarUrl is required when software is custom", "VALIDATION_ERROR")
		}
		return nil
	}

	if version == "" {
		return common.Err("version is required", "VALIDATION_ERROR")
	}
	if svcErr := s.validateTargetVersion(ctx, software, version); svcErr != nil {
		return svcErr
	}
	if version == server.Version && customJarURL == nil {
		return common.Err("Server is already on this version", "NO_CHANGE")
	}
	return nil
}

func resolveTargetVersion(software types.ServerSoftware, version, currentVersion string) string {
	if software == types.ServerSoftware_SERVER_SOFTWARE_CUSTOM {
		if version != "" {
			return version
		}
		if currentVersion != "" {
			return currentVersion
		}
		return "custom"
	}
	return version
}

// isActiveLiveStatus ports isActiveLiveStatus.
func isActiveLiveStatus(status types.ServerStatus) bool {
	switch status {
	case types.ServerStatus_SERVER_STATUS_RUNNING, types.ServerStatus_SERVER_STATUS_STARTING,
		types.ServerStatus_SERVER_STATUS_RESTARTING, types.ServerStatus_SERVER_STATUS_STOPPING:
		return true
	default:
		return false
	}
}

// isInactiveLiveStatus ports isInactiveLiveStatus.
func isInactiveLiveStatus(status types.ServerStatus) bool {
	switch status {
	case types.ServerStatus_SERVER_STATUS_STOPPED, types.ServerStatus_SERVER_STATUS_CRASHED, types.ServerStatus_SERVER_STATUS_ERROR:
		return true
	default:
		return false
	}
}

// waitUntilInactive ports waitUntilInactive.
func (s *ChangeVersionService) waitUntilInactive(ctx context.Context, serverID string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		server, err := s.q.GetServerByID(ctx, serverID)
		if err != nil || isInactiveLiveStatus(ComputeLiveStatus(server, s.nodes)) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(StopPollInterval):
		}
	}
	server, err := s.q.GetServerByID(ctx, serverID)
	return err != nil || isInactiveLiveStatus(ComputeLiveStatus(server, s.nodes))
}

// stopServerForVersionChange ports stopServerForVersionChange.
func (s *ChangeVersionService) stopServerForVersionChange(ctx context.Context, server db.Server) *common.ServiceError {
	if err := s.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: server.ID, Status: db.ServerStatusSTOPPING}); err != nil {
		return common.Err(err.Error(), "CHANGE_VERSION_ERROR")
	}
	s.nodes.RemoveServerFromHeartbeat(server.NodeID, server.ID)

	result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.StopServer(server.ID), 15*time.Second, true)
	if result == nil {
		return common.Err("Node is unavailable to stop the server", "NODE_OFFLINE")
	}
	if !result.Success {
		msg := result.Error
		if msg == "" {
			msg = "Failed to stop server"
		}
		return common.Err(msg, "STOP_FAILED")
	}

	if !s.waitUntilInactive(ctx, server.ID, StopWaitTimeout) {
		return common.Err("Server did not stop in time; stop it manually and retry", "STOP_TIMEOUT")
	}
	return nil
}

// replaceJarOnNode ports replaceJarOnNode.
func (s *ChangeVersionService) replaceJarOnNode(ctx context.Context, server db.Server, targetVersion string, customJarURL *string) *common.ServiceError {
	jarURL := customJarURL
	if jarURL == nil {
		jarURL = server.CustomJarUrl
	}

	result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.ReplaceServerJar(&types.ReplaceServerJarRequest{
		ServerId:     server.ID,
		Software:     mappers.ServerSoftwareFromDb(string(server.Software)),
		Version:      targetVersion,
		CustomJarUrl: jarURL,
	}), ReplaceJarTimeout, true)
	if result == nil {
		return common.Err("Node is unavailable for version change", "NODE_OFFLINE")
	}
	if !result.Success {
		msg := result.Error
		if msg == "" {
			msg = "Failed to replace server JAR"
		}
		return common.Err(msg, "REPLACE_FAILED")
	}
	return nil
}

// updateServerVersionRecord ports updateServerVersionRecord.
func (s *ChangeVersionService) updateServerVersionRecord(ctx context.Context, server db.Server, software types.ServerSoftware, targetVersion string, customJarURL *string) (Response, *common.ServiceError) {
	var jarParam *string
	if software == types.ServerSoftware_SERVER_SOFTWARE_CUSTOM && customJarURL != nil {
		jarParam = customJarURL
	}

	updated, err := s.q.UpdateServerVersionRecord(ctx, db.UpdateServerVersionRecordParams{
		ID:           server.ID,
		Version:      targetVersion,
		CustomJarUrl: jarParam,
	})
	if err != nil {
		return Response{}, common.Err(err.Error(), "CHANGE_VERSION_ERROR")
	}

	mapped := ToResponse(updated, nil, RuntimeFor(BuildRuntimeMap(s.nodes), updated.NodeID))
	s.pub.PublishServerUpdated(updated.ID)
	return mapped, nil
}

// buildVersionChangeStartConfig preserves the server's persisted JavaPath,
// Environment, JVM/server args, and crash-restart settings via BuildStartConfig.
func buildVersionChangeStartConfig(server db.Server) *types.ServerStartConfig {
	return BuildStartConfig(server)
}

func (s *ChangeVersionService) revertStartStatus(ctx context.Context, serverID string, prevStatus db.ServerStatus) {
	if prevStatus == "" || prevStatus == db.ServerStatusSTARTING {
		prevStatus = db.ServerStatusSTOPPED
	}
	revertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = s.q.UpdateServerStatusOnly(revertCtx, db.UpdateServerStatusOnlyParams{ID: serverID, Status: prevStatus})
}

// startServerAfterVersionChange ports startServerAfterVersionChange.
func (s *ChangeVersionService) startServerAfterVersionChange(ctx context.Context, server db.Server) (Response, *common.ServiceError) {
	if err := s.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: server.ID, Status: db.ServerStatusSTARTING}); err != nil {
		return Response{}, common.Err(err.Error(), "CHANGE_VERSION_ERROR")
	}

	if s.aero != nil {
		if err := s.aero.EnsureRuntimeConfig(ctx, server.ID); err != nil {
			s.log.Warn("Aero runtime config inject after version change failed",
				"source", "server", "serverId", server.ID, "error", err)
		}
	}
	syncModulesBeforeStart(ctx, s.mods, s.log, server.ID)

	result := s.nodes.RequestNodeControl(ctx, server.NodeID, controls.StartServerFromConfig(buildVersionChangeStartConfig(server)), ChangeVersionStart, true)
	if result == nil {
		s.revertStartStatus(ctx, server.ID, server.Status)
		s.log.Warn("Version changed but node unavailable to start", "source", "server", "serverId", server.ID)
		return Response{}, common.Err("JAR replaced and version updated, but node is unavailable to start", "START_NODE_OFFLINE")
	}
	if !result.Success {
		s.revertStartStatus(ctx, server.ID, server.Status)
		s.log.Warn("Version changed but start failed", "source", "server", "serverId", server.ID, "error", result.Error)
		msg := result.Error
		if msg == "" {
			msg = "JAR replaced and version updated, but start failed"
		}
		return Response{}, common.Err(msg, "START_FAILED")
	}

	afterStart, err := s.q.GetServerByID(ctx, server.ID)
	if err != nil {
		return Response{}, common.Err("Server not found after start", "NOT_FOUND")
	}
	return ToResponse(afterStart, nil, RuntimeFor(BuildRuntimeMap(s.nodes), afterStart.NodeID)), nil
}

// performVersionChange ports performVersionChange.
func (s *ChangeVersionService) performVersionChange(ctx context.Context, server db.Server, software types.ServerSoftware, version string, customJarURL *string, startAfter bool) (Response, *common.ServiceError) {
	if isActiveLiveStatus(ComputeLiveStatus(server, s.nodes)) {
		if svcErr := s.stopServerForVersionChange(ctx, server); svcErr != nil {
			return Response{}, svcErr
		}
	}

	targetVersion := resolveTargetVersion(software, version, server.Version)
	if svcErr := s.replaceJarOnNode(ctx, server, targetVersion, customJarURL); svcErr != nil {
		return Response{}, svcErr
	}

	mapped, svcErr := s.updateServerVersionRecord(ctx, server, software, targetVersion, customJarURL)
	if svcErr != nil {
		return Response{}, svcErr
	}
	if !startAfter {
		return mapped, nil
	}

	return s.startServerAfterVersionChange(ctx, server)
}

// ChangeServerVersion ports changeServerVersion.
func (s *ChangeVersionService) ChangeServerVersion(ctx context.Context, serverID string, in ChangeVersionInput) (Response, *common.ServiceError) {
	version := ""
	if in.Version != nil {
		version = strings.TrimSpace(*in.Version)
	}
	var customJarURL *string
	if in.CustomJarURL != nil {
		if trimmed := strings.TrimSpace(*in.CustomJarURL); trimmed != "" {
			customJarURL = &trimmed
		}
	}

	server, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Response{}, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return Response{}, common.Err(err.Error(), "CHANGE_VERSION_ERROR")
	}

	software := mappers.ServerSoftwareFromDb(string(server.Software))

	if svcErr := s.validateVersionChangeRequest(ctx, server, software, version, customJarURL); svcErr != nil {
		return Response{}, svcErr
	}

	// Hold the shared per-server operation lock across the whole change so a
	// concurrent lifecycle action (e.g. a user Stop) runs after it completes and
	// wins, instead of interleaving with the stop/replace/start steps and being
	// overridden by the post-change start.
	var resp Response
	var svcErr *common.ServiceError
	serverOps.with(serverID, func() {
		resp, svcErr = s.performVersionChange(ctx, server, software, version, customJarURL, in.StartAfter)
	})
	return resp, svcErr
}
