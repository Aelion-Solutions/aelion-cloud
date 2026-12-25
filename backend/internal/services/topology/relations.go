// relations.go ports backend/services/topology/relations.ts: server
// topology (proxy parent -> backend child relations) CRUD.
//
// Scope note (phase 3c): validateProxyServerId, extractProxyConfig and the
// group-serverConfig plumbing (ensureChildLinkedToGroupProxy) are
// groups-domain concerns and out of scope here.
package topology

import (
	"context"
	"regexp"
	"strings"
	"time"

	apicommon "github.com/Aelion-Solutions/aelion-cloud/backend/internal/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// idOrNew keeps the existing relation's id on update (Prisma upsert
// semantics), or mints a new id for create.
func idOrNew(hasExisting bool, existingID string) string {
	if hasExisting {
		return existingID
	}
	return store.NewID()
}

// Relation ports ServerRelationData (the REST-shaped relation row).
type Relation struct {
	ID                      string
	ParentID                string
	ChildID                 string
	Role                    string // wire ("backend" | "lobby" | "try")
	ConfigName              *string
	RegistryName            string
	AddressOverride         *string
	Address                 string
	ChildName               string
	ChildStatus             string // wire server status
	ParentName              string
	ChildGroupID            *string
	ChildPlayerDistribution string
	ChildMaxPlayers         int32
	ChildCurrentPlayers     int32
	CreatedAt               time.Time
}

// ProxyRelationEdge ports the compact parent->child edge shape.
type ProxyRelationEdge struct {
	ParentID   string
	ChildID    string
	ParentName string
}

var backendNameCleanupRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)
var leadingTrailingUnderscoreRe = regexp.MustCompile(`^_+|_+$`)

// SanitizeBackendName ports sanitizeBackendName.
func SanitizeBackendName(name string) string {
	cleaned := backendNameCleanupRe.ReplaceAllString(strings.TrimSpace(name), "_")
	cleaned = leadingTrailingUnderscoreRe.ReplaceAllString(cleaned, "")
	if cleaned == "" {
		return "server"
	}
	return cleaned
}

// normalizeRole ports normalizeRole (unknown/UNSPECIFIED -> "backend").
func normalizeRole(role *string) string {
	if role == nil {
		return "backend"
	}
	fromWire := mappers.ProxyRelationRoleFromJSON(*role)
	if fromWire != 0 { // PROXY_RELATION_ROLE_UNSPECIFIED == 0
		return mappers.ProxyRelationRoleToJSON(fromWire)
	}
	return mappers.ProxyRelationRoleToJSON(mappers.ProxyRelationRoleFromDb(*role))
}

// normalizeConfigName ports normalizeConfigName. The returned bool mirrors
// the TS undefined/null/value tri-state: (nil, false) = leave unchanged,
// (nil, true) = explicit clear, (&v, true) = explicit value.
func normalizeConfigName(value apicommon.OptionalString) (*string, bool) {
	if !value.Set {
		return nil, false
	}
	if value.Value == nil {
		return nil, true
	}
	trimmed := strings.TrimSpace(*value.Value)
	if trimmed == "" {
		return nil, true
	}
	sanitized := SanitizeBackendName(trimmed)
	return &sanitized, true
}

// DeriveAddress ports deriveAddress.
func DeriveAddress(hostname string, port int32, override *string) string {
	if override != nil && strings.TrimSpace(*override) != "" {
		return strings.TrimSpace(*override)
	}
	host := strings.TrimSpace(hostname)
	if host == "" || strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	return host + ":" + itoa(port)
}

func itoa(n int32) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// ResolveRegistryName ports resolveRegistryName.
func ResolveRegistryName(configName *string, childName string) string {
	if configName != nil && strings.TrimSpace(*configName) != "" {
		return SanitizeBackendName(*configName)
	}
	return SanitizeBackendName(childName)
}

func mapChildRow(
	id, parentID, childID string,
	role db.ProxyRelationRole,
	configName, addressOverride *string,
	createdAt time.Time,
	parentName, childName string,
	childStatus db.ServerStatus,
	childPort int32,
	childHostname string,
	childGroupID *string,
	childMaxPlayers, childCurrentPlayers int32,
	childPlayerDistribution *db.PlayerDistributionStrategy,
) Relation {
	roleJSON := mappers.ProxyRelationRoleToJSON(mappers.ProxyRelationRoleFromDb(string(role)))
	dist := ""
	if childPlayerDistribution != nil {
		dist = mappers.PlayerDistributionStrategyToJSON(
			mappers.PlayerDistributionStrategyFromDb(string(*childPlayerDistribution)),
		)
	}
	return Relation{
		ID:                      id,
		ParentID:                parentID,
		ChildID:                 childID,
		Role:                    roleJSON,
		ConfigName:              configName,
		RegistryName:            ResolveRegistryName(configName, childName),
		AddressOverride:         addressOverride,
		Address:                 DeriveAddress(childHostname, childPort, addressOverride),
		ChildName:               childName,
		ChildStatus:             mappers.ServerStatusToJSON(mappers.ServerStatusFromDb(string(childStatus))),
		ParentName:              parentName,
		ChildGroupID:            childGroupID,
		ChildPlayerDistribution: dist,
		ChildMaxPlayers:         childMaxPlayers,
		ChildCurrentPlayers:     childCurrentPlayers,
		CreatedAt:               createdAt,
	}
}

func mapRelationRow(r db.ListChildrenOfProxyRow) Relation {
	return mapChildRow(
		r.ID, r.ParentID, r.ChildID, r.Role, r.ConfigName, r.AddressOverride, r.CreatedAt,
		r.ParentName, r.ChildName, r.ChildStatus, r.ChildPort, r.ChildHostname,
		r.ChildGroupID, r.ChildMaxPlayers, r.ChildCurrentPlayers, r.ChildPlayerDistribution,
	)
}

func (s *Service) listServerRelations(
	ctx context.Context, serverID, notFoundMsg, logOp, fetchErrMsg string,
	query func(context.Context, string) ([]db.ListChildrenOfProxyRow, error),
) ([]Relation, *common.ServiceError) {
	if _, err := s.q.GetServerByID(ctx, serverID); err != nil {
		return nil, common.Err(notFoundMsg, "NOT_FOUND")
	}
	rows, err := query(ctx, serverID)
	if err != nil {
		s.log.Error(logOp, "error", err)
		return nil, common.Err(fetchErrMsg, "FETCH_ERROR")
	}
	out := make([]Relation, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapRelationRow(r))
	}
	return out, nil
}

// ListChildrenOfProxy ports listChildrenOfProxy.
func (s *Service) ListChildrenOfProxy(ctx context.Context, parentID string) ([]Relation, *common.ServiceError) {
	return s.listServerRelations(ctx, parentID, "Proxy server not found", "listChildrenOfProxy error", "Failed to list proxy children", s.q.ListChildrenOfProxy)
}

// ListParentsOfServer ports listParentsOfServer.
func (s *Service) ListParentsOfServer(ctx context.Context, childID string) ([]Relation, *common.ServiceError) {
	return s.listServerRelations(ctx, childID, "Server not found", "listParentsOfServer error", "Failed to list server parents", func(ctx context.Context, id string) ([]db.ListChildrenOfProxyRow, error) {
		rows, err := s.q.ListParentsOfServer(ctx, id)
		if err != nil {
			return nil, err
		}
		out := make([]db.ListChildrenOfProxyRow, len(rows))
		for i, r := range rows {
			out[i] = db.ListChildrenOfProxyRow(r)
		}
		return out, nil
	})
}

// ListProxyRelationEdges ports listProxyRelationEdges.
func (s *Service) ListProxyRelationEdges(ctx context.Context) ([]ProxyRelationEdge, *common.ServiceError) {
	rows, err := s.q.ListProxyRelationEdges(ctx)
	if err != nil {
		s.log.Error("listProxyRelationEdges error", "error", err)
		return nil, common.Err("Failed to list proxy relations", "FETCH_ERROR")
	}
	out := make([]ProxyRelationEdge, 0, len(rows))
	for _, r := range rows {
		out = append(out, ProxyRelationEdge{ParentID: r.ParentID, ChildID: r.ChildID, ParentName: r.ParentName})
	}
	return out, nil
}

// assertSingleProxyParent ports assertSingleProxyParent.
func (s *Service) assertSingleProxyParent(ctx context.Context, parentID, childID string) *common.ServiceError {
	other, err := s.q.FindOtherProxyParentForChild(ctx, db.FindOtherProxyParentForChildParams{ChildID: childID, ParentID: parentID})
	if err != nil {
		return nil // no other parent (pgx.ErrNoRows) -> fine
	}
	return common.Err(`Server is already attached to proxy "`+other.ParentName+`"`, "ALREADY_ATTACHED")
}

// assertUniqueRegistryName ports assertUniqueRegistryName.
func (s *Service) assertUniqueRegistryName(ctx context.Context, parentID, childID, registryName string) *common.ServiceError {
	siblings, err := s.q.ListSiblingRelations(ctx, db.ListSiblingRelationsParams{ParentID: parentID, ChildID: childID})
	if err != nil {
		return common.Err("Failed to validate config name", "FETCH_ERROR")
	}
	lower := strings.ToLower(registryName)
	for _, sib := range siblings {
		siblingName := ResolveRegistryName(sib.ConfigName, sib.ChildName)
		if strings.ToLower(siblingName) == lower {
			return common.Err(`Config name "`+registryName+`" is already used by another backend on this proxy`, "CONFIG_NAME_CLASH")
		}
	}
	return nil
}

// UpsertRelationInput ports UpsertRelationInput.
type UpsertRelationInput struct {
	ParentID        string
	ChildID         string
	Role            *string // nil = keep existing / default on create
	ConfigName      apicommon.OptionalString
	AddressOverride apicommon.OptionalString
}

// UpsertRelation ports upsertRelation.
func (s *Service) UpsertRelation(ctx context.Context, input UpsertRelationInput) (Relation, *common.ServiceError) {
	if input.ParentID == input.ChildID {
		return Relation{}, common.Err("Parent and child must be different servers", "INVALID_RELATION")
	}

	parent, err := s.q.GetServerByID(ctx, input.ParentID)
	if err != nil {
		return Relation{}, common.Err("Parent (proxy) server not found", "NOT_FOUND")
	}
	child, err := s.q.GetServerByID(ctx, input.ChildID)
	if err != nil {
		return Relation{}, common.Err("Child server not found", "NOT_FOUND")
	}

	parentSoftware := mappers.ServerSoftwareFromDb(string(parent.Software))
	if !serverguards.IsProxySoftware(parentSoftware) {
		return Relation{}, common.Err(`Parent "`+parent.Name+`" must be proxy software`, "INVALID_PROXY")
	}

	if svcErr := s.assertSingleProxyParent(ctx, input.ParentID, input.ChildID); svcErr != nil {
		return Relation{}, svcErr
	}

	existing, existErr := s.q.GetServerRelation(ctx, db.GetServerRelationParams{ParentID: input.ParentID, ChildID: input.ChildID})
	hasExisting := existErr == nil

	role := normalizeRole(input.Role)
	if input.Role == nil && hasExisting {
		existingRole := string(existing.Role)
		role = normalizeRole(&existingRole)
	}

	nextConfigName, configChanged := normalizeConfigName(input.ConfigName)
	if !configChanged && hasExisting {
		nextConfigName = existing.ConfigName
	}

	registryName := ResolveRegistryName(nextConfigName, child.Name)

	if svcErr := s.assertUniqueRegistryName(ctx, input.ParentID, input.ChildID, registryName); svcErr != nil {
		return Relation{}, svcErr
	}

	var addressOverride *string
	if input.AddressOverride.Set {
		if input.AddressOverride.Value != nil {
			trimmed := strings.TrimSpace(*input.AddressOverride.Value)
			if trimmed != "" {
				addressOverride = &trimmed
			}
		}
	} else if hasExisting {
		addressOverride = existing.AddressOverride
	}

	row, err := s.q.UpsertServerRelation(ctx, db.UpsertServerRelationParams{
		ID:              idOrNew(hasExisting, existing.ID),
		ParentID:        input.ParentID,
		ChildID:         input.ChildID,
		Role:            mappers.ProxyRelationRoleToDb(mappers.ProxyRelationRoleFromJSON(role)),
		ConfigName:      nextConfigName,
		AddressOverride: addressOverride,
	})
	if err != nil {
		s.log.Error("upsertRelation error", "error", err)
		return Relation{}, common.Err("Failed to upsert server relation", "UPSERT_ERROR")
	}

	childHostname := ""
	if node, nodeErr := s.q.GetNodeByID(ctx, child.NodeID); nodeErr == nil {
		childHostname = node.Hostname
	}

	var dist *db.PlayerDistributionStrategy
	if child.GroupID != nil && strings.TrimSpace(*child.GroupID) != "" {
		if group, gErr := s.q.GetServerGroupByID(ctx, *child.GroupID); gErr == nil {
			d := group.PlayerDistribution
			dist = &d
		}
	}

	return mapChildRow(
		row.ID, row.ParentID, row.ChildID, row.Role, row.ConfigName, row.AddressOverride, row.CreatedAt,
		parent.Name, child.Name, child.Status, child.Port, childHostname,
		child.GroupID, child.MaxPlayers, child.CurrentPlayers, dist,
	), nil
}

// RemoveRelation ports removeRelation.
func (s *Service) RemoveRelation(ctx context.Context, parentID, childID string) (bool, *common.ServiceError) {
	rows, err := s.q.DeleteServerRelation(ctx, db.DeleteServerRelationParams{ParentID: parentID, ChildID: childID})
	if err != nil {
		s.log.Error("removeRelation error", "error", err)
		return false, common.Err("Failed to remove server relation", "DELETE_ERROR")
	}
	return rows > 0, nil
}

// RemoveRelationsForChild ports removeRelationsForChild.
func (s *Service) RemoveRelationsForChild(ctx context.Context, childID string) ([]string, error) {
	return s.q.DeleteServerRelationsForChild(ctx, childID)
}
