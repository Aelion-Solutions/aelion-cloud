package servers

import (
	"context"
	"testing"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

func TestChangeVersionRejectsUnknownWhenCatalogAvailable(t *testing.T) {
	t.Parallel()

	svc := NewChangeVersionService(nil, nil, stubCatalog{versions: []string{"1.21.1", "1.21"}}, nil)
	if err := svc.validateTargetVersion(context.Background(), types.ServerSoftware_SERVER_SOFTWARE_PAPER, "9.9.9"); err == nil {
		t.Fatal("expected unknown version rejection")
	}
}

type stubCatalog struct{ versions []string }

func (s stubCatalog) Versions(context.Context, string) ([]string, error) {
	return s.versions, nil
}
