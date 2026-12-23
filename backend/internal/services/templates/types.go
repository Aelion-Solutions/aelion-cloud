// types.go ports backend/services/templates/types.ts REST shapes.
package templates

import "time"

// Data is the REST template object returned by list/get endpoints.
type Data struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	Description      *string        `json:"description"`
	ServerSoftware   string         `json:"serverSoftware"`
	MinecraftVersion string         `json:"minecraftVersion"`
	Category         string         `json:"category"`
	Type             string         `json:"type"`
	Version          string         `json:"version"`
	EntryPointJar    *string        `json:"entryPointJar"`
	TotalSize        int64          `json:"totalSize"`
	FileCount        int            `json:"fileCount"`
	Checksum         *string        `json:"checksum"`
	Revision         int32          `json:"revision"`
	CreatedAt        time.Time      `json:"createdAt"`
	UpdatedAt        time.Time      `json:"updatedAt"`
	UsageCount       *UsageCount    `json:"usageCount,omitempty"`
	NodeSync         []NodeSyncInfo `json:"nodeSync,omitempty"`
	AllowedNodeIDs   []string       `json:"allowedNodeIds,omitempty"`
	DefaultConfig    map[string]any `json:"defaultConfig,omitempty"`
}

// UsageCount tracks template references.
type UsageCount struct {
	Servers int64 `json:"servers"`
	Groups  int64 `json:"groups"`
}

// NodeSyncInfo is per-node sync metadata on a template.
type NodeSyncInfo struct {
	NodeID   string     `json:"nodeId"`
	NodeName string     `json:"nodeName"`
	Status   string     `json:"status"`
	SyncedAt *time.Time `json:"syncedAt"`
}

// CreateInput ports CreateTemplateInput.
type CreateInput struct {
	Name             string
	Description      *string
	ServerSoftware   string
	MinecraftVersion string
	Category         string
	Type             string
	Version          string
	AllowedNodeIDs   []string
	DefaultConfig    map[string]any
}

// UpdateInput ports UpdateTemplateInput.
type UpdateInput struct {
	Name             *string
	Description      *string
	ServerSoftware   *string
	MinecraftVersion *string
	Category         *string
	Type             *string
	Version          *string
	AllowedNodeIDs   []string
	DefaultConfig    map[string]any
	SetAllowedNodes  bool
}

// UploadOptions carries multipart upload metadata.
type UploadOptions struct {
	TargetPath    string
	RelativePaths []string
}

// ManifestResponse is returned by GET /manifest.
type ManifestResponse struct {
	TemplateID   string     `json:"templateId"`
	TemplateName string     `json:"templateName"`
	Version      string     `json:"version"`
	Revision     int32      `json:"revision"`
	Files        []FileMeta `json:"files"`
	TotalSize    int64      `json:"totalSize"`
	Checksum     *string    `json:"checksum"`
	GeneratedAt  string     `json:"generatedAt"`
}

// SyncStatusRow is one row from GET /sync-status.
type SyncStatusRow struct {
	NodeID       string     `json:"nodeId"`
	NodeName     string     `json:"nodeName"`
	NodeStatus   string     `json:"nodeStatus"`
	Status       string     `json:"status"`
	SyncedAt     *time.Time `json:"syncedAt"`
	Checksum     *string    `json:"checksum"`
	ErrorMessage *string    `json:"errorMessage"`
}

// SyncStartResult is the sync-to-nodes outcome.
type SyncStartResult struct {
	Started []string          `json:"started"`
	Failed  []SyncNodeFailure `json:"failed"`
}

// SyncNodeFailure records a per-node sync start failure.
type SyncNodeFailure struct {
	NodeID string `json:"nodeId"`
	Error  string `json:"error"`
}

// SyncWaitResult is the wait-for-sync outcome.
type SyncWaitResult struct {
	Synced []string          `json:"synced"`
	Failed []SyncNodeFailure `json:"failed"`
}

// ZipSecurityError is returned when ZIP extraction violates security limits.
type ZipSecurityError struct {
	Code    string
	Message string
}

func (e *ZipSecurityError) Error() string { return e.Message }
