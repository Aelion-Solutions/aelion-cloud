package servermetadata

import (
	"encoding/json"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"os"
	"path/filepath"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
)

const FileName = ".aelion-server.ae"
const currentProfileVersion = 1

// Record is persisted beside each server directory for runtime profile resolution.
type Record struct {
	Software       cloudv2.ServerSoftware       `json:"software"`
	Port           int                          `json:"port"`
	MaxPlayers     int                          `json:"maxPlayers"`
	ProfileVersion int                          `json:"profileVersion"`
	ProvisionedAt  string                       `json:"provisionedAt"`
	ManagementType cloudv2.ServerManagementType `json:"managementType,omitempty"`
}

func Path(serverID string) string {
	return filepath.Join(config.C.Paths.Servers, serverID, FileName)
}

func Write(serverID string, rec Record) error {
	if rec.ProfileVersion == 0 {
		rec.ProfileVersion = currentProfileVersion
	}
	if rec.ProvisionedAt == "" {
		rec.ProvisionedAt = time.Now().UTC().Format(time.RFC3339)
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return fsperm.WriteFile(Path(serverID), raw)
}

func Read(serverID string) (Record, error) {
	data, err := os.ReadFile(Path(serverID))
	if err != nil {
		return Record{}, err
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// IsEphemeral returns true if the server has group management type (scaler-created).
func (r Record) IsEphemeral() bool {
	return r.ManagementType == cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP
}

// Load returns stored metadata or sensible defaults for legacy servers.
func Load(serverID string, fallbackPort int) Record {
	rec, err := Read(serverID)
	if err == nil && rec.Software != cloudv2.ServerSoftware_SERVER_SOFTWARE_UNSPECIFIED {
		if rec.Port == 0 {
			rec.Port = fallbackPort
		}
		return rec
	}
	port := fallbackPort
	if port == 0 {
		port = 25565
	}
	return Record{
		Software:       cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
		Port:           port,
		MaxPlayers:     20,
		ProfileVersion: currentProfileVersion,
	}
}
