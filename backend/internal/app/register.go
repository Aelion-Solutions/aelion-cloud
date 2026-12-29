// Package app wires the panel HTTP routes, panel RPC mount and daemon RPC mux.
package app

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/appdir"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/middleware/ratelimit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/routes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/loops"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/mcp"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonauth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonservice"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/panelrelay"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/panelservice"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/backups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/clienthealth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/email"
	filessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	groupssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/health"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
	metricssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/metrics"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	notifsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	schedsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/schedules"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/setuptoken"
	sftpsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/sftp"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/softwareversions"
	tagssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/tags"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/users"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services/cloudv2connect"

	"connectrpc.com/connect"
)

// maxRPCReadBytes bounds ConnectRPC request payload buffering pre-auth (CLD-P0-02).
const maxRPCReadBytes = 4 << 20

// Options tunes filesystem paths and startup sequencing during module registration.
type Options struct {
	DataDir              string
	InstallPath          string
	DeferBackgroundLoops bool
}

// Modules holds handles returned from RegisterModules for tests and shutdown.
type Modules struct {
	RouteDeps            *routes.Deps
	DaemonMux            http.Handler
	NodeManager          *nodes.Manager
	Registry             sessionregistry.Registry
	Dispatcher           *jobs.Dispatcher
	Audit                *audit.Logger
	Notifications        *notifsvc.Service
	Leader               *ha.Manager
	Relay                *panelrelay.Relay
	StopJobs             func(context.Context) error
	StartBackgroundLoops func(context.Context)
}

// RegisterModules wires route modules and the panel+daemon RPC mount into deps.
func RegisterModules(ctx context.Context, opts Options, deps *httpapi.Deps, st *store.Store, rdb *redis.Client, bus *eventbus.Bus, publisher *eventbus.Publisher) (*Modules, error) {
	cfg := deps.Config
	logger := applog.With("startup")

	auditLog := audit.New(st)
	rolesSvc := roles.NewService(st)
	settingsSvc := settings.NewService(st, cfg)
	cipher, err := auth.NewTOTPCipher(cfg.Server.Env)
	if err != nil {
		return nil, fmt.Errorf("totp cipher: %w", err)
	}
	usersSvc := users.NewService(st, rdb, cfg, rolesSvc, settingsSvc, cipher)
	authMW := auth.NewMiddleware(cfg, st, rolesSvc, auditLog)
	cookies := auth.Cookies{Env: cfg.Server.Env}
	csrf := auth.CSRF{Secret: cfg.JWT.Secret, Cookies: cookies}
	limiter := ratelimit.NewWithOptions(rdb, ratelimit.Options{
		TrustProxy:     cfg.Server.TrustProxy,
		TrustedProxies: cfg.Server.TrustedProxies,
		APIWindowMS:    cfg.RateLimit.WindowMs,
		APIMaxRequests: cfg.RateLimit.MaxRequests,
	})

	dataDir := opts.DataDir
	installPath := opts.InstallPath
	if dataDir == "" {
		dataDir = appdir.DataDir()
	}
	if installPath == "" {
		installPath = appdir.InstallPath()
	}
	secretsMgr := secrets.NewManager()
	if secrets.FileExists(dataDir) {
		result := secrets.Unlock(dataDir, installPath, "")
		switch {
		case result.Success:
			secretsMgr.SetMasterSecret(result.MasterSecret)
			logger.Info("Secrets unlocked successfully")
			if result.RequiresMigration {
				logger.Warn("Secrets file needs migration (HWID changed). Use recovery key to migrate.")
			}
		case result.RequiresMigration:
			logger.Warn("Secrets file needs migration (HWID changed). Use recovery key to migrate.")
		default:
			return nil, fmt.Errorf("unlock secrets: %s", result.Error)
		}
	} else {
		logger.Info("No secrets file found - will be generated on first admin login")
	}

	registry := sessionregistry.New()
	hbCache := heartbeats.NewCache()
	nodeManager := nodes.NewManager(registry, st.Queries, events.Nop{}, 0)
	nodeManager.SetPool(st.Pool)
	publisher.SetNodeManager(nodeManager)

	consoleSvc := console.New(st.Queries)
	orphanSuppressor := servers.NewOrphanSuppressor(rdb)
	statsCache := servers.NewStatsCache()

	aeroSvc := aero.NewService(st.Queries, nodeManager, settingsSvc, secretsMgr, statsCache, rdb)

	desiredSync := servers.NewDesiredSync(st.Queries, nodeManager, aeroSvc, publisher)

	proxyModeSvc := servers.NewProxyModeService(st.Queries, nodeManager, publisher)
	topologySvc := topology.NewService(st.Queries, nodeManager, proxyModeSvc)
	eventsImpl := servers.NewEvents(st.Queries, nodeManager, statsCache, orphanSuppressor, consoleSvc, desiredSync, topologySvc, aeroSvc, aeroSvc, publisher)
	eventsImpl.SetProxyModeEnsurer(proxyModeSvc)
	eventsImpl.SetFleetCacheInvalidator(aeroSvc.InvalidateAllFleetCache)
	nodeManager.SetEvents(eventsImpl)

	offsiteUploader := &servers.S3OffsiteUploader{Log: applog.With("backups")}
	offsiteUploader.SetSecrets(secretsMgr)

	nodesSvc := nodes.NewService(st, nodeManager, settingsSvc, secretsMgr, cfg, eventsImpl, auditLog)

	sftpSvc := sftpsvc.New(st, nodesSvc, hbCache)
	eventsImpl.SetSftpSyncer(sftpSvc)

	provisioner := servers.NewDaemonProvisioner(st.Queries, nodeManager, aeroSvc, proxyModeSvc)
	serversSvc := servers.NewService(st, nodeManager, settingsSvc, provisioner, aeroSvc, publisher)
	serversSvc.SetTopologySyncer(topologySvc)
	serversAccess := servers.NewAccessService(st, rolesSvc)
	sftpSvc.SetAccess(serversAccess)
	resyncSftp := func(ctx context.Context, nodeID string) { sftpSvc.SyncNode(ctx, nodeID) }
	serversAccess.SetSftpResync(resyncSftp)

	provisioningRecovery := servers.NewProvisioningRecovery(st.Queries, nodeManager, 0)

	actionThrottle := servers.NewActionThrottler(rdb)
	idempotency := servers.NewIdempotencyCache(rdb)
	lifecycleSvc := servers.NewLifecycleService(st.Queries, nodeManager, aeroSvc, publisher)
	lifecycleSvc.SetGracefulDrainBridge(gracefulDrainBridgeAdapter{aero: aeroSvc})
	aeroSvc.SetGracefulDrainChecker(lifecycleSvc.IsGracefullyDraining)
	versionCatalog := softwareversions.VersionCatalogAdapter{RDB: rdb}
	changeVersionSvc := servers.NewChangeVersionService(st.Queries, nodeManager, versionCatalog, publisher)
	templatesSvc := templatessvc.NewService(st.Queries, nodeManager, dataDir)
	serversSvc.SetTemplateSyncer(templatesSvc)
	serversSvc.SetSftpResync(resyncSftp)
	groupsSvc := groupssvc.NewService(st.Queries, nodeManager, serversSvc, serversAccess, settingsSvc, templatesSvc, topologySvc, aeroSvc, publisher, nil)
	templatesSvc.SetChangeListener(func(templateID string) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		groupsSvc.PublishTemplateGroups(ctx, templateID)
	})
	aeroCreator := aero.NewCreator(st.Queries, serversSvc, groupssvc.AeroAdapter{Svc: groupsSvc}, serversAccess, topologySvc, auditLog)
	groupLifecycle := groupssvc.NewNodeLifecycle(groupsSvc)
	pluginsSvc := plugins.NewService(st.Queries, nodeManager, settingsSvc, cfg.Plugins.AeroGithubToken, dataDir)
	pluginsSvc.SetTemplateChangeListener(templatesSvc.NotifyChanged)
	pluginsSvc.SetAllowPrivateEndpoints(cfg.Plugins.AllowPrivateEndpoints)
	lifecycleSvc.SetModuleSyncer(pluginsSvc)
	changeVersionSvc.SetModuleSyncer(pluginsSvc)
	desiredSync.SetModuleSyncer(pluginsSvc)
	proxyModeSvc.SetModuleSyncer(pluginsSvc)
	eventsImpl.SetModuleSyncer(pluginsSvc)
	filesSvc := filessvc.NewService(nodeManager, st.Queries)
	logsSvc := logs.New(st.Queries)
	healthChecker := health.New(st.Pool, st.Queries, rdb, nodeManager)
	clientHealthSvc := clienthealth.New(st.Queries)
	emailSender := &email.Sender{Settings: settingsSvc}
	backupSvc := &backups.PanelService{
		Q: st.Queries, Settings: settingsSvc, Roles: rolesSvc,
	}
	eventsImpl.SetTemplateSyncHandler(templatesSvc)
	eventsImpl.SetTemplateReconciler(templatesSvc)
	eventsImpl.SetPluginInstaller(pluginInstallerAdapter{pluginsSvc})
	eventsImpl.SetGroupHooks(nil, groupLifecycle, offlinePurgerAdapter{groupsSvc, groupLifecycle})

	notificationsSvc := notifsvc.NewService(
		st.Queries,
		notifsvc.NewCrypto(secretsMgr, cfg.JWT.Secret),
		notifsvc.Options{
			AllowPrivateEndpoints: cfg.Notifications.AllowPrivateEndpoints,
		},
	)
	metricsSvc := metricssvc.NewService(st.Queries, statsCache, nodeManager, rdb)
	schedulesSvc := schedsvc.NewService(schedsvc.Deps{
		Queries:         st.Queries,
		Pool:            st.Pool,
		Nodes:           nodeManager,
		Lifecycle:       lifecycleSvc,
		Groups:          groupsSvc,
		Aero:            aeroSvc,
		Plugins:         pluginsSvc,
		OffsiteUploader: offsiteUploader,
		Alerts:          notificationsSvc,
		Audit:           auditLog,
	})

	jobsLog := applog.With("jobs")
	trackingHooks := jobs.TrackingHooks(st.Queries, publisher, jobsLog)
	jobErrorHandler := &jobs.ErrorHandler{Log: jobsLog}
	jobWorkers := jobs.RegisterWorkers(jobs.WorkerDeps{
		Queries:         st.Queries,
		Nodes:           nodeManager,
		Modules:         pluginsSvc,
		OffsiteUploader: offsiteUploader,
		MetricsPruner:   metricsSvc,
		Alerts:          notificationsSvc,
		TemplateDomain:  templatessvc.JobDomain{Svc: templatesSvc, Q: st.Queries, Groups: groupsSvc, Pub: publisher},
		PluginDomain:    pluginsSvc,
		EmailSender:     emailSender,
		Publisher:       publisher,
		Log:             jobsLog,
	})
	riverClient, err := jobs.NewClient(st.Pool, jobWorkers, trackingHooks, jobErrorHandler)
	if err != nil {
		return nil, fmt.Errorf("build river client: %w", err)
	}
	if err := riverClient.Start(ctx); err != nil {
		return nil, fmt.Errorf("start river client: %w", err)
	}
	dispatcher := jobs.NewDispatcher(st, riverClient)
	dispatcher.SetPublisher(publisher)
	groupsSvc.SetJobs(dispatcher)

	haLeader := ha.NewManager(rdb)
	panelRelay, err := panelrelay.New(rdb, haLeader.InstanceID(), cfg.JWT.Secret, nodeManager)
	if err != nil {
		return nil, fmt.Errorf("panel relay: %w", err)
	}
	nodeManager.SetRelay(panelRelay)
	eventsImpl.SetLeader(haLeader)
	groupLifecycle.SetLeader(haLeader)
	provisioningRecovery.SetLeader(haLeader)
	nodesSvc.SetLeader(haLeader)

	backupScheduler := loops.NewBackupScheduler(st.Queries, nodeManager, offsiteUploader)
	backupScheduler.SetAlertEmitter(notificationsSvc)
	backupScheduler.SetLeader(haLeader)
	reconciliationLoop := loops.NewReconciliation(nodeManager, templatesSvc, groupsSvc, groupLifecycle)
	reconciliationLoop.SetLeader(haLeader)
	groupScalerLoop := loops.NewGroupScaler(groupsSvc)
	groupScalerLoop.SetLeader(haLeader)
	eventsImpl.SetGroupHooks(groupScalerLoop.Scaler(), groupLifecycle, offlinePurgerAdapter{groupsSvc, groupLifecycle})
	trackingRecovery := loops.NewTrackingRecovery(st.Queries, 0)
	trackingRecovery.SetLeader(haLeader)
	drainRecovery := loops.NewDrainRecovery(nodesSvc, lifecycleSvc)
	consolePruner := loops.NewConsoleLogPruner(consoleSvc, 0, 0)
	consolePruner.SetLeader(haLeader)
	consolePruner.SetRefreshTokenPruner(st.Queries, 0)
	pluginUpdateChecker := loops.NewPluginUpdateChecker(pluginsSvc, 0)
	pluginUpdateChecker.SetLeader(haLeader)
	metricsSvc.SetLeader(haLeader)
	schedulesSvc.SetLeader(haLeader)

	var loopsOnce sync.Once
	startBackgroundLoops := func(loopCtx context.Context) {
		loopsOnce.Do(func() {
			startPanelEventCleanup(loopCtx, bus, eventsImpl, aeroSvc)
			notificationsSvc.StartEventListener(loopCtx, bus)
			panelRelay.Start(loopCtx)
			nodeManager.StartHeartbeatLoop(loopCtx)
			nodesSvc.StartSecurityEnforcementLoop(loopCtx, 0)
			provisioningRecovery.StartLoop(loopCtx)
			backupScheduler.StartLoop(loopCtx)
			reconciliationLoop.StartLoop(loopCtx)
			groupScalerLoop.StartLoop(loopCtx)
			trackingRecovery.StartLoop(loopCtx)
			drainRecovery.StartLoop(loopCtx)
			consolePruner.StartLoop(loopCtx)
			pluginUpdateChecker.StartLoop(loopCtx)
			metricsSvc.StartLoop(loopCtx)
			schedulesSvc.StartLoop(loopCtx)
		})
	}
	if !opts.DeferBackgroundLoops {
		startBackgroundLoops(ctx)
	}

	consoleCmdLimiter := servers.NewConsoleCommandLimiter(rdb)
	panelSvc := panelservice.New(st.Queries, rolesSvc, serversAccess, consoleSvc, statsCache, nodeManager, bus, consoleCmdLimiter, auditLog)
	strictAuth := cfg.Server.Env != config.EnvTest && cfg.Server.Env != ""
	panelJWTInterceptor := panelservice.NewJWTAuthInterceptor(cfg.JWT.Secret).WithAuthBackend(st.Queries, rdb, strictAuth)
	panelPath, panelHandler := cloudv2connect.NewPanelServiceHandler(
		panelSvc,
		connect.WithInterceptors(panelJWTInterceptor),
		connect.WithReadMaxBytes(maxRPCReadBytes),
	)

	if err := st.Queries.EnsureSetupState(ctx); err != nil {
		return nil, fmt.Errorf("ensure setup state: %w", err)
	}
	setupState, err := st.Queries.GetSetupState(ctx)
	if err != nil {
		return nil, fmt.Errorf("get setup state: %w", err)
	}
	if setupState.IsCompleted {
		if err := setuptoken.Clear(dataDir); err != nil {
			return nil, fmt.Errorf("clear setup token: %w", err)
		}
	} else {
		token, err := setuptoken.EnsureToken(dataDir)
		if err != nil {
			return nil, fmt.Errorf("ensure setup token: %w", err)
		}
		_, _ = fmt.Fprintf(os.Stdout, "\n================ SETUP TOKEN ================\n%s\n===============================================\n\n", token)
	}
	if err := settingsSvc.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("initialize settings: %w", err)
	}
	if err := rolesSvc.SeedPermissions(ctx); err != nil {
		return nil, fmt.Errorf("seed permissions: %w", err)
	}
	if err := rolesSvc.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("initialize roles: %w", err)
	}

	routeDeps := &routes.Deps{
		Cfg:           cfg,
		Store:         st,
		Redis:         rdb,
		Auth:          authMW,
		Cookies:       cookies,
		CSRF:          csrf,
		Users:         usersSvc,
		Roles:         rolesSvc,
		Settings:      settingsSvc,
		Audit:         auditLog,
		RateLimit:     limiter,
		Cipher:        cipher,
		Nodes:         nodesSvc,
		Servers:       serversSvc,
		ServersAccess: serversAccess,
		Aero:          aeroSvc,
		AeroCreator:   aeroCreator,
		SFTP:          sftpSvc,

		Console:           consoleSvc,
		ConsoleCmdLimiter: consoleCmdLimiter,
		Bus:               bus,
		Lifecycle:         lifecycleSvc,
		ChangeVersion:     changeVersionSvc,
		DesiredSync:       desiredSync,
		ActionThrottle:    actionThrottle,
		Idempotency:       idempotency,
		Topology:          topologySvc,
		Templates:         templatesSvc,
		Groups:            groupsSvc,
		Tags:              tagssvc.NewService(st),
		Plugins:           pluginsSvc,
		Files:             filesSvc,
		Logs:              logsSvc,
		Health:            healthChecker,
		ClientHealth:      clientHealthSvc,
		UpdateChecker:     updater.NewStatusChecker(updater.StatusCheckerConfig{CurrentVersion: project.ResolvedVersion()}),
		Backup:            backupSvc,
		OffsiteUploader:   offsiteUploader,
		Notifications:     notificationsSvc,
		Metrics:           metricsSvc,
		Schedules:         schedulesSvc,
		Leader:            haLeader,
		Jobs:              dispatcher,

		Secrets:            secretsMgr,
		SecretsDataDir:     dataDir,
		SecretsInstallPath: installPath,
	}
	nodesSvc.SetDrainEvacuator(routeDeps.NodeDrainEvacuator())

	daemonAuthenticator := daemonauth.New(st, rdb, settingsSvc, eventsImpl)

	deps.APIRoutes = append(deps.APIRoutes, func(r chi.Router) {
		// Health probes, signed daemon template downloads, and Aero plugin
		// endpoints bypass the shared user API rate limiter (daemon and Aero
		// routes apply their own scoped limiters).
		routeDeps.RegisterHealth(r)
		routeDeps.RegisterDaemonTemplates(r, daemonAuthenticator)
		routeDeps.RegisterAeroV1(r)

		r.Group(func(r chi.Router) {
			if cfg.RateLimit.Enabled {
				r.Use(limiter.API())
			}

			routeDeps.RegisterMetrics(r)
			routeDeps.RegisterSystem(r)
			routeDeps.RegisterAuth(r)
			routeDeps.RegisterUsers(r)
			routeDeps.RegisterTwoFactor(r)
			routeDeps.RegisterRoles(r)
			routeDeps.RegisterSettings(r)
			routeDeps.RegisterSetup(r)
			routeDeps.RegisterNodes(r)
			routeDeps.RegisterServers(r)
			routeDeps.RegisterPlayers(r)
			routeDeps.RegisterTemplates(r)
			routeDeps.RegisterGroups(r)
			routeDeps.RegisterTags(r)
			routeDeps.RegisterPlugins(r)
			routeDeps.RegisterLogs(r)
			routeDeps.RegisterJobs(r)
			routeDeps.RegisterBackup(r)
			routeDeps.RegisterNotifications(r)
			routeDeps.RegisterSchedules(r)
			routeDeps.RegisterSoftwareVersions(r)
			routeDeps.RegisterClientHealth(r)
		})
	})

	deps.Mounts["/uploads/avatars"] = avatarStatic(users.AvatarsDir())

	if cfg.Metrics.PrometheusEnabled {
		deps.Mounts["/metrics"] = routeDeps.PrometheusHandler()
		logger.Info("Prometheus metrics endpoint enabled", "path", "/metrics")
	}

	if cfg.MCP.Enabled {
		var mcpHandler http.Handler = mcp.NewHandler(mcp.Deps{
			JWTSecret:          cfg.JWT.Secret,
			StrictAuth:         strictAuth,
			AllowMutations:     cfg.MCP.AllowMutations,
			Queries:            st.Queries,
			Redis:              rdb,
			Roles:              rolesSvc,
			Audit:              auditLog,
			Health:             healthChecker,
			Nodes:              nodesSvc,
			Servers:            serversSvc,
			ServersAccess:      serversAccess,
			Lifecycle:          lifecycleSvc,
			Console:            consoleSvc,
			ConsoleCmdLimiter:  consoleCmdLimiter,
			Bus:                bus,
			Groups:             groupsSvc,
			Templates:          templatesSvc,
			Files:              filesSvc,
			Plugins:            pluginsSvc,
			Logs:               logsSvc,
			Jobs:               dispatcher,
			Aero:               aeroSvc,
			Metrics:            metricsSvc,
			Notifications:      notificationsSvc,
			Schedules:          schedulesSvc,
			UpdateChecker:      routeDeps.UpdateChecker,
			NodeDrainEvacuator: routeDeps.NodeDrainEvacuator(),
		})
		if cfg.RateLimit.Enabled {
			mcpHandler = limiter.API()(mcpHandler)
		}
		deps.Mounts["/mcp"] = mcpHandler
		logger.Info("Remote MCP endpoint enabled", "path", "/mcp", "allowMutations", cfg.MCP.AllowMutations)
	}

	interceptor := daemonauth.NewInterceptor(daemonAuthenticator)
	daemonHandler := daemonservice.New(registry, nodeManager, hbCache, eventsImpl, st, secretsMgr, settingsSvc)
	daemonHandler.SetSftpLogins(sftpSvc)
	daemonPath, daemonRPC := cloudv2connect.NewDaemonServiceHandler(
		daemonHandler,
		connect.WithInterceptors(interceptor),
		connect.WithReadMaxBytes(maxRPCReadBytes),
	)

	rpcMux := http.NewServeMux()
	rpcMux.Handle(panelPath, panelHandler)
	rpcMux.Handle(daemonPath, daemonRPC)
	deps.Mounts["/rpc"] = http.StripPrefix("/rpc", rpcMux)

	daemonMux := http.NewServeMux()
	daemonMux.Handle("/rpc/", http.StripPrefix("/rpc", rpcMux))
	return &Modules{
		RouteDeps:            routeDeps,
		DaemonMux:            daemonMux,
		NodeManager:          nodeManager,
		Registry:             registry,
		Dispatcher:           dispatcher,
		Audit:                auditLog,
		Notifications:        notificationsSvc,
		Leader:               haLeader,
		Relay:                panelRelay,
		StopJobs:             riverClient.Stop,
		StartBackgroundLoops: startBackgroundLoops,
	}, nil
}

// startPanelEventCleanup reacts to server deletions and fleet mutations on the
// panel event bus so StatsCache, OrphanSuppressor, orphanWarned, and Aero fleet
// caches stay bounded and consistent without coupling service constructors.
func startPanelEventCleanup(ctx context.Context, bus *eventbus.Bus, ev *servers.Events, aeroSvc *aero.Service) {
	if bus == nil {
		return
	}
	ch, unsub := bus.SubscribePanel()
	go func() {
		defer unsub()
		for {
			select {
			case <-ctx.Done():
				return
			case msg := <-ch:
				if msg == nil {
					continue
				}
				switch e := msg.GetEvent().(type) {
				case *servicespb.PanelEvent_ServerDeleted:
					if ev != nil && e.ServerDeleted != "" {
						ev.OnServerDeleted(e.ServerDeleted)
					}
					if aeroSvc != nil {
						aeroSvc.InvalidateAllFleetCache()
					}
				case *servicespb.PanelEvent_ServerUpdated,
					*servicespb.PanelEvent_ServerCreated,
					*servicespb.PanelEvent_GroupUpdated,
					*servicespb.PanelEvent_GroupCreated,
					*servicespb.PanelEvent_GroupDeleted,
					*servicespb.PanelEvent_NodeUpdated,
					*servicespb.PanelEvent_NodeConnected,
					*servicespb.PanelEvent_NodeDisconnected:
					if aeroSvc != nil {
						aeroSvc.InvalidateAllFleetCache()
					}
				}
			}
		}
	}()
}

func avatarStatic(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.StripPrefix("/uploads/avatars", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/"))
		if name == "" || strings.HasPrefix(name, ".") || strings.Contains(r.URL.Path, "..") {
			respond.NotFound(w, "Resource")
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "" {
			respond.NotFound(w, "Resource")
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		fs.ServeHTTP(w, r)
	}))
}
