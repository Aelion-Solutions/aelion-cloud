// crud.go ports backend/services/templates/crud.ts.
package templates

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// FindAll returns every template with usage counts and node sync rows.
func (s *Service) FindAll(ctx context.Context) ([]Data, *common.ServiceError) {
	rows, err := s.q.ListTemplates(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch templates", "FETCH_ERROR")
	}
	syncRows, err := s.q.ListAllTemplateNodeSyncRows(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch templates", "FETCH_ERROR")
	}
	syncByTemplate := make(map[string][]NodeSyncInfo, len(rows))
	for _, ns := range syncRows {
		syncByTemplate[ns.TemplateID] = append(syncByTemplate[ns.TemplateID], mapNodeSync(db.ListTemplateNodeSyncRowsRow(ns)))
	}
	serverCounts, err := s.q.CountServersByTemplate(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch templates", "FETCH_ERROR")
	}
	servers := make(map[string]int64, len(serverCounts))
	for _, c := range serverCounts {
		if c.TemplateID != nil {
			servers[*c.TemplateID] = c.Count
		}
	}
	groupCounts, err := s.q.CountGroupsByTemplate(ctx)
	if err != nil {
		return nil, common.Err("Failed to fetch templates", "FETCH_ERROR")
	}
	groups := make(map[string]int64, len(groupCounts))
	for _, c := range groupCounts {
		groups[c.TemplateID] = c.Count
	}
	out := make([]Data, 0, len(rows))
	for _, row := range rows {
		nodeSync := syncByTemplate[row.ID]
		if nodeSync == nil {
			nodeSync = []NodeSyncInfo{}
		}
		data := mapTemplate(row, nodeSync)
		data.UsageCount = &UsageCount{Servers: servers[row.ID], Groups: groups[row.ID]}
		out = append(out, data)
	}
	return out, nil
}

// FindByID returns one template by id.
func (s *Service) FindByID(ctx context.Context, id string) (Data, *common.ServiceError) {
	row, err := s.q.GetTemplateByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Template not found", "NOT_FOUND")
	}
	if err != nil {
		return Data{}, common.Err("Failed to fetch template", "FETCH_ERROR")
	}
	return s.mapTemplateRow(ctx, row)
}

func mapNodeSync(row db.ListTemplateNodeSyncRowsRow) NodeSyncInfo {
	return NodeSyncInfo{
		NodeID:   row.NodeID,
		NodeName: row.NodeName,
		Status:   templateSyncStateToJSON(row.Status),
		SyncedAt: row.SyncedAt,
	}
}

func (s *Service) mapTemplateRow(ctx context.Context, row db.Template) (Data, *common.ServiceError) {
	syncRows, err := s.q.ListTemplateNodeSyncRows(ctx, row.ID)
	if err != nil {
		return Data{}, common.Err("Failed to fetch template", "FETCH_ERROR")
	}
	nodeSync := make([]NodeSyncInfo, 0, len(syncRows))
	for _, ns := range syncRows {
		nodeSync = append(nodeSync, mapNodeSync(ns))
	}
	data := mapTemplate(row, nodeSync)
	servers, err := s.q.CountServersUsingTemplate(ctx, &row.ID)
	if err != nil {
		return Data{}, common.Err("Failed to fetch template", "FETCH_ERROR")
	}
	groups, err := s.q.CountGroupsUsingTemplate(ctx, row.ID)
	if err != nil {
		return Data{}, common.Err("Failed to fetch template", "FETCH_ERROR")
	}
	data.UsageCount = &UsageCount{Servers: servers, Groups: groups}
	return data, nil
}

// Create inserts a template and its on-disk directory.
func (s *Service) Create(ctx context.Context, input CreateInput) (Data, *common.ServiceError) {
	if err := s.validateCreate(input); err != nil {
		return Data{}, err
	}
	trimmed := stringsTrim(input.Name)
	if existing, e := s.q.FindTemplateByName(ctx, trimmed); e == nil && existing != "" {
		return Data{}, common.Err("Template name already exists", "CONFLICT")
	} else if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return Data{}, common.Err("Failed to create template", "CREATE_ERROR")
	}

	swWire := input.ServerSoftware
	if swWire == "" {
		if input.Type == "proxy" {
			swWire = "velocity"
		} else {
			swWire = "paper"
		}
	}
	catWire := input.Category
	if catWire == "" {
		switch input.Type {
		case "proxy":
			catWire = "proxy"
		case "lobby":
			catWire = "lobby"
		default:
			catWire = "survival"
		}
	}
	mcVersion := input.MinecraftVersion
	if mcVersion == "" {
		mcVersion = input.Version
	}
	if mcVersion == "" {
		mcVersion = "1.21"
	}

	defaultConfigJSON, _ := json.Marshal(input.DefaultConfig)
	allowedJSON := marshalStringSliceJSON(input.AllowedNodeIDs)
	mem := int32(2048)
	if memRaw, ok := input.DefaultConfig["memory"].(float64); ok && memRaw > 0 {
		mem = int32(memRaw)
	}

	id := store.NewID()
	row, err := s.q.CreateTemplate(ctx, db.CreateTemplateParams{
		ID:               id,
		Name:             trimmed,
		Description:      input.Description,
		ServerSoftware:   db.ServerSoftware(mappers.ServerSoftwareToDb(mappers.ServerSoftwareFromJSON(swWire))),
		MinecraftVersion: mcVersion,
		Category:         templateCategoryToDB(templateCategoryFromJSON(catWire)),
		DefaultConfig:    defaultConfigJSON,
		DefaultRam:       mem,
		AllowedNodeIds:   allowedJSON,
	})
	if err != nil {
		return Data{}, common.Err("Failed to create template", "CREATE_ERROR")
	}
	if err := os.MkdirAll(filepath.Join(StorageDir, id), 0o755); err != nil {
		return Data{}, common.Err("Failed to create template", "CREATE_ERROR")
	}
	return mapTemplate(row, nil), nil
}

func (s *Service) validateCreate(input CreateInput) *common.ServiceError {
	if err := ValidateTemplateName(input.Name).ToServiceError("INVALID_NAME"); err != nil {
		return err
	}
	if err := ValidateServerSoftware(input.ServerSoftware).ToServiceError("INVALID_SOFTWARE"); err != nil {
		return err
	}
	if err := ValidateCategory(input.Category).ToServiceError("INVALID_CATEGORY"); err != nil {
		return err
	}
	version := input.MinecraftVersion
	if version == "" {
		version = input.Version
	}
	if err := ValidateMinecraftVersion(version).ToServiceError("INVALID_VERSION"); err != nil {
		return err
	}
	sw := NormalizeServerSoftwareWire(input.ServerSoftware)
	if sw == "" {
		if input.Type == "proxy" {
			sw = "velocity"
		} else {
			sw = "paper"
		}
	}
	cat := NormalizeTemplateCategoryWire(input.Category)
	if cat == "" {
		switch input.Type {
		case "proxy":
			cat = "proxy"
		case "lobby":
			cat = "lobby"
		default:
			cat = "survival"
		}
	}
	if err := ValidateTemplateCompatibility(sw, cat).ToServiceError("INVALID_COMPATIBILITY"); err != nil {
		return err
	}
	if err := ValidateTemplateDefaultConfig(input.DefaultConfig).ToServiceError("INVALID_DEFAULT_CONFIG"); err != nil {
		return err
	}
	return nil
}

// Update patches template metadata.
func (s *Service) Update(ctx context.Context, id string, input UpdateInput) (Data, *common.ServiceError) {
	existing, err := s.q.GetTemplateByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Template not found", "NOT_FOUND")
	}
	if err != nil {
		return Data{}, common.Err("Failed to update template", "UPDATE_ERROR")
	}

	params := db.UpdateTemplateParams{ID: id}
	hasUpdate := false

	if input.Name != nil {
		if err := ValidateTemplateName(*input.Name).ToServiceError("INVALID_NAME"); err != nil {
			return Data{}, err
		}
		trimmed := stringsTrim(*input.Name)
		if conflict, e := s.q.FindTemplateByNameExcludingID(ctx, db.FindTemplateByNameExcludingIDParams{Name: trimmed, ID: id}); e == nil && conflict != "" {
			return Data{}, common.Err("Template name already exists", "CONFLICT")
		} else if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return Data{}, common.Err("Failed to update template", "UPDATE_ERROR")
		}
		params.Name = &trimmed
		hasUpdate = true
	}
	if input.Description != nil {
		params.Description = input.Description
		hasUpdate = true
	}
	if input.ServerSoftware != nil {
		if err := ValidateServerSoftware(*input.ServerSoftware).ToServiceError("INVALID_SOFTWARE"); err != nil {
			return Data{}, err
		}
		sw := NormalizeServerSoftwareWire(*input.ServerSoftware)
		if sw == "" {
			return Data{}, common.Err("Invalid server software", "INVALID_SOFTWARE")
		}
		dbSw := db.ServerSoftware(mappers.ServerSoftwareToDb(mappers.ServerSoftwareFromJSON(sw)))
		params.ServerSoftware = &dbSw
		hasUpdate = true
	}
	if input.Category != nil {
		if err := ValidateCategory(*input.Category).ToServiceError("INVALID_CATEGORY"); err != nil {
			return Data{}, err
		}
		cat := NormalizeTemplateCategoryWire(*input.Category)
		if cat == "" {
			return Data{}, common.Err("Invalid category", "INVALID_CATEGORY")
		}
		dbCat := templateCategoryToDB(templateCategoryFromJSON(cat))
		params.Category = &dbCat
		hasUpdate = true
	}
	if input.MinecraftVersion != nil || input.Version != nil {
		version := ""
		if input.MinecraftVersion != nil {
			version = *input.MinecraftVersion
		} else if input.Version != nil {
			version = *input.Version
		}
		if err := ValidateMinecraftVersion(version).ToServiceError("INVALID_VERSION"); err != nil {
			return Data{}, err
		}
		params.MinecraftVersion = &version
		hasUpdate = true
	}
	if input.DefaultConfig != nil {
		merged := map[string]any{}
		_ = json.Unmarshal(existing.DefaultConfig, &merged)
		for k, v := range input.DefaultConfig {
			merged[k] = v
		}
		if err := ValidateTemplateDefaultConfig(merged).ToServiceError("INVALID_DEFAULT_CONFIG"); err != nil {
			return Data{}, err
		}
		raw, _ := json.Marshal(merged)
		params.DefaultConfig = raw
		if mem, ok := merged["memory"].(float64); ok && mem > 0 {
			m := int32(mem)
			params.DefaultRam = &m
		}
		hasUpdate = true
	}
	if input.SetAllowedNodes {
		params.AllowedNodeIds = marshalStringSliceJSON(input.AllowedNodeIDs)
		hasUpdate = true
	}
	if !hasUpdate {
		return Data{}, common.Err("No updates provided", "NO_UPDATES")
	}

	resolvedSw := string(existing.ServerSoftware)
	if params.ServerSoftware != nil {
		resolvedSw = string(*params.ServerSoftware)
	}
	resolvedCat := string(existing.Category)
	if params.Category != nil {
		resolvedCat = string(*params.Category)
	}
	if err := ValidateTemplateCompatibility(
		mappers.ServerSoftwareToJSON(mappers.ServerSoftwareFromDb(resolvedSw)),
		templateCategoryToJSON(templateCategoryFromDB(resolvedCat)),
	).ToServiceError("INVALID_COMPATIBILITY"); err != nil {
		return Data{}, err
	}

	row, err := s.q.UpdateTemplate(ctx, params)
	if err != nil {
		return Data{}, common.Err("Failed to update template", "UPDATE_ERROR")
	}
	_ = s.q.MarkSyncedTemplateNodeSyncOutdated(ctx, id)
	s.NotifyChanged(id)
	return mapTemplate(row, nil), nil
}

// SetEntryPoint updates the entry point JAR path.
func (s *Service) SetEntryPoint(ctx context.Context, id string, entryPoint *string) (Data, *common.ServiceError) {
	row, err := s.q.GetTemplateByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Template not found", "NOT_FOUND")
	}
	if err != nil {
		return Data{}, common.Err("Failed to update entry point", "UPDATE_ERROR")
	}
	if entryPoint != nil && *entryPoint != "" {
		files := parseFilesJSON(row.Files)
		found := false
		for _, f := range files {
			if f.Path == *entryPoint && !f.IsDirectory {
				found = true
				break
			}
		}
		if !found {
			return Data{}, common.Err("Specified JAR file not found in template", "FILE_NOT_FOUND")
		}
		if len(*entryPoint) < 4 || (*entryPoint)[len(*entryPoint)-4:] != ".jar" {
			return Data{}, common.Err("Entry point must be a JAR file", "INVALID_FILE")
		}
	}
	updated, err := s.q.UpdateTemplateEntryPoint(ctx, db.UpdateTemplateEntryPointParams{ID: id, EntryPointJar: entryPoint})
	if err != nil {
		return Data{}, common.Err("Failed to update entry point", "UPDATE_ERROR")
	}
	_ = s.q.MarkSyncedTemplateNodeSyncOutdated(ctx, id)
	s.NotifyChanged(id)
	return mapTemplate(updated, nil), nil
}

// Delete removes a template from DB, disk and connected nodes.
func (s *Service) Delete(ctx context.Context, id string) *common.ServiceError {
	if _, err := s.q.GetTemplateByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Template not found", "NOT_FOUND")
	} else if err != nil {
		return common.Err("Failed to delete template", "DELETE_ERROR")
	}
	groups, err := s.q.CountGroupsUsingTemplate(ctx, id)
	if err != nil {
		return common.Err("Failed to delete template", "DELETE_ERROR")
	}
	if groups > 0 {
		return common.Err("Template is used by server groups", "TEMPLATE_IN_USE")
	}
	servers, err := s.q.CountServersUsingTemplate(ctx, &id)
	if err != nil {
		return common.Err("Failed to delete template", "DELETE_ERROR")
	}
	if servers > 0 {
		return common.Err("Template is used by servers", "TEMPLATE_IN_USE")
	}
	// Also check standalone servers referencing this template before touching
	// disk or daemon caches (CountServersUsingTemplate only counts GROUP servers).
	if allServers, listErr := s.q.ListServers(ctx, db.ListServersParams{}); listErr == nil {
		for _, srv := range allServers {
			if srv.TemplateID != nil && *srv.TemplateID == id {
				return common.Err("Template is used by servers", "TEMPLATE_IN_USE")
			}
		}
	}

	syncRows, _ := s.q.ListTemplateNodeSyncByTemplateID(ctx, id)

	// Delete the DB row first (enforcing ON DELETE RESTRICT FKs) before
	// destroying disk files or daemon caches.
	if err := s.q.DeleteTemplate(ctx, id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return common.Err("Template is used by servers or groups", "TEMPLATE_IN_USE")
		}
		return common.Err("Failed to delete template", "DELETE_ERROR")
	}

	if IsPathSafe(id, "") {
		if storageAbs, absErr := filepath.Abs(StorageDir); absErr == nil {
			cleanDir := filepath.Clean(filepath.Join(storageAbs, filepath.Base(id)))
			if strings.HasPrefix(cleanDir, storageAbs+string(filepath.Separator)) {
				mu := lockTemplate(id)
				mu.Lock()
				_ = os.RemoveAll(cleanDir)
				mu.Unlock()
			}
		}
	}

	_ = s.q.DeleteTemplateNodeSyncByTemplateID(ctx, id)
	if s.nodes != nil {
		for _, row := range syncRows {
			nodeID := row.NodeID
			s.nodes.RequestNodeControl(ctx, nodeID, controls.DeleteTemplate(id), 0, true)
		}
	}
	return nil
}

func marshalStringSliceJSON(items []string) []byte {
	if items == nil {
		items = []string{}
	}
	raw, _ := json.Marshal(items)
	return raw
}

func stringsTrim(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 {
		c := s[len(s)-1]
		if c != ' ' && c != '\t' {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}

// silence unused import for types package used indirectly
var _ = types.ServerSoftware_SERVER_SOFTWARE_PAPER
