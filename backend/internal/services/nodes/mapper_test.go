package nodes

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func strPtr(s string) *string { return &s }

func TestMapNodeToResponseJSONKeys(t *testing.T) {
	now := time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC)
	maintenance := db.PersistedNodeStatusMAINTENANCE
	cores := int32(8)
	threads := int32(16)
	freq := int32(3200)
	mem := int32(16384)
	availMem := int32(8192)
	disk := int64(512000)
	availDisk := int64(256000)
	cpuModel := "Test CPU"
	arch := "x64"
	platform := "linux"
	location := "eu-west"
	reason := "maintenance window"

	bundle := &Bundle{
		Node: db.Node{
			ID:             "node_1",
			Name:           "edge-1",
			Hostname:       "edge-1.local",
			Status:         &maintenance,
			IsDraining:     true,
			DrainStartedAt: &now,
			DrainReason:    &reason,
			Location:       &location,
			Tags:           []byte(`["prod"]`),
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		Resources: &db.NodeResource{
			TotalCpuCores:             8,
			TotalMemoryMb:             16384,
			TotalDiskMb:               512000,
			AllocatedCpuCores:         2,
			AllocatedMemoryMb:         4096,
			AllocatedDiskMb:           10240,
			CpuWarningThreshold:       80,
			MemoryWarningThreshold:    85,
			DiskWarningThreshold:      90,
			ReservedCpuCores:          1,
			ReservedMemoryMb:          1024,
			ReservedDiskMb:            10240,
			AllowCpuOverallocation:    true,
			AllowMemoryOverallocation: false,
			PortRangeStart:            25565,
			PortRangeEnd:              25665,
			ReservedPorts:             []byte(`[25565]`),
		},
		Security: &db.NodeSecurity{
			IsRegistered: true,
			AuthFailures: 0,
		},
		Hardware: &db.NodeHardware{
			CpuModel:          &cpuModel,
			CpuCores:          &cores,
			CpuThreads:        &threads,
			CpuFrequencyMhz:   &freq,
			TotalMemoryMb:     &mem,
			AvailableMemoryMb: &availMem,
			TotalDiskMb:       &disk,
			AvailableDiskMb:   &availDisk,
			Platform:          &platform,
			Architecture:      &arch,
			Hostname:          strPtr("edge-1.local"),
			DetectedAt:        now,
			UpdatedAt:         now,
		},
		Config: &db.NodeConfig{
			Config:        []byte(`{"logLevel":"info"}`),
			ConfigVersion: 3,
		},
	}

	mapped := MapNodeToResponse(bundle, false, nil)
	raw, err := json.Marshal(mapped)
	require.NoError(t, err)

	var wire map[string]any
	require.NoError(t, json.Unmarshal(raw, &wire))

	for _, key := range []string{
		"id", "name", "hostname", "status", "liveStatus",
		"isDraining", "drainStartedAt", "drainReason", "location", "tags",
		"lastHeartbeat", "heartbeatCount", "missedHeartbeats",
		"createdAt", "updatedAt",
		"resources", "allocatedResources",
		"maxAllocatableRam", "maxAllocatableDisk", "maxAllocatableCores",
		"reservedRam", "reservedDisk", "reservedCores",
		"allowCpuOverallocation", "allowMemoryOverallocation",
		"portRangeStart", "portRangeEnd", "reservedPorts",
		"isRegistered", "lastAuthAt", "authFailures", "isLocked",
		"keyFingerprint", "keyRotationDue",
		"isConnected", "sessionConnectedAt", "sessionUptimeSeconds",
		"remoteConfig", "remoteConfigVersion", "remoteConfigPushedAt",
		"hardware", "hardwareUpdatedAt",
	} {
		_, ok := wire[key]
		assert.True(t, ok, "missing wire key %q", key)
	}

	assert.Equal(t, "node_1", wire["id"])
	assert.Equal(t, "edge-1", wire["name"])
	assert.Equal(t, "maintenance", wire["status"])
	assert.Equal(t, "maintenance", wire["liveStatus"])
	assert.Equal(t, true, wire["isDraining"])
	assert.Equal(t, false, wire["isConnected"])

	resources, ok := wire["resources"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(8), resources["cpu"])
	assert.Equal(t, float64(8), resources["cpuCores"])
	assert.Equal(t, float64(80), resources["cpuWarningThreshold"])

	hardware, ok := wire["hardware"].(map[string]any)
	require.True(t, ok)
	cpu, ok := hardware["cpu"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "Test CPU", cpu["model"])
	assert.Equal(t, float64(8), cpu["cores"])
	assert.Equal(t, float64(16), cpu["threads"])
}

func TestPersistedStatusToJSON(t *testing.T) {
	assert.Nil(t, persistedStatusToJSON(nil))
	m := db.PersistedNodeStatusMAINTENANCE
	require.NotNil(t, persistedStatusToJSON(&m))
	assert.Equal(t, "maintenance", *persistedStatusToJSON(&m))
	e := db.PersistedNodeStatusERROR
	require.NotNil(t, persistedStatusToJSON(&e))
	assert.Equal(t, "error", *persistedStatusToJSON(&e))
}

func TestDrainResultJSONKeys(t *testing.T) {
	now := time.Now().UTC()
	maintenance := db.PersistedNodeStatusMAINTENANCE
	reason := "planned"
	out := drainResult(db.Node{
		ID: "n1", Name: "node", Status: &maintenance,
		IsDraining: true, DrainStartedAt: &now, DrainReason: &reason,
	})
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	var wire map[string]any
	require.NoError(t, json.Unmarshal(raw, &wire))
	for _, key := range []string{"id", "name", "status", "isDraining", "drainStartedAt", "drainReason"} {
		_, ok := wire[key]
		assert.True(t, ok, "missing key %q", key)
	}
	assert.Equal(t, "maintenance", wire["status"])
}
