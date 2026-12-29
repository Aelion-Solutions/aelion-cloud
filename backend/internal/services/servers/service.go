package servers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/domain/serverguards"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/netutil"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ports"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type nodePlacementLock struct {
	mu   sync.Mutex
	refs int
}

type Service struct {
	st          *store.Store
	q           *db.Queries
	nodes       *nodes.Manager
	settings    *settings.Service
	provisioner Provisioner
	fleet       FleetNotifier
	topology    TopologySyncer
	publisher   events.Publisher
	templates   TemplateEnsureSynced
	sftpResync  func(ctx context.Context, nodeID string)

	placementMu        sync.Mutex
	nodePlacementLocks map[string]*nodePlacementLock
}

type TemplateEnsureSynced interface {
	EnsureSynced(ctx context.Context, templateID, nodeID string, timeout time.Duration) *common.ServiceError
}

func NewService(st *store.Store, nodeManager *nodes.Manager, settingsSvc *settings.Service, provisioner Provisioner, fleet FleetNotifier, publisher events.Publisher) *Service {
	if provisioner == nil {
		provisioner = NoopProvisioner{}
	}
	if fleet == nil {
		fleet = NopFleetNotifier{}
	}
	if publisher == nil {
		publisher = events.NopPublisher{}
	}
	return &Service{
		st:                 st,
		q:                  st.Queries,
		nodes:              nodeManager,
		settings:           settingsSvc,
		provisioner:        provisioner,
		fleet:              fleet,
		topology:           NopTopologySyncer{},
		publisher:          publisher,
		nodePlacementLocks: make(map[string]*nodePlacementLock),
	}
}

func (s *Service) withNodePlacementLock(nodeID string, fn func()) {
	if nodeID == "" {
		fn()
		return
	}
	s.placementMu.Lock()
	if s.nodePlacementLocks == nil {
		s.nodePlacementLocks = make(map[string]*nodePlacementLock)
	}
	entry := s.nodePlacementLocks[nodeID]
	if entry == nil {
		entry = &nodePlacementLock{}
		s.nodePlacementLocks[nodeID] = entry
	}
	entry.refs++
	s.placementMu.Unlock()

	entry.mu.Lock()
	defer func() {
		entry.mu.Unlock()
		s.placementMu.Lock()
		entry.refs--
		if entry.refs == 0 && s.nodePlacementLocks[nodeID] == entry {
			delete(s.nodePlacementLocks, nodeID)
		}
		s.placementMu.Unlock()
	}()
	fn()
}

func (s *Service) SetTemplateSyncer(t TemplateEnsureSynced) {
	s.templates = t
}

// SetTopologySyncer sets what pushes the backend list to proxies after a
// linked server is deleted.
func (s *Service) SetTopologySyncer(t TopologySyncer) {
	if t == nil {
		t = NopTopologySyncer{}
	}
	s.topology = t
}

func (s *Service) SetSftpResync(fn func(ctx context.Context, nodeID string)) {
	s.sftpResync = fn
}

func (s *Service) resyncSftp(ctx context.Context, nodeID string) {
	if s.sftpResync != nil && nodeID != "" {
		s.sftpResync(ctx, nodeID)
	}
}

func RuntimeFor(m livestatus.RuntimeMap, nodeID string) livestatus.Runtime {
	if rt, ok := m[nodeID]; ok {
		return rt
	}
	return livestatus.Runtime{}
}

type ListFilter struct {
	GroupID *string
	NodeID  *string
	Type    *string
	Status  *string
}

func softwareDbListForType(t types.ServerType) []string {
	switch t {
	case types.ServerType_SERVER_TYPE_PROXY:
		return []string{string(db.ServerSoftwareVELOCITY), string(db.ServerSoftwareBUNGEECORD)}
	case types.ServerType_SERVER_TYPE_JAVA:
		return []string{
			string(db.ServerSoftwarePAPER), string(db.ServerSoftwareSPIGOT), string(db.ServerSoftwareFORGE),
			string(db.ServerSoftwareFABRIC), string(db.ServerSoftwareVANILLA), string(db.ServerSoftwareCUSTOM),
		}
	default:
		// No persisted type column for lobby/game/custom; explicit filter matches nothing.
		return []string{}
	}
}

func (s *Service) List(ctx context.Context, filter ListFilter, ids []string, allAccessible bool) ([]db.Server, error) {
	params := db.ListServersParams{}
	if filter.GroupID != nil && *filter.GroupID != "" {
		params.GroupID = filter.GroupID
	}
	if filter.NodeID != nil && *filter.NodeID != "" {
		params.NodeID = filter.NodeID
	}
	if filter.Status != nil && *filter.Status != "" {
		dbStatus := mappers.ServerStatusToDb(mappers.ServerStatusFromJSON(*filter.Status))
		params.Status = &dbStatus
	}
	if filter.Type != nil && *filter.Type != "" {
		params.SoftwareIn = softwareDbListForType(mappers.ServerTypeFromJSON(*filter.Type))
	}
	if !allAccessible {
		params.Ids = ids
	}
	rows, err := s.q.ListServers(ctx, params)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []db.Server{}
	}
	return rows, nil
}

func (s *Service) GetByIDWithGroup(ctx context.Context, id string) (db.GetServerByIDWithGroupRow, *common.ServiceError) {
	row, err := s.q.GetServerByIDWithGroup(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.GetServerByIDWithGroupRow{}, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return db.GetServerByIDWithGroupRow{}, common.Err(err.Error(), "FETCH_ERROR")
	}
	return row, nil
}

func (s *Service) Defaults(ctx context.Context) (map[string]any, error) {
	settingsMap, err := s.settings.ByCategory(ctx, "servers")
	if err != nil {
		return nil, err
	}
	var overrides SoftwareStartingResourcesMap
	if raw, ok := settingsMap["softwareStartingResources"].(map[string]any); ok {
		overrides = ParseStartingResourcesOverrides(raw)
	}
	settingsMap["softwareStartingResources"] = ResolveSoftwareStartingResourcesMap(overrides)
	return settingsMap, nil
}

type CreateInput struct {
	Name           string
	GroupID        *string
	NodeID         *string
	ManagementType *string // "STANDALONE" | "GROUP"
	Type           *string
	Software       *string
	Version        *string
	ProxyMode      *bool
	Port           *int32
	Memory         *int32
	Disk           *int64
	Cores          *float64
	MaxPlayers     *int32
	TemplateID     *string
	// TemplateRevision is the template version the server is created from. When it is
	// set, the caller brings the files of that version to the node.
	TemplateRevision *int32
	CustomJarURL     *string
	JavaPath         *string
	JvmArgs          []string
	ServerArgs       []string
	Environment      map[string]string
	AutoStart        *bool
	AutoStartOnBoot  *bool
	RestartOnCrash   *bool
	MaxRestarts      *int32
	SkipProvision    bool
}

type resolvedCreateInput struct {
	name            string
	groupID         *string
	nodeID          *string
	managementType  db.ServerManagementType
	software        types.ServerSoftware
	version         string
	proxyMode       bool
	port            *int32
	memory          int32
	disk            int64
	cores           float64
	maxPlayers      int32
	templateID      *string
	templateRev     *int32
	modules         []byte
	customJarURL    *string
	javaPath        string
	jvmArgs         []string
	serverArgs      []string
	environment     map[string]string
	autoStart       bool
	autoStartOnBoot bool
	restartOnCrash  bool
	maxRestarts     int32
}

func resolveCustomJarURL(software types.ServerSoftware, rawPtr *string) (*string, *common.ServiceError) {
	raw := ""
	if rawPtr != nil {
		raw = strings.TrimSpace(*rawPtr)
	}
	if software == types.ServerSoftware_SERVER_SOFTWARE_CUSTOM {
		if raw == "" {
			return nil, common.Err("customJarUrl is required when software is custom", "VALIDATION_ERROR")
		}
		parsed, err := url.Parse(raw)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, common.Err("customJarUrl must use http or https", "VALIDATION_ERROR")
		}
		if err := netutil.ValidatePublicHTTPURL(raw); err != nil {
			return nil, common.Err("customJarUrl must not target private or local network addresses", "VALIDATION_ERROR")
		}
		return &raw, nil
	}
	if raw == "" {
		return nil, nil
	}
	if err := netutil.ValidatePublicHTTPURL(raw); err != nil {
		return nil, common.Err("customJarUrl must not target private or local network addresses", "VALIDATION_ERROR")
	}
	return &raw, nil
}

func resolveCreateResources(
	in CreateInput, software types.ServerSoftware, template *db.GetTemplateDefaultsByIDRow, serverSettings map[string]any,
) (memory int32, disk int64, cores float64, javaPath string, svcErr *common.ServiceError) {
	maxMemory := int32(16384)
	if v, ok := serverSettings["maxMemory"].(int); ok {
		maxMemory = int32(v)
	}
	defaultJavaPath := "java"
	if v, ok := serverSettings["defaultJavaPath"].(string); ok && strings.TrimSpace(v) != "" {
		defaultJavaPath = strings.TrimSpace(v)
	}
	var overrides SoftwareStartingResourcesMap
	if raw, ok := serverSettings["softwareStartingResources"].(map[string]any); ok {
		overrides = ParseStartingResourcesOverrides(raw)
	}
	starting := StartingResourcesForSoftware(software, overrides)

	memory, disk, cores = starting.Memory, starting.Disk, starting.Cores
	if template != nil {
		memory, disk, cores = template.DefaultRam, template.DefaultDisk, template.DefaultCores
	}
	if in.Memory != nil {
		memory = *in.Memory
	}
	if in.Disk != nil {
		disk = *in.Disk
	}
	if in.Cores != nil {
		cores = *in.Cores
	}
	javaPath = defaultJavaPath
	if in.JavaPath != nil && strings.TrimSpace(*in.JavaPath) != "" {
		javaPath = strings.TrimSpace(*in.JavaPath)
	}
	if err := ValidateJavaPath(javaPath, defaultJavaPath); err != nil {
		return 0, 0, 0, "", common.Err(err.Error(), "VALIDATION_ERROR")
	}

	if !isFinite(float64(memory)) || memory < 512 {
		return 0, 0, 0, "", common.Err("Memory must be at least 512 MB", "VALIDATION_ERROR")
	}
	if memory > maxMemory {
		return 0, 0, 0, "", common.Err(fmt.Sprintf("Memory cannot exceed %d MB", maxMemory), "VALIDATION_ERROR")
	}
	return memory, disk, cores, javaPath, nil
}

func (s *Service) resolveCreateInput(ctx context.Context, in CreateInput) (resolvedCreateInput, *common.ServiceError) {
	software := types.ServerSoftware_SERVER_SOFTWARE_PAPER
	if in.Software != nil {
		software = mappers.ServerSoftwareFromJSON(*in.Software)
	} else if in.Type != nil {
		software = serverguards.DefaultSoftwareForServerType(mappers.ServerTypeFromJSON(*in.Type))
	}

	version := ""
	if in.Version != nil {
		version = strings.TrimSpace(*in.Version)
	}
	if version == "" {
		version = serverguards.DefaultVersionForServerSoftware(software)
	}

	var template *db.GetTemplateDefaultsByIDRow
	if in.TemplateID != nil && *in.TemplateID != "" {
		row, err := s.q.GetTemplateDefaultsByID(ctx, *in.TemplateID)
		if errors.Is(err, pgx.ErrNoRows) {
			return resolvedCreateInput{}, common.Err("Template not found", "NOT_FOUND")
		}
		if err != nil {
			return resolvedCreateInput{}, common.Err(err.Error(), "CREATE_ERROR")
		}
		template = &row
	}

	serverSettings, err := s.settings.ByCategory(ctx, "servers")
	if err != nil {
		return resolvedCreateInput{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	memory, disk, cores, javaPath, svcErr := resolveCreateResources(in, software, template, serverSettings)
	if svcErr != nil {
		return resolvedCreateInput{}, svcErr
	}
	customJarURL, svcErr := resolveCustomJarURL(software, in.CustomJarURL)
	if svcErr != nil {
		return resolvedCreateInput{}, svcErr
	}

	managementType := db.ServerManagementTypeSTANDALONE
	if in.ManagementType != nil && *in.ManagementType == "GROUP" {
		managementType = db.ServerManagementTypeGROUP
	}
	jvmArgs := in.JvmArgs
	if jvmArgs == nil {
		jvmArgs = []string{}
	} else if managementType == db.ServerManagementTypeGROUP && len(jvmArgs) == 1 && jvmArgs[0] == "-Xms512M" {
		// Normalize legacy internal scaler default; daemon sets -Xms automatically.
		jvmArgs = []string{}
	}
	if err := ValidateJvmArgs(jvmArgs); err != nil {
		return resolvedCreateInput{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	serverArgs := in.ServerArgs
	if serverArgs == nil {
		if serverguards.IsProxySoftware(software) {
			serverArgs = []string{}
		} else {
			serverArgs = []string{"nogui"}
		}
	}
	if err := ValidateServerArgs(serverArgs); err != nil {
		return resolvedCreateInput{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	environment := in.Environment
	if environment == nil {
		environment = map[string]string{}
	}
	if err := ValidateProcessEnvironment(environment); err != nil {
		return resolvedCreateInput{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	maxPlayers := int32(20)
	if in.MaxPlayers != nil {
		maxPlayers = *in.MaxPlayers
	}
	maxRestarts := int32(3)
	if in.MaxRestarts != nil {
		maxRestarts = *in.MaxRestarts
	}
	var templateRev *int32
	if template != nil {
		rev := template.Revision
		if in.TemplateRevision != nil {
			rev = *in.TemplateRevision
		}
		templateRev = &rev
	}
	// Only group servers stay linked to the template. The others start with a copy of its list.
	var modules []byte
	if template != nil && managementType != db.ServerManagementTypeGROUP {
		modules = template.Modules
	}

	return resolvedCreateInput{
		name:            strings.TrimSpace(in.Name),
		groupID:         in.GroupID,
		nodeID:          in.NodeID,
		managementType:  managementType,
		software:        software,
		version:         version,
		proxyMode:       serverguards.SupportsProxyMode(software) && in.ProxyMode != nil && *in.ProxyMode,
		port:            in.Port,
		memory:          memory,
		disk:            disk,
		cores:           cores,
		maxPlayers:      maxPlayers,
		templateID:      in.TemplateID,
		templateRev:     templateRev,
		modules:         modules,
		customJarURL:    customJarURL,
		javaPath:        javaPath,
		jvmArgs:         jvmArgs,
		serverArgs:      serverArgs,
		environment:     environment,
		autoStart:       in.AutoStart != nil && *in.AutoStart,
		autoStartOnBoot: in.AutoStartOnBoot != nil && *in.AutoStartOnBoot,
		restartOnCrash:  in.RestartOnCrash != nil && *in.RestartOnCrash,
		maxRestarts:     maxRestarts,
	}, nil
}

func isFinite(f float64) bool { return !math.IsInf(f, 0) && !math.IsNaN(f) }

type nodeCapacity struct {
	availableMemory float64
	availableDisk   int64
	availableCores  float64
	bookedMemory    float64
	bookedCores     float64
}

func computeNodeCapacity(r db.GetNodeWithResourcesByIDRow) nodeCapacity {
	effectiveMaxMemory := float64(r.TotalMemoryMb - r.ReservedMemoryMb)
	if r.MaxAllocatableMemoryMb != nil {
		effectiveMaxMemory = float64(*r.MaxAllocatableMemoryMb)
	}
	effectiveMaxDisk := r.TotalDiskMb - r.ReservedDiskMb
	if r.MaxAllocatableDiskMb != nil {
		effectiveMaxDisk = *r.MaxAllocatableDiskMb
	}
	effectiveMaxCores := r.TotalCpuCores - r.ReservedCpuCores
	if r.MaxAllocatableCpuCores != nil {
		effectiveMaxCores = *r.MaxAllocatableCpuCores
	}

	bookedMemory := math.Max(0, effectiveMaxMemory-float64(r.AllocatedMemoryMb))
	bookedCores := math.Max(0, effectiveMaxCores-r.AllocatedCpuCores)

	availableMemory := bookedMemory
	if r.AllowMemoryOverallocation {
		availableMemory = math.Inf(1)
	}
	availableDisk := effectiveMaxDisk - r.AllocatedDiskMb
	if availableDisk < 0 {
		availableDisk = 0
	}
	availableCores := bookedCores
	if r.AllowCpuOverallocation {
		availableCores = math.Inf(1)
	}

	return nodeCapacity{
		availableMemory: availableMemory,
		availableDisk:   availableDisk,
		availableCores:  availableCores,
		bookedMemory:    bookedMemory,
		bookedCores:     bookedCores,
	}
}

func (s *Service) resolveCreateCandidateNodes(ctx context.Context, nodeID *string) ([]db.GetNodeWithResourcesByIDRow, bool, *common.ServiceError) {
	if nodeID != nil && *nodeID != "" {
		row, err := s.q.GetNodeWithResourcesByID(ctx, *nodeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, true, common.Err("Node not found", "NOT_FOUND")
		}
		if err != nil {
			return nil, true, common.Err(err.Error(), "CREATE_ERROR")
		}
		if !s.nodes.IsNodeConnected(*nodeID) {
			return nil, true, common.Err("Node is not online", "NODE_OFFLINE")
		}
		if row.IsDraining {
			return nil, true, common.Err("Node is in draining mode", "NODE_DRAINING")
		}
		return []db.GetNodeWithResourcesByIDRow{row}, true, nil
	}

	connected := s.nodes.ConnectedNodeIDs()
	if len(connected) == 0 {
		return nil, false, common.Err("No online nodes available for auto-selection", "NODE_OFFLINE")
	}
	resourceRows, err := s.q.ListNodesWithResourcesByIDs(ctx, connected)
	if err != nil {
		return nil, false, common.Err(err.Error(), "CREATE_ERROR")
	}
	candidates := make([]db.GetNodeWithResourcesByIDRow, 0, len(resourceRows))
	for _, rr := range resourceRows {
		candidates = append(candidates, db.GetNodeWithResourcesByIDRow{
			IsDraining:                false,
			ID:                        rr.ID,
			NodeID:                    rr.NodeID,
			TotalCpuCores:             rr.TotalCpuCores,
			TotalMemoryMb:             rr.TotalMemoryMb,
			TotalDiskMb:               rr.TotalDiskMb,
			AllocatedCpuCores:         rr.AllocatedCpuCores,
			AllocatedMemoryMb:         rr.AllocatedMemoryMb,
			AllocatedDiskMb:           rr.AllocatedDiskMb,
			MaxAllocatableCpuCores:    rr.MaxAllocatableCpuCores,
			MaxAllocatableMemoryMb:    rr.MaxAllocatableMemoryMb,
			MaxAllocatableDiskMb:      rr.MaxAllocatableDiskMb,
			ReservedCpuCores:          rr.ReservedCpuCores,
			ReservedMemoryMb:          rr.ReservedMemoryMb,
			ReservedDiskMb:            rr.ReservedDiskMb,
			AllowCpuOverallocation:    rr.AllowCpuOverallocation,
			AllowMemoryOverallocation: rr.AllowMemoryOverallocation,
			PortRangeStart:            rr.PortRangeStart,
			PortRangeEnd:              rr.PortRangeEnd,
			ReservedPorts:             rr.ReservedPorts,
		})
	}
	if len(candidates) == 0 {
		return nil, false, common.Err("No online nodes available for auto-selection", "NODE_OFFLINE")
	}
	return candidates, false, nil
}

func (s *Service) validatePlacementCandidateWithQueries(
	ctx context.Context, q *db.Queries, node db.GetNodeWithResourcesByIDRow, capacity nodeCapacity,
	resolved resolvedCreateInput, requestedDisk int64, requestedCores float64, explicitNode bool,
) (int32, bool, *common.ServiceError) {
	failOrSkip := func(msg, code string) (int32, bool, *common.ServiceError) {
		if explicitNode {
			return 0, false, common.Err(msg, code)
		}
		return 0, false, nil
	}
	if float64(resolved.memory) > capacity.availableMemory {
		return failOrSkip(fmt.Sprintf("Insufficient memory: requested %d MB, available %.0f MB", resolved.memory, capacity.availableMemory), "RESOURCE_VALIDATION_FAILED")
	}
	if requestedDisk > capacity.availableDisk {
		return failOrSkip(fmt.Sprintf("Insufficient disk space: requested %d MB, available %d MB", requestedDisk, capacity.availableDisk), "RESOURCE_VALIDATION_FAILED")
	}
	if requestedCores > capacity.availableCores {
		return failOrSkip(fmt.Sprintf("Insufficient CPU cores: requested %.1f, available %.1f", requestedCores, capacity.availableCores), "RESOURCE_VALIDATION_FAILED")
	}

	var port int32
	if resolved.port != nil {
		port = *resolved.port
	} else {
		p, err := ports.FindAvailablePortForNode(ctx, q, node.NodeID)
		if err != nil {
			return failOrSkip("No available ports on this node", "NO_AVAILABLE_PORTS")
		}
		port = p
	}
	if port < node.PortRangeStart || port > node.PortRangeEnd {
		return failOrSkip(fmt.Sprintf("Port %d is outside allowed range (%d-%d)", port, node.PortRangeStart, node.PortRangeEnd), "RESOURCE_VALIDATION_FAILED")
	}
	for _, rp := range common.Int32sFromJSON(node.ReservedPorts) {
		if rp == port {
			return failOrSkip(fmt.Sprintf("Port %d is reserved on this node", port), "RESOURCE_VALIDATION_FAILED")
		}
	}
	if _, err := q.FindServerPortConflictOnNode(ctx, db.FindServerPortConflictOnNodeParams{NodeID: node.NodeID, Port: port}); err == nil {
		return failOrSkip(fmt.Sprintf("Port %d is already in use on this node", port), "RESOURCE_VALIDATION_FAILED")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, common.Err(err.Error(), "CREATE_ERROR")
	}
	return port, true, nil
}

func (s *Service) validatePlacementCandidate(
	ctx context.Context, node db.GetNodeWithResourcesByIDRow, capacity nodeCapacity,
	resolved resolvedCreateInput, requestedDisk int64, requestedCores float64, explicitNode bool,
) (int32, bool, *common.ServiceError) {
	return s.validatePlacementCandidateWithQueries(ctx, s.q, node, capacity, resolved, requestedDisk, requestedCores, explicitNode)
}

func (s *Service) placeAndCreateServerRow(
	ctx context.Context, candidates []db.GetNodeWithResourcesByIDRow,
	resolved resolvedCreateInput, requestedDisk int64, requestedCores float64, explicitNode bool,
) (db.Server, string, *common.ServiceError) {
	type ranked struct {
		node     db.GetNodeWithResourcesByIDRow
		capacity nodeCapacity
	}
	rankedCandidates := make([]ranked, 0, len(candidates))
	for _, node := range candidates {
		rankedCandidates = append(rankedCandidates, ranked{node: node, capacity: computeNodeCapacity(node)})
	}
	sort.SliceStable(rankedCandidates, func(i, j int) bool {
		if rankedCandidates[i].capacity.bookedMemory != rankedCandidates[j].capacity.bookedMemory {
			return rankedCandidates[i].capacity.bookedMemory > rankedCandidates[j].capacity.bookedMemory
		}
		return rankedCandidates[i].capacity.bookedCores > rankedCandidates[j].capacity.bookedCores
	})

	for _, cand := range rankedCandidates {
		var (
			row    db.Server
			ok     bool
			svcErr *common.ServiceError
		)
		s.withNodePlacementLock(cand.node.NodeID, func() {
			freshNode := cand.node
			if latest, err := s.q.GetNodeWithResourcesByID(ctx, cand.node.NodeID); err == nil {
				freshNode = latest
			}
			var port int32
			port, ok, svcErr = s.validatePlacementCandidate(ctx, freshNode, computeNodeCapacity(freshNode), resolved, requestedDisk, requestedCores, explicitNode)
			if svcErr != nil || !ok {
				return
			}
			row, svcErr = s.createServerRowTx(ctx, resolved, freshNode.NodeID, port, requestedDisk, requestedCores, explicitNode)
		})
		if svcErr != nil {
			return db.Server{}, "", svcErr
		}
		if ok {
			return row, cand.node.NodeID, nil
		}
	}
	msg := "No online node has sufficient resources and available ports"
	if explicitNode {
		msg = "No valid placement found on the selected node"
	}
	return db.Server{}, "", common.Err(msg, "RESOURCE_VALIDATION_FAILED")
}

func (s *Service) createServerRowTx(ctx context.Context, resolved resolvedCreateInput, resolvedNodeID string, selectedPort int32, requestedDisk int64, requestedCores float64, explicitNode bool) (db.Server, *common.ServiceError) {
	if s.st == nil || s.st.Pool == nil {
		return db.Server{}, common.Err("database pool unavailable", "CREATE_ERROR")
	}
	tx, err := s.st.Pool.Begin(ctx)
	if err != nil {
		return db.Server{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	// Serialize node capacity/port reservations across panel replicas via row lock.
	if _, err := tx.Exec(ctx, "SELECT id FROM node_resources WHERE node_id = $1 FOR UPDATE", resolvedNodeID); err != nil {
		return db.Server{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	if freshNode, err := qtx.GetNodeWithResourcesByID(ctx, resolvedNodeID); err == nil {
		var ok bool
		var svcErr *common.ServiceError
		selectedPort, ok, svcErr = s.validatePlacementCandidateWithQueries(ctx, qtx, freshNode, computeNodeCapacity(freshNode), resolved, requestedDisk, requestedCores, explicitNode)
		if svcErr != nil {
			return db.Server{}, svcErr
		}
		if !ok {
			return db.Server{}, common.Err("Node no longer has sufficient resources or available ports", "RESOURCE_VALIDATION_FAILED")
		}
	}

	if err := qtx.IncrementNodeAllocatedResources(ctx, db.IncrementNodeAllocatedResourcesParams{
		MemoryDelta: resolved.memory,
		DiskDelta:   requestedDisk,
		CoresDelta:  requestedCores,
		NodeID:      resolvedNodeID,
	}); err != nil {
		return db.Server{}, common.Err(err.Error(), "CREATE_ERROR")
	}

	var diskPtr *int64
	if requestedDisk > 0 {
		diskPtr = &requestedDisk
	}
	javaPath := resolved.javaPath
	persistTemplateID, persistTemplateRev := persistTemplateAssignment(resolved.managementType, resolved.templateID, resolved.templateRev)

	row, err := qtx.CreateServer(ctx, db.CreateServerParams{
		ID:               store.NewID(),
		Name:             resolved.name,
		GroupID:          resolved.groupID,
		NodeID:           resolvedNodeID,
		Software:         mappers.ServerSoftwareToDb(resolved.software),
		Version:          resolved.version,
		CustomJarUrl:     resolved.customJarURL,
		ProxyMode:        resolved.proxyMode,
		ManagementType:   resolved.managementType,
		Port:             selectedPort,
		Memory:           resolved.memory,
		Disk:             diskPtr,
		Cores:            &resolved.cores,
		MaxPlayers:       resolved.maxPlayers,
		TemplateID:       persistTemplateID,
		TemplateRevision: persistTemplateRev,
		JavaPath:         &javaPath,
		JvmArgs:          common.StringsToJSON(resolved.jvmArgs),
		ServerArgs:       common.StringsToJSON(resolved.serverArgs),
		Environment:      common.StringMapToJSON(resolved.environment),
		AutoStart:        resolved.autoStart,
		AutoStartOnBoot:  resolved.autoStartOnBoot,
		RestartOnCrash:   resolved.restartOnCrash,
		MaxRestarts:      resolved.maxRestarts,
		Modules:          resolved.modules,
	})
	if err != nil {
		return db.Server{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	if err := ports.EnsurePrimaryPortAllocation(ctx, qtx, row.ID, resolvedNodeID, selectedPort); err != nil {
		return db.Server{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	if err := tx.Commit(ctx); err != nil {
		return db.Server{}, common.Err(err.Error(), "CREATE_ERROR")
	}
	return row, nil
}

func (s *Service) cleanupFailedCreate(ctx context.Context, serverID, nodeID string) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	s.withNodePlacementLock(nodeID, func() {
		_ = s.q.DeleteServer(cleanupCtx, serverID)
		if s.nodes != nil && nodeID != "" {
			_ = s.nodes.SyncAllocatedResourcesFromServers(cleanupCtx, nodeID, serverID)
		}
	})
}

func (s *Service) Create(ctx context.Context, in CreateInput) (db.Server, *common.ServiceError) {
	if res := common.ValidateName(in.Name, "Name"); !res.Valid {
		return db.Server{}, common.Err(res.Error, "VALIDATION_ERROR")
	}

	resolved, svcErr := s.resolveCreateInput(ctx, in)
	if svcErr != nil {
		return db.Server{}, svcErr
	}

	if _, err := s.q.FindServerIDByName(ctx, resolved.name); err == nil {
		return db.Server{}, common.Err("Server name already exists", "CONFLICT")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		applog.With("server").Error("server create name lookup failed", "error", err)
		return db.Server{}, common.Err("Failed to create server", "CREATE_ERROR")
	}

	candidates, explicitNode, svcErr := s.resolveCreateCandidateNodes(ctx, resolved.nodeID)
	if svcErr != nil {
		return db.Server{}, svcErr
	}
	requestedDisk := max(resolved.disk, 0)
	requestedCores := math.Max(resolved.cores, 0)

	row, resolvedNodeID, svcErr := s.placeAndCreateServerRow(ctx, candidates, resolved, requestedDisk, requestedCores, explicitNode)
	if svcErr != nil {
		return db.Server{}, svcErr
	}

	seedTemplateID := resolved.templateID
	if seedTemplateID != nil && *seedTemplateID != "" && s.templates != nil && in.TemplateRevision == nil {
		if syncErr := s.templates.EnsureSynced(ctx, *seedTemplateID, resolvedNodeID, 0); syncErr != nil {
			s.cleanupFailedCreate(ctx, row.ID, resolvedNodeID)
			return db.Server{}, syncErr
		}
	}

	if !in.SkipProvision {
		if provErr := s.provisioner.StartProvision(ctx, row.ID, seedTemplateID); provErr != nil {
			s.cleanupFailedCreate(ctx, row.ID, resolvedNodeID)
			return db.Server{}, common.Err("Failed to start server provisioning: "+provErr.Error(), "PROVISION_ERROR")
		}
		s.publisher.PublishServerCreated(row.ID)
	}

	s.fleet.PushFleetNotify(ctx, FleetNotifyEvent{
		ID:      row.ID,
		Name:    row.Name,
		Status:  mappers.ServerStatusToJSON(mappers.ServerStatusFromDb(string(row.Status))),
		GroupID: row.GroupID,
		OwnerID: row.OwnerID,
	})
	s.resyncSftp(ctx, resolvedNodeID)
	return row, nil
}

func persistTemplateAssignment(managementType db.ServerManagementType, templateID *string, templateRev *int32) (*string, *int32) {
	if managementType != db.ServerManagementTypeGROUP {
		return nil, nil
	}
	return templateID, templateRev
}

func (s *Service) StartProvision(ctx context.Context, serverID string) error {
	return s.StartProvisionFrom(ctx, serverID, nil)
}

// StartProvisionFrom provisions a server from another template cached on its node,
// such as a saved revision. A nil seedTemplateID uses the server's own template.
func (s *Service) StartProvisionFrom(ctx context.Context, serverID string, seedTemplateID *string) error {
	if s.provisioner == nil {
		return nil
	}
	return s.provisioner.StartProvision(ctx, serverID, seedTemplateID)
}

func (s *Service) PublishCreated(serverID string) {
	s.publisher.PublishServerCreated(serverID)
}

type UpdateInput struct {
	Name            *string
	GroupIDSet      bool
	GroupID         *string
	ProxyMode       *bool
	Memory          *int32
	Disk            *int64
	Cores           *float64
	MaxPlayers      *int32
	AutoStart       *bool
	AutoStartOnBoot *bool
	RestartOnCrash  *bool
	MaxRestarts     *int32
	JvmArgs         []string
	ServerArgs      []string
	Environment     map[string]string
}

func (s *Service) Update(ctx context.Context, serverID string, in UpdateInput) (db.Server, *common.ServiceError) {
	existing, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Server{}, common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return db.Server{}, common.Err(err.Error(), "UPDATE_ERROR")
	}

	name := existing.Name
	if in.Name != nil {
		name = *in.Name
	}
	groupID := existing.GroupID
	if in.GroupIDSet {
		return db.Server{}, common.Err(
			"Standalone servers cannot be assigned to groups; use tags for organization",
			"GROUP_ASSIGN_REMOVED",
		)
	}
	proxyMode := existing.ProxyMode
	if in.ProxyMode != nil && serverguards.SupportsProxyMode(mappers.ServerSoftwareFromDb(string(existing.Software))) {
		proxyMode = *in.ProxyMode
	}
	memory := existing.Memory
	if in.Memory != nil {
		memory = *in.Memory
	}
	disk := existing.Disk
	if in.Disk != nil {
		disk = in.Disk
	}
	cores := existing.Cores
	if in.Cores != nil {
		cores = in.Cores
	}
	maxPlayers := existing.MaxPlayers
	if in.MaxPlayers != nil {
		maxPlayers = *in.MaxPlayers
	}
	autoStart := existing.AutoStart
	if in.AutoStart != nil {
		autoStart = *in.AutoStart
	}
	autoStartOnBoot := existing.AutoStartOnBoot
	if in.AutoStartOnBoot != nil {
		autoStartOnBoot = *in.AutoStartOnBoot
	}
	restartOnCrash := existing.RestartOnCrash
	if in.RestartOnCrash != nil {
		restartOnCrash = *in.RestartOnCrash
	}
	maxRestarts := existing.MaxRestarts
	if in.MaxRestarts != nil {
		maxRestarts = *in.MaxRestarts
	}
	jvmArgs := existing.JvmArgs
	if in.JvmArgs != nil {
		candidate := normalizeLegacyUpdateJvmArgs(common.StringsFromJSON(existing.JvmArgs), in.JvmArgs)
		if err := ValidateJvmArgs(candidate); err != nil {
			return db.Server{}, common.Err(err.Error(), "VALIDATION_ERROR")
		}
		jvmArgs = common.StringsToJSON(candidate)
	}
	serverArgs := existing.ServerArgs
	if in.ServerArgs != nil {
		if err := ValidateServerArgs(in.ServerArgs); err != nil {
			return db.Server{}, common.Err(err.Error(), "VALIDATION_ERROR")
		}
		serverArgs = common.StringsToJSON(in.ServerArgs)
	}
	environment := existing.Environment
	if in.Environment != nil {
		if err := ValidateProcessEnvironment(in.Environment); err != nil {
			return db.Server{}, common.Err(err.Error(), "VALIDATION_ERROR")
		}
		environment = common.StringMapToJSON(in.Environment)
	}

	changed := in.Name != nil || in.GroupIDSet || in.ProxyMode != nil || in.Memory != nil ||
		in.Disk != nil || in.Cores != nil || in.MaxPlayers != nil || in.AutoStart != nil ||
		in.AutoStartOnBoot != nil || in.RestartOnCrash != nil || in.MaxRestarts != nil ||
		in.JvmArgs != nil || in.ServerArgs != nil || in.Environment != nil

	if !changed {
		return db.Server{}, common.Err("No updates provided", "NO_UPDATES")
	}

	resourcesChanged := in.Memory != nil || in.Disk != nil || in.Cores != nil
	var (
		updated db.Server
		updErr  *common.ServiceError
	)
	runUpdate := func() {
		if resourcesChanged && existing.NodeID != "" {
			if capErr := s.validateResourceUpdateCapacity(ctx, existing, memory, disk, cores); capErr != nil {
				updErr = capErr
				return
			}
		}
		row, err := s.q.UpdateServerRow(ctx, db.UpdateServerRowParams{
			ID:              serverID,
			Name:            name,
			GroupID:         groupID,
			ProxyMode:       proxyMode,
			Memory:          memory,
			Disk:            disk,
			Cores:           cores,
			MaxPlayers:      maxPlayers,
			AutoStart:       autoStart,
			AutoStartOnBoot: autoStartOnBoot,
			RestartOnCrash:  restartOnCrash,
			MaxRestarts:     maxRestarts,
			JvmArgs:         jvmArgs,
			ServerArgs:      serverArgs,
			Environment:     environment,
		})
		if err != nil {
			updErr = common.Err(err.Error(), "UPDATE_ERROR")
			return
		}
		updated = row
		if resourcesChanged && existing.NodeID != "" && s.nodes != nil {
			if err := s.nodes.SyncAllocatedResourcesFromServers(ctx, existing.NodeID, ""); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				updErr = common.Err(err.Error(), "UPDATE_ERROR")
				return
			}
		}
	}
	if resourcesChanged && existing.NodeID != "" {
		s.withNodePlacementLock(existing.NodeID, runUpdate)
	} else {
		runUpdate()
	}
	if updErr != nil {
		return db.Server{}, updErr
	}
	s.publisher.PublishServerUpdated(updated.ID)
	if in.Name != nil && *in.Name != existing.Name {
		s.resyncSftp(ctx, existing.NodeID)
	}
	return updated, nil
}

func (s *Service) validateResourceUpdateCapacity(ctx context.Context, existing db.Server, newMemory int32, newDisk *int64, newCores *float64) *common.ServiceError {
	nodeRes, err := s.q.GetNodeWithResourcesByID(ctx, existing.NodeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return common.Err(err.Error(), "UPDATE_ERROR")
	}
	cap := computeNodeCapacity(nodeRes)
	memDelta := int64(newMemory) - int64(existing.Memory)
	if memDelta > 0 && float64(memDelta) > cap.availableMemory {
		return common.Err(
			fmt.Sprintf("Insufficient memory: additional %d MB requested, available %.0f MB", memDelta, cap.availableMemory),
			"RESOURCE_VALIDATION_FAILED",
		)
	}
	var oldDiskVal, newDiskVal int64
	if existing.Disk != nil {
		oldDiskVal = *existing.Disk
	}
	if newDisk != nil {
		newDiskVal = *newDisk
	}
	diskDelta := newDiskVal - oldDiskVal
	if diskDelta > 0 && diskDelta > cap.availableDisk {
		return common.Err(
			fmt.Sprintf("Insufficient disk space: additional %d MB requested, available %d MB", diskDelta, cap.availableDisk),
			"RESOURCE_VALIDATION_FAILED",
		)
	}
	var oldCoresVal, newCoresVal float64
	if existing.Cores != nil {
		oldCoresVal = *existing.Cores
	}
	if newCores != nil {
		newCoresVal = *newCores
	}
	coresDelta := newCoresVal - oldCoresVal
	if coresDelta > 0 && coresDelta > cap.availableCores {
		return common.Err(
			fmt.Sprintf("Insufficient CPU cores: additional %.1f requested, available %.1f", coresDelta, cap.availableCores),
			"RESOURCE_VALIDATION_FAILED",
		)
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, serverID string, force bool) *common.ServiceError {
	existing, err := s.q.GetServerByID(ctx, serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Server not found", "NOT_FOUND")
	}
	if err != nil {
		return common.Err(err.Error(), "DELETE_ERROR")
	}

	runtime := RuntimeFor(BuildRuntimeMap(s.nodes), existing.NodeID)
	liveStatusEnum := livestatus.Compute(livestatus.Input{
		ServerID:           existing.ID,
		NodeID:             existing.NodeID,
		DesiredStatus:      string(existing.Status),
		NodeConnected:      runtime.NodeConnected,
		RunningServerIDs:   runtime.RunningServerIDs,
		HeartbeatCount:     runtime.HeartbeatCount,
		NodeReconnectAgeMs: runtime.NodeReconnectAgeMs,
	})
	canDeleteWithoutForce := liveStatusEnum == types.ServerStatus_SERVER_STATUS_STOPPED || existing.Status == db.ServerStatusERROR

	if !canDeleteWithoutForce && !force {
		return common.Err("Server must be stopped before deletion", "SERVER_RUNNING")
	}

	// Deleting the row also deletes its proxy links, so read them first.
	proxyLinks, err := s.q.ListParentsOfServer(ctx, serverID)
	if err != nil {
		return common.Err(err.Error(), "DELETE_ERROR")
	}

	if existing.NodeID != "" {
		if force {
			// Best-effort cleanup; the daemon will stop a running process if needed.
			result := s.nodes.RequestNodeControl(ctx, existing.NodeID, controls.DeleteServer(existing.ID), 30*time.Second, true)
			// The node is alive on another panel that didn't answer. Without its
			// row, the server would run on until an orphan sweep kills it.
			if result == nil && s.nodes.IsHeldByPeer(ctx, existing.NodeID) {
				return common.Err("Node is connected to another panel that did not answer; try again", "DELETE_NODE_UNAVAILABLE")
			}
		} else {
			result := s.nodes.RequestNodeControl(ctx, existing.NodeID, controls.DeleteServer(existing.ID), 30*time.Second, true)
			if result == nil {
				return common.Err("Node is unreachable; cannot delete server data", "DELETE_NODE_UNAVAILABLE")
			}
			if !result.Success {
				return common.Err(result.Error, "DELETE_NODE_ERROR")
			}
		}
	}

	if err := s.q.DeleteServer(ctx, serverID); err != nil {
		return common.Err(err.Error(), "DELETE_ERROR")
	}

	// The sync on stop still lists the server, so proxies need another one now
	// that it is gone.
	for _, link := range proxyLinks {
		go s.topology.SyncProxyBackends(context.Background(), link.ParentID)
	}

	if err := s.nodes.SyncAllocatedResourcesFromServers(ctx, existing.NodeID, serverID); err != nil {
		return common.Err(err.Error(), "DELETE_ERROR")
	}

	s.publisher.PublishServerDeleted(serverID)

	s.resyncSftp(ctx, existing.NodeID)

	s.fleet.PushFleetNotify(ctx, FleetNotifyEvent{
		ID:      serverID,
		Name:    existing.Name,
		Status:  "removed",
		GroupID: existing.GroupID,
		OwnerID: existing.OwnerID,
	})

	return nil
}

type Member struct {
	ID        string `json:"id"`
	ServerID  string `json:"serverId"`
	UserID    string `json:"userId"`
	Level     string `json:"level"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func (s *Service) ListMembers(ctx context.Context, serverID string) ([]Member, error) {
	rows, err := s.q.ListServerMembersWithUser(ctx, serverID)
	if err != nil {
		return nil, err
	}
	out := make([]Member, 0, len(rows))
	for _, row := range rows {
		out = append(out, Member{
			ID:        row.ID,
			ServerID:  row.ServerID,
			UserID:    row.UserID,
			Level:     mappers.ServerAccessLevelToJSON(mappers.ServerAccessLevelFromDb(string(row.Level))),
			Username:  row.Username,
			Email:     row.Email,
			CreatedAt: common.ISO(row.CreatedAt),
			UpdatedAt: common.ISO(row.UpdatedAt),
		})
	}
	return out, nil
}
