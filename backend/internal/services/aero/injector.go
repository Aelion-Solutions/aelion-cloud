// injector.go implements servers.AeroInjector against BuildAeroPluginConfig
// / BuildAeroProvisionEnv / InjectAeroConfigOnDaemon, filling the phase-3b
// no-op seam (backend/services/servers/operations.ts's provision-env
// merge + backend/services/servers/routes/actions.ts's pre-start
// ensure).
package aero

import "context"

// ProvisionEnvironment ports the "Merge Aero provision keys" block of
// createServer: returns AELION_AERO_* env entries to merge into the
// provision payload, or nil if the software/server does not support Aero or
// injection is unavailable (errors are logged and swallowed, matching TS's
// `if (aeroCfg.success && aeroCfg.data)` guard).
func (s *Service) ProvisionEnvironment(ctx context.Context, serverID string) map[string]string {
	cfg, svcErr := s.BuildAeroPluginConfig(ctx, serverID)
	if svcErr != nil {
		s.log.Warn("Failed to build Aero provision environment", "serverId", serverID, "error", svcErr.Message)
		return nil
	}
	if cfg == nil {
		return nil
	}
	return BuildAeroProvisionEnv(*cfg)
}

// EnsureRuntimeConfig ports the injectAeroConfigOnDaemon best-effort call
// made right before a start/restart action. Plugin JAR install
// (injectInstallablePluginJarsOnDaemon) is phase-6 scope (plugins service)
// and is not included here.
func (s *Service) EnsureRuntimeConfig(ctx context.Context, serverID string) error {
	_, svcErr := s.InjectAeroConfigOnDaemon(ctx, serverID)
	if svcErr != nil {
		return svcErr
	}
	return nil
}
