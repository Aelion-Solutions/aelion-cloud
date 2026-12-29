package templates

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func readArchivedFile(t *testing.T, archive, name string) string {
	t.Helper()
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gz.Close() }()
	for tr := tar.NewReader(gz); ; {
		hdr, err := tr.Next()
		if err != nil {
			t.Fatalf("%s not in archive: %v", name, err)
		}
		if strings.TrimPrefix(hdr.Name, "./") == name {
			body, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			return string(body)
		}
	}
}

func TestParseRevisionID(t *testing.T) {
	id, rev, ok := ParseRevisionID(RevisionID("tpl.r2", 7))
	if !ok || id != "tpl.r2" || rev != 7 {
		t.Fatalf("got %q %d %v", id, rev, ok)
	}
	for _, bad := range []string{"tpl", "tpl.r", "tpl.r0", "tpl.rx", ".r3"} {
		if _, _, ok := ParseRevisionID(bad); ok {
			t.Fatalf("%q must not be a revision ID", bad)
		}
	}
}

func TestSavedRevisionKeepsFilesAndSettingsAfterAnEdit(t *testing.T) {
	applog.InitTest()
	stub := &tplStubDB{templates: map[string]db.Template{"tpl": {ID: "tpl", Name: "Lobby", Revision: 1, DefaultRam: 1024, Files: []byte("[]")}}}
	q := db.New(stub)
	svc := NewService(q, nodes.NewManager(sessionregistry.New(), q, nil, 0), t.TempDir())
	ctx := context.Background()
	file := filepath.Join(StorageDir, "tpl", "server.properties")
	write := func(content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("motd=old")
	first, err := svc.SaveCurrentRevision(ctx, "tpl")
	if err != nil || first.Revision != 1 {
		t.Fatalf("SaveCurrentRevision: %+v %v", first, err)
	}

	write("motd=new and longer")
	stub.templates["tpl"] = db.Template{ID: "tpl", Name: "Lobby", Revision: 2, DefaultRam: 4096, Files: []byte("[]")}
	second, err := svc.SaveCurrentRevision(ctx, "tpl")
	if err != nil || *second.Checksum == *first.Checksum {
		t.Fatalf("second revision: %+v %v", second, err)
	}
	PruneTemplateArchives("tpl", *second.Checksum, 0)

	old, err := svc.SavedRevision("tpl", 1)
	if err != nil || old.DefaultRam != 1024 {
		t.Fatalf("SavedRevision(1): %+v %v", old, err)
	}
	archive := filepath.Join(StorageDir, "tpl", ".archives", *old.Checksum+".tar.gz")
	if got := readArchivedFile(t, archive, "server.properties"); got != "motd=old" {
		t.Fatalf("old revision has %q", got)
	}

	// No group runs revision 1, so it can go. The current one stays.
	svc.PruneRevisions(ctx, "tpl")
	if _, err := svc.SavedRevision("tpl", 1); !errors.Is(err, ErrRevisionNotSaved) {
		t.Fatalf("expected revision 1 to be gone, got %v", err)
	}
	if _, err := svc.SavedRevision("tpl", 2); err != nil {
		t.Fatalf("SavedRevision(2): %v", err)
	}
	if _, err := svc.SavedRevision("../tpl", 2); err == nil {
		t.Fatal("a path must not be accepted as template ID")
	}
}

func TestWaitingSyncEndsWhenNodeAlreadyHasTheFiles(t *testing.T) {
	applog.InitTest()
	checksum := "abc"
	stub := &tplStubDB{
		templates: map[string]db.Template{"tpl": {ID: "tpl", Checksum: &checksum}},
		syncByKey: map[string]db.TemplateNodeSync{
			"tpl:n1": {ID: "x", TemplateID: "tpl", NodeID: "n1", Status: db.TemplateSyncStateSYNCING, Checksum: &checksum},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	inSync := false
	reg.Register("n1", func(ev *services.ControlEvent) error {
		payload := map[string]any{"exists": true, "inSync": inSync}
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", payload)
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp}})
		return nil
	}, func() {})
	mgr := nodes.NewManager(reg, q, events.Nop{}, 0)
	mgr.RegisterNode("n1")
	svc := NewService(q, mgr, t.TempDir())

	svc.SettleFinishedSyncs(context.Background(), "tpl", []string{"n1"})
	if got := stub.syncByKey["tpl:n1"].Status; got != db.TemplateSyncStateSYNCING {
		t.Fatalf("a sync that still runs must stay SYNCING, got %s", got)
	}
	inSync = true
	svc.SettleFinishedSyncs(context.Background(), "tpl", []string{"n1"})
	if got := stub.syncByKey["tpl:n1"].Status; got != db.TemplateSyncStateSYNCED {
		t.Fatalf("expected SYNCED, got %s", got)
	}

	// The template is edited while the node still receives the old files.
	edited := "def"
	stub.templates["tpl"] = db.Template{ID: "tpl", Checksum: &edited}
	stub.syncByKey["tpl:n1"] = db.TemplateNodeSync{ID: "x", TemplateID: "tpl", NodeID: "n1", Status: db.TemplateSyncStateSYNCING, Checksum: &checksum}
	svc.HandleTemplateSyncProgress(context.Background(), "tpl", "n1", "complete", nil)
	if got := stub.syncByKey["tpl:n1"].Status; got != db.TemplateSyncStateOUTDATED {
		t.Fatalf("expected OUTDATED after an edit, got %s", got)
	}
	// The sync itself is over, so nobody may keep waiting for it.
	if _, err := svc.WaitForTemplateSync(context.Background(), "tpl", []string{"n1"}, 100*time.Millisecond); err != nil {
		t.Fatalf("WaitForTemplateSync: %+v", err)
	}
}

func TestTemplateChangesAreReportedOncePerBurst(t *testing.T) {
	svc := &Service{}
	svc.NotifyChanged("tpl") // nobody listens yet

	changed := make(chan string, 10)
	svc.SetChangeListener(func(id string) { changed <- id })
	for range 5 {
		svc.NotifyChanged("tpl")
	}
	svc.NotifyChanged("other")
	got := []string{<-changed, <-changed}
	slices.Sort(got)
	if !slices.Equal(got, []string{"other", "tpl"}) {
		t.Fatalf("got %v", got)
	}

	svc.NotifyChanged("tpl")
	if id := <-changed; id != "tpl" {
		t.Fatalf("a later change must be reported again, got %q", id)
	}
	if len(changed) != 0 {
		t.Fatalf("%d extra reports", len(changed))
	}
}
