package servers

import (
	"context"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type stubTemplateSyncer struct {
	calls []struct{ templateID, nodeID string }
	err   *common.ServiceError
}

func (s *stubTemplateSyncer) EnsureSynced(_ context.Context, templateID, nodeID string, _ time.Duration) *common.ServiceError {
	s.calls = append(s.calls, struct{ templateID, nodeID string }{templateID, nodeID})
	return s.err
}

func TestSetTemplateSyncerStoresSeam(t *testing.T) {
	t.Parallel()
	svc := &Service{}
	stub := &stubTemplateSyncer{}
	svc.SetTemplateSyncer(stub)
	if svc.templates != stub {
		t.Fatal("SetTemplateSyncer did not store seam")
	}
}

func TestPersistTemplateAssignment_StandaloneClears(t *testing.T) {
	t.Parallel()
	tid := "tpl-1"
	rev := int32(3)
	gotID, gotRev := persistTemplateAssignment(db.ServerManagementTypeSTANDALONE, &tid, &rev)
	if gotID != nil || gotRev != nil {
		t.Fatalf("standalone persist = (%v, %v), want nil", gotID, gotRev)
	}
}

func TestPersistTemplateAssignment_GroupKeeps(t *testing.T) {
	t.Parallel()
	tid := "tpl-1"
	rev := int32(3)
	gotID, gotRev := persistTemplateAssignment(db.ServerManagementTypeGROUP, &tid, &rev)
	if gotID == nil || *gotID != tid || gotRev == nil || *gotRev != rev {
		t.Fatalf("group persist = (%v, %v), want (%s, %d)", gotID, gotRev, tid, rev)
	}
}
