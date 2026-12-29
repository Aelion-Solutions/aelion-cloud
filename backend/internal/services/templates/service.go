// service.go is the templates domain entry point.
package templates

import (
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// Service ports backend/services/template.ts.
type Service struct {
	q     *db.Queries
	nodes *nodes.Manager
	log   *slog.Logger

	// revisionSyncErrors holds the last error per saved revision and node.
	revisionSyncErrors sync.Map
	revisionSyncPoll   time.Duration

	changes changeNotifier
}

// NewService constructs a templates service. storageRoot is the backend data
// directory (e.g. cwd/data); template files live under storageRoot/templates.
func NewService(q *db.Queries, nodeManager *nodes.Manager, storageRoot string) *Service {
	StorageDir = filepath.Join(storageRoot, "templates")
	log := applog.With("templates")
	if removed := CleanupOrphanArchives(StorageDir); removed > 0 {
		log.Info("cleaned up orphaned template archives on startup", "removed", removed)
	}
	return &Service{
		q:     q,
		nodes: nodeManager,
		log:   log,
	}
}

// NodeManager exposes the connected-node registry for job processors.
func (s *Service) NodeManager() *nodes.Manager { return s.nodes }
