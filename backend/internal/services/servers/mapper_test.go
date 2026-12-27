// Ports the shape checks a reader would run against
// backend/services/servers/mapper.ts: REST wire enums, type derivation
// from software, and live status folding.
package servers

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func baseServer() db.Server {
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	return db.Server{
		ID:              "srv-1",
		Name:            "My Server",
		NodeID:          "node-1",
		Software:        db.ServerSoftwarePAPER,
		Version:         "1.21.1",
		ProxyMode:       false,
		Status:          db.ServerStatusRUNNING,
		ManagementType:  db.ServerManagementTypeSTANDALONE,
		Port:            25565,
		Memory:          2048,
		MaxPlayers:      20,
		CurrentPlayers:  0,
		JvmArgs:         []byte(`["-Xms512M"]`),
		ServerArgs:      []byte(`["nogui"]`),
		Environment:     []byte(`{}`),
		AutoStart:       false,
		AutoStartOnBoot: false,
		RestartOnCrash:  false,
		MaxRestarts:     3,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
}

func TestToResponse_TypeDerivedFromSoftware(t *testing.T) {
	cases := []struct {
		software db.ServerSoftware
		wantType string
	}{
		{db.ServerSoftwarePAPER, "java"},
		{db.ServerSoftwareSPIGOT, "java"},
		{db.ServerSoftwareFORGE, "java"},
		{db.ServerSoftwareFABRIC, "java"},
		{db.ServerSoftwareVANILLA, "java"},
		{db.ServerSoftwareCUSTOM, "java"},
		{db.ServerSoftwareVELOCITY, "proxy"},
		{db.ServerSoftwareBUNGEECORD, "proxy"},
	}
	for _, c := range cases {
		server := baseServer()
		server.Software = c.software
		resp := ToResponse(server, nil, livestatus.Runtime{NodeConnected: true, RunningServerIDs: []string{"srv-1"}})
		if resp.Type != c.wantType {
			t.Errorf("software=%s: Type = %q, want %q", c.software, resp.Type, c.wantType)
		}
		if resp.Software != mustSoftwareWire(c.software) {
			t.Errorf("software=%s: Software wire mismatch, got %q", c.software, resp.Software)
		}
	}
}

// mustSoftwareWire is a small local helper so the table above can assert the
// software wire string without importing protomap twice in the test.
func mustSoftwareWire(s db.ServerSoftware) string {
	return map[db.ServerSoftware]string{
		db.ServerSoftwarePAPER:      "paper",
		db.ServerSoftwareSPIGOT:     "spigot",
		db.ServerSoftwareFORGE:      "forge",
		db.ServerSoftwareFABRIC:     "fabric",
		db.ServerSoftwareVANILLA:    "vanilla",
		db.ServerSoftwareCUSTOM:     "custom",
		db.ServerSoftwareVELOCITY:   "velocity",
		db.ServerSoftwareBUNGEECORD: "bungeecord",
	}[s]
}

func TestToResponse_LiveStatusFromRuntime(t *testing.T) {
	server := baseServer()
	server.Status = db.ServerStatusRUNNING

	// Node offline: live status forced to stopped even though desired is running.
	offline := ToResponse(server, nil, livestatus.Runtime{NodeConnected: false})
	if offline.LiveStatus != "stopped" {
		t.Errorf("offline LiveStatus = %q, want %q", offline.LiveStatus, "stopped")
	}
	if offline.Status != "running" {
		t.Errorf("offline Status (desired) = %q, want %q", offline.Status, "running")
	}

	// Node online + heartbeat lists the server: live status running.
	online := ToResponse(server, nil, livestatus.Runtime{NodeConnected: true, RunningServerIDs: []string{"srv-1"}})
	if online.LiveStatus != "running" {
		t.Errorf("online LiveStatus = %q, want %q", online.LiveStatus, "running")
	}
}

func TestToResponse_ProvisioningStaysProvisioning(t *testing.T) {
	server := baseServer()
	server.Status = db.ServerStatusPROVISIONING

	// Even when the node is offline (which would otherwise force "stopped"),
	// a PROVISIONING desired status must surface as "provisioning".
	resp := ToResponse(server, nil, livestatus.Runtime{NodeConnected: false})
	if resp.LiveStatus != "provisioning" {
		t.Errorf("LiveStatus = %q, want %q", resp.LiveStatus, "provisioning")
	}
	if resp.Status != "provisioning" {
		t.Errorf("Status = %q, want %q", resp.Status, "provisioning")
	}
}

func TestToResponse_OptionalFieldsAndTimestamps(t *testing.T) {
	server := baseServer()

	// disk == 0 collapses to nil (matches mapper.ts's `server.disk ? ... : null`).
	resp := ToResponse(server, nil, livestatus.Runtime{})
	if resp.Disk != nil {
		t.Errorf("Disk = %v, want nil for zero disk", *resp.Disk)
	}

	disk := int64(5000)
	server.Disk = &disk
	resp = ToResponse(server, nil, livestatus.Runtime{})
	if resp.Disk == nil || *resp.Disk != disk {
		t.Errorf("Disk = %v, want %d", resp.Disk, disk)
	}

	if resp.LiveStats != nil {
		t.Errorf("LiveStats = %v, want nil (phase 3a scope cut)", resp.LiveStats)
	}
	if resp.CreatedAt == "" || resp.UpdatedAt == "" {
		t.Errorf("CreatedAt/UpdatedAt must be non-empty ISO strings, got %q / %q", resp.CreatedAt, resp.UpdatedAt)
	}
}

func TestToResponse_GroupRefIncluded(t *testing.T) {
	server := baseServer()
	groupID := "grp-1"
	server.GroupID = &groupID

	group := &GroupRef{ID: groupID, Name: "My Group"}
	resp := ToResponse(server, group, livestatus.Runtime{})
	if resp.Group == nil || resp.Group.ID != groupID || resp.Group.Name != "My Group" {
		t.Errorf("Group = %+v, want %+v", resp.Group, group)
	}
	if resp.GroupID == nil || *resp.GroupID != groupID {
		t.Errorf("GroupID = %v, want %q", resp.GroupID, groupID)
	}
}

func TestServerFromWithGroupRow(t *testing.T) {
	now := time.Now().UTC()
	groupName := "My Group"
	row := db.GetServerByIDWithGroupRow{
		ID:         "srv-1",
		Name:       "srv",
		NodeID:     "node-1",
		Software:   db.ServerSoftwarePAPER,
		Version:    "1.21.1",
		Status:     db.ServerStatusRUNNING,
		Port:       25565,
		Memory:     2048,
		MaxPlayers: 20,
		CreatedAt:  now,
		UpdatedAt:  now,
		GroupName:  &groupName,
	}
	server := ServerFromWithGroupRow(row)
	if server.ID != row.ID || server.Name != row.Name || server.NodeID != row.NodeID {
		t.Errorf("ServerFromWithGroupRow lost fields: %+v", server)
	}
	if server.Memory != 2048 || server.Port != 25565 {
		t.Errorf("ServerFromWithGroupRow lost numeric fields: %+v", server)
	}
}

func TestBuildRuntimeMap_EmptyWithNoConnections(t *testing.T) {
	manager := nodes.NewManager(sessionregistry.New(), nil, nil, 0)
	m := BuildRuntimeMap(manager)
	if len(m) != 0 {
		t.Errorf("BuildRuntimeMap with no connections = %v, want empty map", m)
	}
}

func TestRuntimeFor_MissingNodeReturnsZeroValue(t *testing.T) {
	m := livestatus.RuntimeMap{}
	rt := RuntimeFor(m, "unknown-node")
	if rt.NodeConnected {
		t.Errorf("RuntimeFor missing node: NodeConnected = true, want false")
	}
}

func TestToResponse_PopulatesTemplateRevisionAndAeroFields(t *testing.T) {
	server := baseServer()
	tplID := "tpl-lobby"
	tplRev := int32(42)
	server.TemplateID = &tplID
	server.TemplateRevision = &tplRev
	server.AeroEnabled = true
	server.AeroControlPort = 25582

	resp := ToResponse(server, &GroupRef{ID: "grp-1", Name: "lobby"}, livestatus.Runtime{NodeConnected: true, RunningServerIDs: []string{"srv-1"}})
	if resp.TemplateRevision == nil || *resp.TemplateRevision != 42 {
		t.Fatalf("TemplateRevision = %v, want 42", resp.TemplateRevision)
	}
	if !resp.AeroEnabled || resp.AeroControlPort != 25582 {
		t.Fatalf("Aero fields = (%v, %d), want (true, 25582)", resp.AeroEnabled, resp.AeroControlPort)
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if decoded["templateRevision"] != float64(42) || decoded["aeroEnabled"] != true || decoded["aeroControlPort"] != float64(25582) {
		t.Fatalf("JSON wire fields mismatch: %+v", decoded)
	}
}
