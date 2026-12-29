package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins/compat"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	moduleTargetModule = "module"
	moduleTargetPlugin = "plugin"

	// moduleLoaderMinAero is the first Aero release that loads modules.
	moduleLoaderMinAero = "0.7.0"

	// A start waits this long at most. The browser gives up on the request after
	// 30 s, and the start itself needs its share. What is still being downloaded
	// then goes on in the background and is there for the next start.
	moduleStartTimeout     = 12 * time.Second
	moduleProvisionTimeout = 45 * time.Second
	moduleControlTimeout   = 15 * time.Second
	moduleChunkBytes       = 1 << 20
)

var (
	errModulesUnsupported = errors.New("AEmon on this node is too old for module lists")
	errModuleTimeout      = errors.New("not ready in time, it goes on in the background for the next start")
	errModuleOnly         = common.Err("Aero loads this module, add it to the module list of the server", "CONFLICT")
	errManagedByList      = common.Err("The module list of this server decides about this plugin", "CONFLICT")
	cleanupPrefixRE       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{3,63}$`)
)

// ModuleState is what the panel last sent to a server (servers.module_state).
type ModuleState struct {
	SyncedAt    string            `json:"syncedAt,omitempty"`
	Error       string            `json:"error,omitempty"`
	Software    string            `json:"software,omitempty"`
	McVersion   string            `json:"mcVersion,omitempty"`
	AeroVersion string            `json:"aeroVersion,omitempty"`
	Modules     []DeliveredModule `json:"modules"`
}

// DeliveredModule is one entry of the last list. If the wanted version could not
// be delivered, Failed names it and Reason says why. The other fields then describe
// the older version that stays in place, or Target is empty if none is known.
type DeliveredModule struct {
	ID string `json:"id"`
	// Release is the approved version, Version the one inside the JAR.
	Release  string `json:"release,omitempty"`
	Version  string `json:"version,omitempty"`
	File     string `json:"file,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	Target   string `json:"target,omitempty"`
	Required bool   `json:"required"`
	Failed   string `json:"failed,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

func decodeModuleState(raw []byte) *ModuleState {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var st ModuleState
	if err := json.Unmarshal(raw, &st); err != nil {
		return &ModuleState{Error: "The stored module state is not readable"}
	}
	return &st
}

type modulePlan struct {
	modules  []DeliveredModule
	last     map[string]DeliveredModule // fallbacks from the last sync
	paths    map[string]string          // sha256 -> JAR in the panel cache
	prefixes map[string]string          // id -> name prefix of its JARs
	keep     []string                   // unlisted ids that stay as they are
	release  bool
	loader   bool // setting: Aero may load modules
}

// fail falls back to the last delivered JAR of a module. Without one the node is
// told to leave alone whatever the server has.
func (p *modulePlan) fail(i int, version, reason string) {
	failed := p.modules[i]
	next := DeliveredModule{ID: failed.ID}
	if old, ok := p.last[failed.ID]; ok && old.SHA256 != failed.SHA256 {
		next = old
	}
	next.Required, next.Failed, next.Reason = failed.Required, version, reason
	p.modules[i] = next
}

func (p *modulePlan) request(serverID string) *types.SyncServerModulesRequest {
	req := &types.SyncServerModulesRequest{ServerId: serverID, Release: p.release, KeepIds: append([]string(nil), p.keep...)}
	names := map[string]bool{}
	for i := range p.modules {
		m := &p.modules[i]
		if m.Target == "" {
			req.KeepIds = append(req.KeepIds, m.ID)
			req.LoaderEnabled = req.LoaderEnabled || p.loader // the server may have it as a module
			continue
		}
		name := m.Target + "/" + strings.ToLower(m.File)
		if names[name] {
			m.File = m.ID + "-" + m.Version + ".jar"
			name = m.Target + "/" + strings.ToLower(m.File)
		}
		names[name] = true
		req.LoaderEnabled = req.LoaderEnabled || m.Target == moduleTargetModule
		req.Files = append(req.Files, &types.ServerModuleFile{
			Id: m.ID, Version: m.Version, File: m.File, Sha256: m.SHA256, Target: m.Target, Required: m.Required,
		})
	}
	req.CleanupPrefixes = p.cleanupPrefixes(req.GetKeepIds())
	return req
}

// cleanupPrefixes name the JARs to remove next to the listed files: older copies
// of what is delivered and our own optional plugins that are not listed.
func (p *modulePlan) cleanupPrefixes(keep []string) []string {
	kept := map[string]string{}
	for _, id := range keep {
		kept[id] = p.prefixes[id]
		if pkg := GetPackage(id); pkg != nil {
			kept[id] = JarCleanupPrefix(pkg.ID)
		}
	}
	out := []string{}
	add := func(prefix string) {
		for _, other := range kept {
			if other != "" && (strings.HasPrefix(other, prefix) || strings.HasPrefix(prefix, other)) {
				return
			}
		}
		out = append(out, prefix)
	}
	for _, m := range p.modules {
		if prefix := p.prefixes[m.ID]; GetPackage(m.ID) == nil && m.Target != "" && isSafeCleanupPrefix(prefix) {
			add(prefix)
		}
	}
	for _, pkg := range optionalPackages() {
		if _, stays := kept[string(pkg.ID)]; !stays && !pkg.ModuleOnly {
			add(JarCleanupPrefix(pkg.ID))
		}
	}
	return out
}

// SyncBeforeStart sends the module list to the node, which applies it when the
// server starts. A server without a list only costs one query. The start goes ahead
// even if the caller hangs up, so the sync has to finish too.
func (s *Service) SyncBeforeStart(ctx context.Context, serverID string) error {
	_, err := s.syncModules(context.WithoutCancel(ctx), serverID, moduleStartTimeout)
	return err
}

func (s *Service) syncModules(ctx context.Context, serverID string, timeout time.Duration) (managed bool, err error) {
	if s.q == nil || s.nodes == nil {
		return false, nil
	}
	s.withArtifactLock("modules:"+serverID, func() {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		managed, err = s.syncModulesLocked(ctx, serverID, timeout/2)
	})
	return managed, err
}

func (s *Service) syncModulesLocked(ctx context.Context, serverID string, jarTime time.Duration) (managed bool, err error) {
	row, err := s.q.GetServerModuleSources(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load module list: %w", err)
	}
	if _, supported := catalog[PackageAero].SoftwareArtifacts[string(row.Software)]; !supported {
		return false, nil
	}

	prev := decodeModuleState(row.ModuleState)
	list, managed, err := s.serverModuleList(ctx, row)
	if err != nil {
		return true, s.failModuleSync(ctx, row, prev, err)
	}
	if !managed && prev == nil {
		return false, nil
	}
	if !s.pluginsEnabled(ctx) {
		return managed, s.failModuleSync(ctx, row, prev, errors.New("installing plugins is turned off in the settings"))
	}
	if !managed {
		return false, s.releaseModules(ctx, row, prev)
	}

	next := &ModuleState{
		Software: string(row.Software), McVersion: row.Version, SyncedAt: s.now().UTC().Format(time.RFC3339),
	}
	if prev != nil {
		next.AeroVersion = prev.AeroVersion
	}
	plan := s.planModules(ctx, jarTime, row, list, prev, next)
	if err := s.deliverModules(ctx, row, &plan); err != nil {
		return true, s.failModuleSync(ctx, row, prev, err)
	}
	next.Modules = plan.modules
	return true, s.storeModuleState(ctx, row.ID, next)
}

func (s *Service) serverModuleList(ctx context.Context, row db.GetServerModuleSourcesRow) ([]resolvedModule, bool, error) {
	return resolveModuleList(row, func() ([]ModuleEntry, error) {
		target, _, err := s.loadScopeTarget(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		return s.loadEntriesInScope(ctx, target)
	})
}

// loadEntriesInScope is entriesInScope for decisions about removing plugins. There an
// unreadable scope must not count as the default one.
func (s *Service) loadEntriesInScope(ctx context.Context, target ScopeTarget) ([]ModuleEntry, error) {
	for _, pkg := range optionalPackages() {
		if err := s.checkSettingReadable(ctx, packageScopeKey(pkg.ID)); err != nil {
			return nil, err
		}
	}
	return s.entriesInScope(ctx, target), nil
}

func (s *Service) entriesInScope(ctx context.Context, target ScopeTarget) []ModuleEntry {
	out := []ModuleEntry{}
	for _, pkg := range optionalPackages() {
		if MatchesScope(s.GetPackageScope(ctx, pkg.ID), target) {
			out = append(out, ModuleEntry{ID: string(pkg.ID)})
		}
	}
	return out
}

// failModuleSync keeps the last delivered list, which the node still applies.
func (s *Service) failModuleSync(ctx context.Context, row db.GetServerModuleSourcesRow, prev *ModuleState, cause error) error {
	next := ModuleState{} // no modules: nothing is known to be delivered
	if prev != nil {
		next = *prev
	}
	next.Error = cause.Error()
	return errors.Join(cause, s.storeModuleState(ctx, row.ID, &next))
}

func (s *Service) storeModuleState(ctx context.Context, serverID string, st *ModuleState) error {
	var raw []byte
	if st != nil {
		var err error
		if raw, err = json.Marshal(st); err != nil {
			return err
		}
	}
	// The outcome matters most when the sync ran out of time.
	storeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.q.SetServerModuleState(storeCtx, db.SetServerModuleStateParams{ID: serverID, ModuleState: raw}); err != nil {
		return fmt.Errorf("store module state: %w", err)
	}
	return nil
}

// planModules picks the JAR and target folder for every listed module.
func (s *Service) planModules(ctx context.Context, jarTime time.Duration, row db.GetServerModuleSourcesRow, list []resolvedModule, prev, next *ModuleState) modulePlan {
	plan := modulePlan{
		loader:  s.settings.GetBool(ctx, settingModulesEnabled, true),
		modules: make([]DeliveredModule, 0, len(list)), last: s.lastDelivered(ctx, prev, row),
		paths: map[string]string{}, prefixes: map[string]string{},
	}
	aeroVersion := s.aeroVersionLookup(ctx, row, next)
	// Look for all JARs at once, so a slow download doesn't use up the time of the others.
	jarCtx, cancel := context.WithTimeout(ctx, jarTime)
	defer cancel()
	var wg sync.WaitGroup
	jars := make([]moduleJar, len(list))
	errs := make([]error, len(list))
	for i, m := range list {
		wg.Go(func() { jars[i], errs[i] = s.moduleJar(jarCtx, m, row) })
	}
	wg.Wait()
	for i, m := range list {
		entry, path, prefix, err := s.planModule(ctx, row, m, jars[i], errs[i], aeroVersion)
		plan.modules = append(plan.modules, entry)
		plan.prefixes[m.ID] = prefix
		if err != nil {
			s.log.Warn("Module could not be prepared", "serverId", row.ID, "moduleId", m.ID, "error", err)
			plan.fail(i, entry.Release, err.Error())
			continue
		}
		plan.paths[entry.SHA256] = path
	}
	return plan
}

func optionalPackages() []Package {
	out := []Package{}
	for _, id := range []PackageID{PackageLuckPerms, PackageNPCs, PackageParty, PackageProxy, PackageSigns} {
		if pkg := catalog[id]; pkg.Availability == pluginAvailabilityAvailable {
			out = append(out, pkg)
		}
	}
	return out
}

// isSafeCleanupPrefix refuses prefixes that would also match the Aero JAR.
func isSafeCleanupPrefix(prefix string) bool {
	aero := JarCleanupPrefix(PackageAero)
	lower := strings.ToLower(prefix)
	return cleanupPrefixRE.MatchString(prefix) && !strings.HasPrefix(lower, aero) && !strings.HasPrefix(aero, lower)
}

// lastDelivered returns the JARs a server can fall back to.
func (s *Service) lastDelivered(ctx context.Context, prev *ModuleState, row db.GetServerModuleSourcesRow) map[string]DeliveredModule {
	out := map[string]DeliveredModule{}
	if prev == nil || prev.Software != string(row.Software) || prev.McVersion != row.Version {
		return out
	}
	loader := s.settings.GetBool(ctx, settingModulesEnabled, true)
	for _, m := range prev.Modules {
		if m.Target == moduleTargetPlugin || (m.Target == moduleTargetModule && loader) {
			out[m.ID] = m
		}
	}
	return out
}

type moduleJar struct {
	version  string
	artifact *CachedArtifact
	prefix   string
}

// moduleJar finds the approved version and its JAR. Downloads run in the background,
// so a slow one is ready for the next start even if this one can't wait for it.
func (s *Service) moduleJar(ctx context.Context, m resolvedModule, row db.GetServerModuleSourcesRow) (moduleJar, error) {
	version := m.Version
	if version == "" {
		version = s.approvedModuleVersions(ctx)[m.ID]
	}
	key := strings.Join([]string{"jar", m.ID, version, string(row.Software), row.Version}, "|")
	jar, err := inBackground(ctx, &s.moduleJobs, key, moduleRetryDelay, func(ctx context.Context) (moduleJar, error) {
		version := version // the caller may have stopped waiting
		if version == "" {
			approved, svcErr := s.moduleVersion(ctx, m.ID)
			if svcErr != nil {
				return moduleJar{}, errors.New(svcErr.Message)
			}
			version = approved
		}
		artifact, prefix, svcErr := s.resolveModuleArtifact(ctx, m.ID, version, string(row.Software), row.Version)
		if svcErr != nil {
			return moduleJar{}, fmt.Errorf("version %s: %s", version, svcErr.Message)
		}
		return moduleJar{version: version, artifact: artifact, prefix: prefix}, nil
	})
	if err != nil {
		jar.version = version
	}
	return jar, err
}

// planModule describes the JAR of one module. On an error only id, release and
// required are set.
func (s *Service) planModule(ctx context.Context, row db.GetServerModuleSourcesRow, m resolvedModule, jar moduleJar, jarErr error, aeroVersion func() string) (entry DeliveredModule, path, cleanupPrefix string, err error) {
	failed := DeliveredModule{ID: m.ID, Release: jar.version, Required: m.Required}
	if jarErr != nil {
		return failed, "", jar.prefix, jarErr
	}
	if jar.artifact == nil {
		return failed, "", jar.prefix, errors.New("Doesn't run on " + string(row.Software))
	}
	info, err := s.inspectJar(jar.artifact.AbsolutePath)
	if err != nil {
		return failed, "", jar.prefix, fmt.Errorf("version %s: %w", jar.version, err)
	}

	entry = failed
	entry.Version = jar.version
	var reason string
	if entry.Target, reason = s.moduleTarget(ctx, m.ID, info, string(row.Software), aeroVersion); entry.Target == "" {
		return failed, "", jar.prefix, errors.New(reason)
	}
	if entry.Target == moduleTargetModule {
		entry.Version = info.descriptor.Version
	}
	if !moduleVerRE.MatchString(entry.Version) {
		return failed, "", jar.prefix, fmt.Errorf("version %q can't be used in a module list", entry.Version)
	}
	entry.SHA256 = info.sha256
	entry.File = jar.artifact.Filename
	if !moduleJarRE.MatchString(entry.File) {
		entry.File = entry.ID + "-" + entry.Version + ".jar"
	}
	return entry, jar.artifact.AbsolutePath, jar.prefix, nil
}

// moduleTarget decides whether Aero loads a JAR or the server itself does. Only
// our own packages are loaded by Aero.
func (s *Service) moduleTarget(ctx context.Context, id string, info jarInfo, software string, aeroVersion func() string) (target, reason string) {
	d := info.descriptor
	pkg := GetPackage(id)
	moduleOnly := pkg != nil && pkg.ModuleOnly
	if d == nil {
		if moduleOnly {
			return "", "The JAR is not an Aero module"
		}
		return moduleTargetPlugin, ""
	}
	switch {
	case pkg == nil:
		reason = "Only Aelion modules can be loaded by Aero"
	case d.Main[modulePlatform(software)] == "":
		reason = "Doesn't run on " + software
	case d.ID != id || !moduleIDRE.MatchString(d.ID):
		reason = fmt.Sprintf("The JAR contains the module %q", d.ID)
	case d.ModuleAPI != supportedModuleAPI:
		reason = fmt.Sprintf("Needs module API %d", d.ModuleAPI)
	case !s.settings.GetBool(ctx, settingModulesEnabled, true):
		reason = "The module loader is turned off in the settings"
	default:
		minAero := moduleLoaderMinAero
		if d.MinAero != "" && compat.CompareVersions(d.MinAero, minAero) > 0 {
			minAero = d.MinAero
		}
		installed := aeroVersion()
		if installed != "" && compat.CompareVersions(installed, minAero) >= 0 {
			return moduleTargetModule, ""
		}
		if installed == "" {
			installed = "an unknown version"
		}
		reason = fmt.Sprintf("Needs Aero %s or newer, this server has %s", minAero, installed)
	}
	if !moduleOnly && info.isPluginFor(software) {
		return moduleTargetPlugin, ""
	}
	return "", reason
}

// aeroVersionLookup reads the installed Aero version once, and only if a listed
// JAR is a module. If the node can't answer, the last known version counts.
func (s *Service) aeroVersionLookup(ctx context.Context, row db.GetServerModuleSourcesRow, state *ModuleState) func() string {
	done := false
	return func() string {
		if done {
			return state.AeroVersion
		}
		done = true
		res := s.nodes.RequestNodeControl(ctx, row.NodeID, controls.ScanServerPlugins(row.ID), moduleControlTimeout, true)
		if res == nil || !res.Success {
			return state.AeroVersion
		}
		var scan struct {
			Plugins []InventoryPluginEntry `json:"plugins"`
		}
		if json.Unmarshal(res.Data, &scan) != nil {
			return state.AeroVersion
		}
		state.AeroVersion = ""
		for _, p := range scan.Plugins {
			name := strings.ToLower(strings.ReplaceAll(p.Name, "-", ""))
			if name == "aelionaero" || (name == "" && strings.HasPrefix(strings.ToLower(p.Filename), JarCleanupPrefix(PackageAero))) {
				version := strings.TrimPrefix(p.Version, "v")
				// With two Aero JARs the older one may win, so count on that.
				if state.AeroVersion == "" || compat.CompareVersions(version, state.AeroVersion) < 0 {
					state.AeroVersion = version
				}
			}
		}
		return state.AeroVersion
	}
}

// deliverModules stores the list on the node and uploads the JARs it lacks. A JAR
// that can't be uploaded falls back to the last one instead of holding back the rest.
func (s *Service) deliverModules(ctx context.Context, row db.GetServerModuleSourcesRow, plan *modulePlan) error {
	for range 4 { // upload, fall back, leave out, done
		missing, err := s.sendModuleList(ctx, row.NodeID, plan.request(row.ID))
		if err != nil {
			return err
		}
		if len(missing) == 0 {
			return nil
		}
		for _, sum := range missing {
			err := errors.New("the JAR is no longer in the panel's cache")
			if path := plan.paths[sum]; path != "" {
				_, err = inBackground(ctx, &s.moduleJobs, "upload|"+row.NodeID+"|"+sum, 0, func(ctx context.Context) (struct{}, error) {
					return struct{}{}, s.uploadModule(ctx, row.NodeID, sum, path)
				})
			}
			if err == nil {
				continue
			}
			if ctx.Err() != nil {
				return errModuleTimeout
			}
			err = fmt.Errorf("upload to the node failed: %w", err)
			if plan.release {
				return err
			}
			for i := range plan.modules {
				if m := plan.modules[i]; m.SHA256 == sum {
					version := m.Failed
					if version == "" {
						version = m.Release
					}
					plan.fail(i, version, err.Error())
				}
			}
		}
	}
	return errors.New("the node keeps asking for the same JARs")
}

func (s *Service) sendModuleList(ctx context.Context, nodeID string, req *types.SyncServerModulesRequest) ([]string, error) {
	res := s.nodes.RequestNodeControl(ctx, nodeID, controls.SyncServerModules(req), moduleControlTimeout, true)
	if res == nil {
		return nil, errors.New("the node did not answer")
	}
	if !res.Success {
		if res.Error == "unsupported control event" {
			return nil, errModulesUnsupported
		}
		return nil, fmt.Errorf("the node refused the module list: %s", res.Error)
	}
	var data struct {
		Missing []string `json:"missing"`
	}
	if err := json.Unmarshal(res.Data, &data); err != nil {
		return nil, fmt.Errorf("read the node's answer: %w", err)
	}
	return data.Missing, nil
}

func (s *Service) uploadModule(ctx context.Context, nodeID, sum, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	uploadID := uuid.NewString()
	buf := make([]byte, moduleChunkBytes)
	var offset int64
	for {
		n, readErr := io.ReadFull(f, buf)
		last := errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF)
		if readErr != nil && !last {
			return readErr
		}
		res := s.nodes.RequestNodeControl(ctx, nodeID, controls.PutModuleChunk(&types.PutModuleChunkRequest{
			Sha256: sum, UploadId: uploadID, Offset: offset, Content: append([]byte(nil), buf[:n]...), Final: last,
		}), moduleControlTimeout, true)
		if res == nil {
			return errors.New("the node did not answer")
		}
		if !res.Success {
			return errors.New(res.Error)
		}
		if last {
			return nil
		}
		offset += int64(n)
	}
}

// releaseModules hands a server back to the plugin rules after its list was removed.
// What the rules also install stays. If that can't be made sure, the list stays in
// force on the node and the next start tries again.
func (s *Service) releaseModules(ctx context.Context, row db.GetServerModuleSourcesRow, prev *ModuleState) error {
	target, _, err := s.loadScopeTarget(ctx, row.ID)
	if err == nil {
		err = s.checkSettingReadable(ctx, "plugins.customSources")
	}
	if err != nil {
		return s.failModuleSync(ctx, row, prev, err)
	}
	scoped, err := s.loadEntriesInScope(ctx, target)
	if err != nil {
		return s.failModuleSync(ctx, row, prev, err)
	}
	plan := modulePlan{release: true, paths: map[string]string{}, prefixes: map[string]string{}}
	for _, m := range scoped {
		artifact, err := inBackground(ctx, &s.moduleJobs, strings.Join([]string{"scope", m.ID, string(row.Software), row.Version}, "|"), 0,
			func(ctx context.Context) (*CachedArtifact, error) {
				artifact, svcErr := s.ResolveCachedArtifact(ctx, m.ID, string(row.Software), row.Version)
				if svcErr != nil {
					return nil, fmt.Errorf("%s: %s", m.ID, svcErr.Message)
				}
				return artifact, nil
			})
		if err != nil {
			return s.failModuleSync(ctx, row, prev, err)
		}
		if artifact == nil {
			plan.keep = append(plan.keep, m.ID)
			continue
		}
		info, err := s.inspectJar(artifact.AbsolutePath)
		if err == nil && !info.isPluginFor(string(row.Software)) {
			err = fmt.Errorf("%s %s only runs as a module, so it needs a module list", m.ID, artifact.Version)
		}
		if err != nil {
			return s.failModuleSync(ctx, row, prev, err)
		}
		plan.paths[info.sha256] = artifact.AbsolutePath
		plan.modules = append(plan.modules, DeliveredModule{
			ID: m.ID, Version: artifact.Version, File: artifact.Filename, SHA256: info.sha256, Target: moduleTargetPlugin,
		})
	}
	for _, src := range s.ListCustomSources(ctx) {
		if src.Enabled && MatchesScope(EffectiveCustomScope(src), target) {
			plan.keep = append(plan.keep, src.ID)
			plan.prefixes[src.ID], _ = s.customAssetPrefix(src, string(row.Software))
		}
	}
	if err := s.deliverModules(ctx, row, &plan); err != nil && !errors.Is(err, errModulesUnsupported) {
		return s.failModuleSync(ctx, row, prev, err)
	}
	return s.storeModuleState(ctx, row.ID, nil)
}

// listedModules returns the ids on a server's list, or nil if it has none.
func (s *Service) listedModules(ctx context.Context, serverID string) map[string]bool {
	if s.q == nil {
		return nil
	}
	row, err := s.q.GetServerModuleSources(ctx, serverID)
	if err != nil {
		return nil
	}
	list, managed, err := s.serverModuleList(ctx, row)
	if err != nil || !managed {
		return nil
	}
	out := make(map[string]bool, len(list))
	for _, m := range list {
		out[m.ID] = true
	}
	return out
}

// managedByModuleList reports whether the module list of a server, and not a
// direct install, decides about this plugin.
func (s *Service) managedByModuleList(ctx context.Context, serverID, id string) bool {
	listed := s.listedModules(ctx, serverID)
	pkg := GetPackage(id)
	return listed != nil && (listed[id] || (pkg != nil && pkg.ID != PackageAero))
}

// installListedAsPlugins is for nodes whose AEmon doesn't know module lists yet.
func (s *Service) installListedAsPlugins(ctx context.Context, serverID string) {
	row, err := s.q.GetServerModuleSources(ctx, serverID)
	if err != nil {
		return
	}
	list, _, err := s.serverModuleList(ctx, row)
	if err != nil {
		return
	}
	for _, m := range list {
		jar, err := s.moduleJar(ctx, m, row)
		entry, path, prefix, err := s.planModule(ctx, row, m, jar, err, func() string { return "" })
		if err == nil && entry.Target == moduleTargetPlugin {
			_, _, _, svcErr := s.writePluginArtifactToDaemon(ctx, row.NodeID, row.ID, &CachedArtifact{
				Version: entry.Version, Filename: entry.File, AbsolutePath: path,
			}, prefix)
			if svcErr != nil {
				err = errors.New(svcErr.Message)
			}
		} else if err == nil {
			err = errors.New(entry.Reason)
		}
		if err != nil {
			s.log.Warn("Listed plugin install failed", "serverId", serverID, "moduleId", m.ID, "error", err)
		}
	}
}
