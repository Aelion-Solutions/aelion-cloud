package server

import (
	"os"
	"path/filepath"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/modules"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type OrphanCleanupResult struct {
	Found   []string
	Removed []string
	Failed  []struct {
		ServerID string
		Error    string
	}
}

func (m *Manager) CleanupOrphanServers(activeIDs []string, dryRun bool) (*OrphanCleanupResult, error) {
	active := make(map[string]struct{}, len(activeIDs))
	for _, id := range activeIDs {
		active[id] = struct{}{}
	}
	result := &OrphanCleanupResult{}
	found := make(map[string]struct{})

	for _, id := range m.GetRunningServers() {
		if _, ok := active[id]; !ok {
			found[id] = struct{}{}
		}
	}

	entries, err := os.ReadDir(config.C.Paths.Servers)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, ok := active[e.Name()]; !ok {
			found[e.Name()] = struct{}{}
		}
	}
	for id := range found {
		result.Found = append(result.Found, id)
	}
	if dryRun {
		return result, nil
	}
	for _, id := range result.Found {
		ok, err := m.DeleteServer(id, true)
		if err != nil {
			result.Failed = append(result.Failed, struct {
				ServerID string
				Error    string
			}{id, err.Error()})
			continue
		}
		if ok {
			result.Removed = append(result.Removed, id)
		}
	}
	return result, nil
}

// RemoveEphemeralServerData deletes only group-managed (ephemeral) server directories.
// Standalone servers are preserved across daemon restarts.
func (m *Manager) RemoveEphemeralServerData() error {
	entries, err := os.ReadDir(config.C.Paths.Servers)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	removed := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		serverID := entry.Name()
		rec, err := servermetadata.Read(serverID)
		if err != nil {
			continue
		}
		if !rec.IsEphemeral() {
			continue
		}
		if _, err := m.DeleteServer(serverID, true); err != nil {
			log.Error("failed to remove ephemeral server data on shutdown", "serverId", serverID, "error", err)
		} else {
			removed++
		}
	}
	if removed > 0 {
		log.Info("removed ephemeral server data on shutdown", "count", removed)
	}
	return nil
}

func (m *Manager) DeleteServer(serverID string, force bool) (bool, error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return false, err
	}
	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	if _, err := os.Stat(serverPath); err != nil {
		m.mu.RLock()
		_, running := m.servers[serverID]
		m.mu.RUnlock()
		if os.IsNotExist(err) && !running {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	m.mu.Lock()
	m.clearCrashStateLocked(serverID)
	_, running := m.servers[serverID]
	m.mu.Unlock()
	if running {
		_, _ = m.StopServer(serverID, !force)
	}
	if err := os.RemoveAll(serverPath); err != nil {
		return false, err
	}
	modules.Default().Forget(serverID)
	m.mu.Lock()
	delete(m.servers, serverID)
	m.clearCrashStateLocked(serverID)
	m.mu.Unlock()
	m.removeRuntimeRecord(serverID)
	m.emitStatus(StatusEvent{ServerID: serverID, Status: cloudv2.ServerStatus_SERVER_STATUS_STOPPED})
	return true, nil
}
