package nodes

// REST response types for /api/nodes. Wire JSON matches the historical
// map[string]any payloads and shared RestNodePanelSnapshot field names.

// RestNodeResources is the resources / allocatedResources block on a node.
type RestNodeResources struct {
	CPU                    float64  `json:"cpu"`
	CPUCores               float64  `json:"cpuCores"`
	Memory                 float64  `json:"memory"`
	Disk                   float64  `json:"disk"`
	CPUWarningThreshold    *float64 `json:"cpuWarningThreshold,omitempty"`
	MemoryWarningThreshold *float64 `json:"memoryWarningThreshold,omitempty"`
	DiskWarningThreshold   *float64 `json:"diskWarningThreshold,omitempty"`
}

// RestAllocatedResources is the allocatedResources block (no warning thresholds).
type RestAllocatedResources struct {
	CPU    float64 `json:"cpu"`
	Memory float64 `json:"memory"`
	Disk   float64 `json:"disk"`
}

// RestNodeHardware mirrors RestNodeHardwareSnapshot / mapHardware output.
type RestNodeHardware struct {
	CPU        RestNodeCPU           `json:"cpu"`
	Memory     RestNodeMemory        `json:"memory"`
	Storage    RestNodeStorage       `json:"storage"`
	System     RestNodeSystem        `json:"system"`
	Network    RestNodeNetwork       `json:"network"`
	Java       []RestNodeJavaInstall `json:"java"`
	DetectedAt string                `json:"detectedAt"`
}

type RestNodeCPU struct {
	Model        string  `json:"model"`
	Cores        float64 `json:"cores"`
	Threads      float64 `json:"threads"`
	Speed        float64 `json:"speed"`
	Architecture string  `json:"architecture"`
}

type RestNodeMemory struct {
	Total     float64  `json:"total"`
	Available float64  `json:"available"`
	Type      *string  `json:"type,omitempty"`
	Speed     *float64 `json:"speed,omitempty"`
}

type RestNodeStorage struct {
	Total     float64 `json:"total"`
	Available float64 `json:"available"`
	Type      *string `json:"type,omitempty"`
	Path      string  `json:"path"`
}

type RestNodeSystem struct {
	OS       string  `json:"os"`
	Kernel   string  `json:"kernel"`
	Hostname string  `json:"hostname"`
	Uptime   float64 `json:"uptime"`
}

type RestNodeNetwork struct {
	Interfaces []RestNodeNetIface `json:"interfaces"`
}

type RestNodeNetIface struct {
	Name       string  `json:"name"`
	IP         string  `json:"ip"`
	MAC        *string `json:"mac,omitempty"`
	IsInternal bool    `json:"isInternal"`
}

type RestNodeJavaInstall struct {
	Version   string `json:"version"`
	Vendor    string `json:"vendor"`
	Path      string `json:"path"`
	IsDefault bool   `json:"isDefault"`
}

// RestNode is the full panel node payload returned by list/get/create/update.
type RestNode struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Hostname   string  `json:"hostname"`
	Status     *string `json:"status"`
	LiveStatus string  `json:"liveStatus"`

	IsDraining     bool    `json:"isDraining"`
	DrainStartedAt *string `json:"drainStartedAt"`
	DrainReason    *string `json:"drainReason"`
	Location       *string `json:"location"`
	Tags           []any   `json:"tags"`

	LastHeartbeat    any    `json:"lastHeartbeat"`
	HeartbeatCount   int    `json:"heartbeatCount"`
	MissedHeartbeats int    `json:"missedHeartbeats"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`

	Resources          RestNodeResources      `json:"resources"`
	AllocatedResources RestAllocatedResources `json:"allocatedResources"`

	MaxAllocatableRam         any     `json:"maxAllocatableRam"`
	MaxAllocatableDisk        any     `json:"maxAllocatableDisk"`
	MaxAllocatableCores       any     `json:"maxAllocatableCores"`
	ReservedRam               float64 `json:"reservedRam"`
	ReservedDisk              float64 `json:"reservedDisk"`
	ReservedCores             float64 `json:"reservedCores"`
	AllowCPUOverallocation    bool    `json:"allowCpuOverallocation"`
	AllowMemoryOverallocation bool    `json:"allowMemoryOverallocation"`

	PortRangeStart float64 `json:"portRangeStart"`
	PortRangeEnd   float64 `json:"portRangeEnd"`
	ReservedPorts  []any   `json:"reservedPorts"`

	IsRegistered   bool  `json:"isRegistered"`
	LastAuthAt     any   `json:"lastAuthAt"`
	AuthFailures   int32 `json:"authFailures"`
	IsLocked       bool  `json:"isLocked"`
	KeyFingerprint any   `json:"keyFingerprint"`
	KeyRotationDue any   `json:"keyRotationDue"`

	IsConnected          bool `json:"isConnected"`
	SessionConnectedAt   any  `json:"sessionConnectedAt"`
	SessionUptimeSeconds any  `json:"sessionUptimeSeconds"`

	RemoteConfig         map[string]any `json:"remoteConfig"`
	RemoteConfigVersion  int32          `json:"remoteConfigVersion"`
	RemoteConfigPushedAt any            `json:"remoteConfigPushedAt"`

	Hardware          *RestNodeHardware `json:"hardware"`
	HardwareUpdatedAt any               `json:"hardwareUpdatedAt,omitempty"`

	Sftp *RestNodeSftp `json:"sftp,omitempty"`
}

// RestNodeSftp is the daemon SFTP listener snapshot from the last heartbeat.
type RestNodeSftp struct {
	Enabled     bool   `json:"enabled"`
	Listening   bool   `json:"listening"`
	Port        int32  `json:"port"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// DrainResult is returned by start/stop drain.
type DrainResult struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Status         any    `json:"status"`
	IsDraining     bool   `json:"isDraining"`
	DrainStartedAt any    `json:"drainStartedAt"`
	DrainReason    any    `json:"drainReason"`
}

// ConnectionsStatusResponse is GET /api/nodes/connections/status.
type ConnectionsStatusResponse struct {
	ConnectedNodeIDs []string                `json:"connectedNodeIds"`
	Connections      []ConnectionStatusEntry `json:"connections"`
	TotalConnected   int                     `json:"totalConnected"`
}

// ConnectionStatusEntry is one connected daemon row.
type ConnectionStatusEntry struct {
	NodeID        string `json:"nodeId"`
	LastHeartbeat string `json:"lastHeartbeat"`
}
