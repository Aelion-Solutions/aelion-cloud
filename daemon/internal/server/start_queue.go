package server

import (
	"sync"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

// startQueue limits how many JVM boots run at once on this node.
type startQueue struct {
	once sync.Once
	sem  chan struct{}
}

func (m *Manager) ensureStartQueue() {
	m.startQueue.once.Do(func() {
		n := config.C.Servers.MaxConcurrentStarts
		if n < 1 {
			n = 2
		}
		m.startQueue.sem = make(chan struct{}, n)
	})
}

// StartServerQueued acquires a start slot, then calls StartServer.
// Stops/kills are not queued and remain immediate.
func (m *Manager) StartServerQueued(info Info) (bool, error) {
	return m.startServerQueuedInternal(info, false)
}

func (m *Manager) startServerQueuedInternal(info Info, fromAutoRestart bool) (bool, error) {
	m.ensureStartQueue()
	m.startQueue.sem <- struct{}{}
	defer func() { <-m.startQueue.sem }()
	return m.startServerInternal(info, fromAutoRestart)
}

// EnqueueStart runs StartServerQueued asynchronously.
// Failures emit ERROR so the panel does not stay stuck on STARTING after an ACK'd start.
func (m *Manager) EnqueueStart(info Info) {
	go func() {
		ok, err := m.StartServerQueued(info)
		if err != nil {
			log.Error("queued start failed", "serverId", info.ID, "error", err)
			if m.shuttingDown.Load() {
				// Shutdown wipe may race a previously ACK'd start; do not overwrite STOPPED.
				return
			}
			m.emitStatus(StatusEvent{
				ServerID: info.ID,
				Status:   cloudv2.ServerStatus_SERVER_STATUS_ERROR,
				Reason:   err.Error(),
			})
			return
		}
		if !ok {
			// Already running (or equivalent soft reject) - not a hard failure.
			log.Warn("queued start rejected", "serverId", info.ID)
		}
	}()
}
