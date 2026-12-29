package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Status of one module on one server.
const (
	ModuleStatusLoaded       = "loaded"        // Aero says it runs
	ModuleStatusInstalled    = "installed"     // a normal plugin in the plugins folder
	ModuleStatusDelivered    = "delivered"     // a module, but Aero has not reported on it
	ModuleStatusPending      = "pending"       // arrives with the next start
	ModuleStatusRemoving     = "removing"      // goes away with the next start
	ModuleStatusKept         = "kept"          // the wanted version can't be delivered, an older one stays
	ModuleStatusUnavailable  = "unavailable"   // could not be delivered
	ModuleStatusMissing      = "missing"       // from here on: reported by Aero
	ModuleStatusHashMismatch = "hash_mismatch" //
	ModuleStatusSkipped      = "skipped"       //
	ModuleStatusFailed       = "failed"        //
)

const moduleOriginLocal = "local"

// ModuleOption is something that can be ticked in a module list.
type ModuleOption struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Custom          bool     `json:"custom"`
	Softwares       []string `json:"softwares"`
	ApprovedVersion string   `json:"approvedVersion"`
	LatestVersion   string   `json:"latestVersion"`
	UpdateAvailable bool     `json:"updateAvailable"`
}

// ServerModule is one line of a server's module tab.
type ServerModule struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Required bool   `json:"required"`
	// Version is the wanted one, RunningVersion the one from the last start.
	Version        string `json:"version"`
	RunningVersion string `json:"runningVersion"`
	Origin         string `json:"origin"`
	Status         string `json:"status"`
	Reason         string `json:"reason"`
}

// ServerModules is what a server should have next to what it has.
type ServerModules struct {
	Managed      bool               `json:"managed"`
	GroupID      *string            `json:"groupId"`
	TemplateID   *string            `json:"templateId"`
	TemplateName *string            `json:"templateName"`
	List         []ModuleEntry      `json:"list"`
	Modules      []ServerModule     `json:"modules"`
	Pending      bool               `json:"pending"`
	SyncedAt     string             `json:"syncedAt"`
	Error        string             `json:"error"`
	Report       *aero.ModuleReport `json:"report"`
}

// GroupModuleServer sums up one server of a group.
type GroupModuleServer struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Pending  bool     `json:"pending"`
	Error    string   `json:"error"`
	Problems []string `json:"problems"`
}

// GroupModules is the template's list, the group's differences and the servers.
type GroupModules struct {
	Managed         bool                `json:"managed"`
	TemplateID      *string             `json:"templateId"`
	TemplateName    *string             `json:"templateName"`
	TemplateModules []ModuleEntry       `json:"templateModules"`
	Overrides       *ModuleOverrides    `json:"overrides"`
	Base            []ModuleEntry       `json:"base"`
	Servers         []GroupModuleServer `json:"servers"`
}

// TemplateModules is the list of a template. A nil list means it has none.
type TemplateModules struct {
	Modules []ModuleEntry `json:"modules"`
}

// ListModuleOptions returns everything that can be ticked.
func (s *Service) ListModuleOptions(ctx context.Context) []ModuleOption {
	approved := s.approvedModuleVersions(ctx)
	out := []ModuleOption{}
	add := func(o ModuleOption, checkKey string) {
		for i, sw := range o.Softwares {
			o.Softwares[i] = strings.ToLower(sw)
		}
		sort.Strings(o.Softwares)
		o.ApprovedVersion = approved[o.ID]
		if rec, ok := s.GetUpdateCheckRecord(checkKey); ok {
			o.LatestVersion = rec.LatestRemoteVersion
			o.UpdateAvailable = o.ApprovedVersion != "" && isRemoteVersionNewer(o.ApprovedVersion, o.LatestVersion)
		}
		out = append(out, o)
	}
	for _, pkg := range optionalPackages() {
		softwares := make([]string, 0, len(pkg.SoftwareArtifacts))
		for sw := range pkg.SoftwareArtifacts {
			softwares = append(softwares, sw)
		}
		add(ModuleOption{ID: string(pkg.ID), Name: pkg.DisplayName, Description: pkg.Description, Softwares: softwares}, string(pkg.ID))
	}
	for _, src := range s.ListCustomSources(ctx) {
		if !src.Enabled {
			continue
		}
		softwares := []string{}
		for _, sw := range []string{"PAPER", "SPIGOT", "VELOCITY", "BUNGEECORD"} {
			prefix, _ := s.customAssetPrefix(src, sw)
			if src.Provider == ProviderMaven {
				prefix, _ = s.customMavenArtifact(src, sw)
			}
			if prefix != "" {
				softwares = append(softwares, sw)
			}
		}
		add(ModuleOption{ID: src.ID, Name: src.DisplayName, Custom: true, Softwares: softwares}, "custom:"+src.ID)
	}
	return out
}

func (s *Service) moduleNames(ctx context.Context) map[string]string {
	names := map[string]string{}
	for _, pkg := range ListPackages() {
		names[string(pkg.ID)] = pkg.DisplayName
	}
	for _, src := range s.ListCustomSources(ctx) {
		names[src.ID] = src.DisplayName
	}
	return names
}

// checkModuleIDs refuses ids that don't exist, except ones that are already in the list.
func (s *Service) checkModuleIDs(ctx context.Context, entries []ModuleEntry, current []ModuleEntry) *common.ServiceError {
	known := map[string]bool{}
	for _, o := range s.ListModuleOptions(ctx) {
		known[o.ID] = true
	}
	for _, e := range current {
		known[e.ID] = true
	}
	for _, e := range entries {
		if !known[e.ID] {
			return common.Err(fmt.Sprintf("Unknown module %q", e.ID), "VALIDATION_ERROR")
		}
	}
	return nil
}

func moduleLoadErr(err error, what string) *common.ServiceError {
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err(what+" not found", "NOT_FOUND")
	}
	return common.Err("Failed to load modules", "FETCH_ERROR")
}

// encodeModules keeps nil as SQL NULL: no list.
func encodeModules(entries []ModuleEntry) ([]byte, error) {
	if entries == nil {
		return nil, nil
	}
	return json.Marshal(entries)
}

func (s *Service) prepareModuleList(ctx context.Context, entries []ModuleEntry, stored []byte) ([]byte, *common.ServiceError) {
	if entries == nil {
		return nil, nil
	}
	clean, err := NormalizeModuleEntries(entries)
	if err != nil {
		return nil, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	current, _ := DecodeModuleEntries(stored)
	if svcErr := s.checkModuleIDs(ctx, clean, current); svcErr != nil {
		return nil, svcErr
	}
	raw, err := encodeModules(clean)
	if err != nil {
		return nil, common.Err("Failed to save modules", "UPDATE_ERROR")
	}
	return raw, nil
}

func (s *Service) GetTemplateModules(ctx context.Context, templateID string) (TemplateModules, *common.ServiceError) {
	tpl, err := s.q.GetTemplateByID(ctx, templateID)
	if err != nil {
		return TemplateModules{}, moduleLoadErr(err, "Template")
	}
	list, err := DecodeModuleEntries(tpl.Modules)
	if err != nil {
		return TemplateModules{}, moduleLoadErr(err, "Template")
	}
	return TemplateModules{Modules: list}, nil
}

// SetTemplateModules stores the list of a template, or removes it with nil.
func (s *Service) SetTemplateModules(ctx context.Context, templateID string, entries []ModuleEntry) (TemplateModules, *common.ServiceError) {
	tpl, err := s.q.GetTemplateByID(ctx, templateID)
	if err != nil {
		return TemplateModules{}, moduleLoadErr(err, "Template")
	}
	raw, svcErr := s.prepareModuleList(ctx, entries, tpl.Modules)
	if svcErr != nil {
		return TemplateModules{}, svcErr
	}
	if tpl, err = s.q.SetTemplateModules(ctx, db.SetTemplateModulesParams{ID: templateID, Modules: raw}); err != nil {
		return TemplateModules{}, common.Err("Failed to save modules", "UPDATE_ERROR")
	}
	if s.onTemplateChanged != nil {
		s.onTemplateChanged(templateID)
	}
	list, _ := DecodeModuleEntries(tpl.Modules)
	return TemplateModules{Modules: list}, nil
}

// GetGroupModules returns the lists of a group. reports may be nil.
func (s *Service) GetGroupModules(ctx context.Context, groupID string, reports func(ids ...string) map[string]*aero.ModuleReport) (GroupModules, *common.ServiceError) {
	group, err := s.q.GetServerGroupByID(ctx, groupID)
	if err != nil {
		return GroupModules{}, moduleLoadErr(err, "Group")
	}
	out := GroupModules{TemplateID: group.TemplateRowID, TemplateName: group.TemplateName, Servers: []GroupModuleServer{}}
	if group.TemplateRowID != nil {
		tpl, err := s.q.GetTemplateByID(ctx, *group.TemplateRowID)
		if err != nil {
			return GroupModules{}, moduleLoadErr(err, "Template")
		}
		if out.TemplateModules, err = DecodeModuleEntries(tpl.Modules); err != nil {
			return GroupModules{}, moduleLoadErr(err, "Template")
		}
	}
	if out.Overrides, err = DecodeModuleOverrides(group.ModuleOverrides); err != nil {
		return GroupModules{}, moduleLoadErr(err, "Group")
	}
	out.Managed = out.TemplateModules != nil || out.Overrides != nil
	if out.Base = out.TemplateModules; out.Base == nil {
		out.Base = s.scopedGroupEntries(ctx, group)
	}

	rows, err := s.q.ListGroupModuleSources(ctx, &groupID)
	if err != nil {
		return GroupModules{}, moduleLoadErr(err, "Group")
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	var byServer map[string]*aero.ModuleReport
	if reports != nil {
		byServer = reports(ids...)
	}
	lookup := s.newModuleLookup(ctx)
	for _, row := range rows {
		view, err := s.serverModulesView(ctx, db.GetServerModuleSourcesRow(row), byServer[row.ID], lookup)
		if err != nil {
			return GroupModules{}, moduleLoadErr(err, "Group")
		}
		item := GroupModuleServer{ID: row.ID, Name: row.Name, Pending: view.Pending, Error: view.Error, Problems: []string{}}
		if view.Report != nil && view.Report.Error != "" {
			item.Error = view.Report.Error
		}
		for _, m := range view.Modules {
			if isModuleProblem(m.Status) {
				item.Problems = append(item.Problems, m.Name)
			}
		}
		out.Servers = append(out.Servers, item)
	}
	return out, nil
}

func isModuleProblem(status string) bool {
	switch status {
	case ModuleStatusKept, ModuleStatusUnavailable, ModuleStatusMissing, ModuleStatusHashMismatch, ModuleStatusFailed, ModuleStatusSkipped:
		return true
	}
	return false
}

func (s *Service) scopedGroupEntries(ctx context.Context, group db.GetServerGroupByIDRow) []ModuleEntry {
	target := ScopeTarget{GroupID: group.ID, GroupType: string(group.Type)}
	if tags, err := s.q.ListTagsForGroup(ctx, group.ID); err == nil {
		for _, t := range tags {
			target.Tags = append(target.Tags, t.ID, t.Name)
		}
	}
	return s.entriesInScope(ctx, target)
}

// SetGroupModules stores how a group differs from its template, or removes the
// differences with nil.
func (s *Service) SetGroupModules(ctx context.Context, groupID string, overrides *ModuleOverrides) *common.ServiceError {
	group, err := s.q.GetServerGroupByID(ctx, groupID)
	if err != nil {
		return moduleLoadErr(err, "Group")
	}
	var raw []byte
	if overrides != nil {
		clean, err := NormalizeModuleOverrides(*overrides)
		if err != nil {
			return common.Err(err.Error(), "VALIDATION_ERROR")
		}
		var current []ModuleEntry
		if stored, _ := DecodeModuleOverrides(group.ModuleOverrides); stored != nil {
			current = stored.Add
		}
		if svcErr := s.checkModuleIDs(ctx, clean.Add, current); svcErr != nil {
			return svcErr
		}
		if raw, err = json.Marshal(clean); err != nil {
			return common.Err("Failed to save modules", "UPDATE_ERROR")
		}
	}
	if _, err := s.q.SetServerGroupModuleOverrides(ctx, db.SetServerGroupModuleOverridesParams{ID: groupID, ModuleOverrides: raw}); err != nil {
		return common.Err("Failed to save modules", "UPDATE_ERROR")
	}
	return nil
}

// GetServerModules compares the wanted modules of a server with what it runs.
func (s *Service) GetServerModules(ctx context.Context, serverID string, report *aero.ModuleReport) (ServerModules, *common.ServiceError) {
	row, err := s.q.GetServerModuleSources(ctx, serverID)
	if err != nil {
		return ServerModules{}, moduleLoadErr(err, "Server")
	}
	view, err := s.serverModulesView(ctx, row, report, s.newModuleLookup(ctx))
	if err != nil {
		return ServerModules{}, moduleLoadErr(err, "Server")
	}
	return view, nil
}

// SetServerModules stores the list of a proxy or standalone server.
func (s *Service) SetServerModules(ctx context.Context, serverID string, entries []ModuleEntry) *common.ServiceError {
	row, err := s.q.GetServerModuleSources(ctx, serverID)
	if err != nil {
		return moduleLoadErr(err, "Server")
	}
	if row.GroupID != nil {
		return common.Err("This server gets its modules from its group", "CONFLICT")
	}
	raw, svcErr := s.prepareModuleList(ctx, entries, row.Modules)
	if svcErr != nil {
		return svcErr
	}
	if _, err := s.q.SetServerModules(ctx, db.SetServerModulesParams{ID: serverID, Modules: raw}); err != nil {
		return common.Err("Failed to save modules", "UPDATE_ERROR")
	}
	return nil
}

// moduleLookup saves reading the settings again for every server of a group.
type moduleLookup struct {
	approved map[string]string
	names    map[string]string
}

func (s *Service) newModuleLookup(ctx context.Context) moduleLookup {
	return moduleLookup{approved: s.approvedModuleVersions(ctx), names: s.moduleNames(ctx)}
}

func (l moduleLookup) name(id string) string {
	if n := l.names[id]; n != "" {
		return n
	}
	return id
}

func (s *Service) serverModulesView(ctx context.Context, row db.GetServerModuleSourcesRow, report *aero.ModuleReport, lookup moduleLookup) (ServerModules, error) {
	list, managed, err := s.serverModuleList(ctx, row)
	if err != nil {
		return ServerModules{}, err
	}
	own, err := DecodeModuleEntries(row.Modules)
	if err != nil {
		return ServerModules{}, err
	}
	view := ServerModules{Managed: managed, GroupID: row.GroupID, Modules: []ServerModule{}, Report: report}
	if row.GroupID == nil {
		view.List = own
	} else {
		view.TemplateID, view.TemplateName = row.TemplateID, row.TemplateName
	}
	state := decodeModuleState(row.ModuleState)
	delivered := map[string]DeliveredModule{}
	if state != nil {
		view.SyncedAt, view.Error = state.SyncedAt, state.Error
		for _, m := range state.Modules {
			delivered[m.ID] = m
		}
	}
	reported := map[string]aero.ReportedModule{}
	if report != nil {
		for _, m := range report.Modules {
			reported[m.ID] = m
		}
	}

	view.Pending = managed && state == nil
	for _, m := range list {
		item := ServerModule{ID: m.ID, Name: lookup.name(m.ID), Required: m.Required, Version: m.Version, Origin: m.Origin}
		if item.Version == "" {
			item.Version = lookup.approved[m.ID]
		}
		last, known := delivered[m.ID]
		item.applyState(last, known, reported[m.ID])
		view.Pending = view.Pending || item.Status == ModuleStatusPending
		view.Modules = append(view.Modules, item)
		delete(delivered, m.ID)
		delete(reported, m.ID)
	}
	if state != nil {
		for _, m := range state.Modules {
			if _, left := delivered[m.ID]; !left {
				continue
			}
			delete(reported, m.ID)
			if m.Target == "" {
				continue
			}
			view.Pending = true
			view.Modules = append(view.Modules, ServerModule{
				ID: m.ID, Name: lookup.name(m.ID), Required: m.Required, RunningVersion: m.Version, Status: ModuleStatusRemoving,
			})
		}
	}
	// Left over: modules from modules.local in Aero's own config.
	if report != nil {
		for _, m := range report.Modules {
			if _, left := reported[m.ID]; left {
				view.Modules = append(view.Modules, ServerModule{
					ID: m.ID, Name: lookup.name(m.ID), RunningVersion: m.Version, Origin: moduleOriginLocal, Status: m.State, Reason: m.Reason,
				})
			}
		}
	}
	return view, nil
}

// applyState picks the one status that matters most to the reader.
func (m *ServerModule) applyState(last DeliveredModule, known bool, reported aero.ReportedModule) {
	m.Reason = last.Reason
	if last.Target != "" {
		m.RunningVersion = last.Version
	}
	switch {
	case !known:
		m.Status = ModuleStatusPending
	case last.Reason != "" && (last.Failed == m.Version || last.Failed == ""):
		m.Status = ModuleStatusKept
		if last.Target == "" {
			m.Status = ModuleStatusUnavailable
		}
	case last.Reason != "":
		m.Status, m.Reason = ModuleStatusPending, ""
	case last.Release != m.Version || last.Required != m.Required:
		m.Status = ModuleStatusPending
	case last.Target == moduleTargetPlugin:
		m.Status = ModuleStatusInstalled
	case reported.ID == "":
		m.Status = ModuleStatusDelivered
	default:
		m.Status, m.Reason = reported.State, reported.Reason
	}
}
