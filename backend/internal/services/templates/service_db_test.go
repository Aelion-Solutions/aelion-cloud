package templates

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func scanTplStruct(v any, dest []any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}

type tplRow struct{ scan func(...any) error }

func (r tplRow) Scan(dest ...any) error { return r.scan(dest...) }

type tplRows struct {
	items []any
	idx   int
}

func (r *tplRows) Close()                                       {}
func (r *tplRows) Err() error                                   { return nil }
func (r *tplRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *tplRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *tplRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *tplRows) Scan(dest ...any) error {
	if len(dest) == 1 {
		reflect.ValueOf(dest[0]).Elem().Set(reflect.ValueOf(r.items[r.idx-1]))
		return nil
	}
	return scanTplStruct(r.items[r.idx-1], dest)
}
func (r *tplRows) Values() ([]any, error) { return nil, nil }
func (r *tplRows) RawValues() [][]byte    { return nil }
func (r *tplRows) Conn() *pgx.Conn        { return nil }

type tplStubDB struct {
	mu           sync.Mutex
	templates    map[string]db.Template
	syncByKey    map[string]db.TemplateNodeSync
	syncRows     []db.ListTemplateNodeSyncRowsRow
	nodesBasic   []db.ListNodesBasicRow
	servers      map[string]db.Server
	serverCount  int64
	groupCount   int64
	nameConflict string
	execCalls    []string
}

func (d *tplStubDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.execCalls = append(d.execCalls, sql)
	if strings.Contains(sql, "UpsertTemplateNodeSync") && len(args) >= 7 {
		if d.syncByKey == nil {
			d.syncByKey = map[string]db.TemplateNodeSync{}
		}
		tid := args[1].(string)
		nid := args[2].(string)
		d.syncByKey[tid+":"+nid] = db.TemplateNodeSync{
			ID: args[0].(string), TemplateID: tid, NodeID: nid,
			Status: args[3].(db.TemplateSyncState), Checksum: args[4].(*string),
			ErrorMessage: args[5].(*string), SyncedAt: args[6].(*time.Time),
		}
	}
	if strings.Contains(sql, "DeleteTemplate") && !strings.Contains(sql, "NodeSync") && len(args) >= 1 {
		delete(d.templates, args[0].(string))
	}
	return pgconn.CommandTag{}, nil
}

func (d *tplStubDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "ListTemplates"):
		items := make([]any, 0, len(d.templates))
		for _, t := range d.templates {
			items = append(items, t)
		}
		return &tplRows{items: items}, nil
	case strings.Contains(sql, "ListTemplateNodeSyncRows"):
		items := make([]any, 0, len(d.syncRows))
		for _, r := range d.syncRows {
			items = append(items, r)
		}
		return &tplRows{items: items}, nil
	case strings.Contains(sql, "ListTemplateNodeSyncByTemplateID"):
		var items []any
		tid := args[0].(string)
		for _, s := range d.syncByKey {
			if s.TemplateID == tid {
				items = append(items, s)
			}
		}
		return &tplRows{items: items}, nil
	case strings.Contains(sql, "ListTemplateNodeSyncForNodes"):
		var items []any
		tid := args[0].(string)
		nids := args[1].([]string)
		for _, nid := range nids {
			if s, ok := d.syncByKey[tid+":"+nid]; ok {
				items = append(items, s)
			}
		}
		return &tplRows{items: items}, nil
	case strings.Contains(sql, "ListNodesBasic"):
		items := make([]any, 0, len(d.nodesBasic))
		for _, n := range d.nodesBasic {
			items = append(items, n)
		}
		return &tplRows{items: items}, nil
	case strings.Contains(sql, "ListAllTemplateIDs"):
		items := make([]any, 0, len(d.templates))
		for id := range d.templates {
			items = append(items, id)
		}
		return &tplRows{items: items}, nil
	default:
		return &tplRows{}, nil
	}
}

func (d *tplStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	strArg := ""
	if len(args) > 0 {
		switch v := args[0].(type) {
		case string:
			strArg = v
		case *string:
			if v != nil {
				strArg = *v
			}
		}
	}
	switch {
	case strings.Contains(sql, "GetTemplateByID"):
		t, ok := d.templates[strArg]
		if !ok {
			return tplRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tplRow{scan: func(dest ...any) error { return scanTplStruct(t, dest) }}
	case strings.Contains(sql, "GetTemplateAllowedNodeIDs"):
		t, ok := d.templates[strArg]
		if !ok {
			return tplRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tplRow{scan: func(dest ...any) error {
			*dest[0].(*[]byte) = t.AllowedNodeIds
			return nil
		}}
	case strings.Contains(sql, "GetTemplateChecksum"):
		t, ok := d.templates[strArg]
		if !ok {
			return tplRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tplRow{scan: func(dest ...any) error {
			*dest[0].(**string) = t.Checksum
			return nil
		}}
	case strings.Contains(sql, "GetTemplateNodeSync"):
		tid := args[0].(string)
		nid := args[1].(string)
		s, ok := d.syncByKey[tid+":"+nid]
		if !ok {
			return tplRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tplRow{scan: func(dest ...any) error { return scanTplStruct(s, dest) }}
	case strings.Contains(sql, "FindTemplateByName"):
		if d.nameConflict == "" {
			return tplRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tplRow{scan: func(dest ...any) error {
			*dest[0].(*string) = d.nameConflict
			return nil
		}}
	case strings.Contains(sql, "CountServersUsingTemplate"):
		return tplRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = d.serverCount
			return nil
		}}
	case strings.Contains(sql, "CountGroupsUsingTemplate"):
		return tplRow{scan: func(dest ...any) error {
			*dest[0].(*int64) = d.groupCount
			return nil
		}}
	case strings.Contains(sql, "CreateTemplate"):
		row := db.Template{
			ID: args[0].(string), Name: args[1].(string), Description: args[2].(*string),
			ServerSoftware: args[3].(db.ServerSoftware), MinecraftVersion: args[4].(string),
			Category: args[5].(db.TemplateCategory), DefaultConfig: args[6].([]byte),
			DefaultRam: args[7].(int32), AllowedNodeIds: args[8].([]byte), Files: []byte("[]"),
		}
		d.templates[row.ID] = row
		return tplRow{scan: func(dest ...any) error { return scanTplStruct(row, dest) }}
	case strings.Contains(sql, "UpdateTemplateFileMetadata"):
		t := d.templates[strArg]
		t.Files = args[1].([]byte)
		t.TotalSize = args[2].(int64)
		t.FileCount = args[3].(int32)
		t.Checksum = args[4].(*string)
		t.EntryPointJar = args[5].(*string)
		d.templates[strArg] = t
		return tplRow{scan: func(dest ...any) error { return scanTplStruct(t, dest) }}
	case strings.Contains(sql, "UpdateTemplateEntryPoint"):
		t := d.templates[strArg]
		t.EntryPointJar = args[1].(*string)
		d.templates[strArg] = t
		return tplRow{scan: func(dest ...any) error { return scanTplStruct(t, dest) }}
	case strings.Contains(sql, "UpdateTemplate"):
		var id string
		for _, a := range args {
			if s, ok := a.(string); ok {
				if _, exists := d.templates[s]; exists {
					id = s
					break
				}
			}
		}
		t := d.templates[id]
		if len(args) > 0 {
			if n, ok := args[0].(*string); ok && n != nil {
				t.Name = *n
			}
		}
		d.templates[id] = t
		return tplRow{scan: func(dest ...any) error { return scanTplStruct(t, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		srv, ok := d.servers[strArg]
		if !ok {
			return tplRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return tplRow{scan: func(dest ...any) error { return scanTplStruct(srv, dest) }}
	default:
		return tplRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

func TestTemplatesCRUDFilesAndSync(t *testing.T) {
	applog.InitTest()
	stub := &tplStubDB{
		templates: map[string]db.Template{},
		syncByKey: map[string]db.TemplateNodeSync{},
		nodesBasic: []db.ListNodesBasicRow{
			{ID: "n1", Name: "alpha"},
			{ID: "n2", Name: "beta"},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	svc := NewService(q, mgr, t.TempDir())
	if svc.NodeManager() != mgr {
		t.Fatal("NodeManager getter mismatch")
	}

	ctx := context.Background()

	// Create validation errors
	if _, err := svc.Create(ctx, CreateInput{Name: ""}); err == nil || err.Code != "INVALID_NAME" {
		t.Fatalf("empty name: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "BadProxy", ServerSoftware: "paper", Category: "proxy", DefaultConfig: map[string]any{"memory": 1024}}); err == nil || err.Code != "INVALID_COMPATIBILITY" {
		t.Fatalf("incompatible: %+v", err)
	}

	// Create success
	created, svcErr := svc.Create(ctx, CreateInput{
		Name:           "  Lobby Base  ",
		Type:           "lobby",
		Version:        "1.21.4",
		AllowedNodeIDs: []string{"n1"},
		DefaultConfig:  map[string]any{"memory": float64(2048)},
	})
	if svcErr != nil || created.Name != "Lobby Base" || created.Category != "lobby" {
		t.Fatalf("Create: %+v err=%+v", created, svcErr)
	}

	// Conflict on duplicate name
	stub.nameConflict = created.ID
	if _, err := svc.Create(ctx, CreateInput{Name: "Lobby Base", DefaultConfig: map[string]any{"memory": float64(1024)}}); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("duplicate name: %+v", err)
	}
	stub.nameConflict = ""

	// FindAll & FindByID
	all, svcErr := svc.FindAll(ctx)
	if svcErr != nil || len(all) != 1 {
		t.Fatalf("FindAll: %+v err=%+v", all, svcErr)
	}
	got, svcErr := svc.FindByID(ctx, created.ID)
	if svcErr != nil || got.ID != created.ID {
		t.Fatalf("FindByID: %+v err=%+v", got, svcErr)
	}
	if _, err := svc.FindByID(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("FindByID missing: %+v", err)
	}

	// Update (no updates, then valid update)
	if _, err := svc.Update(ctx, created.ID, UpdateInput{}); err == nil || err.Code != "NO_UPDATES" {
		t.Fatalf("empty update: %+v", err)
	}
	newName := "Lobby Updated"
	newDesc := "Updated desc"
	newSw := "paper"
	newCat := "lobby"
	newVer := "1.21.4"
	if upd, err := svc.Update(ctx, created.ID, UpdateInput{
		Name: &newName, Description: &newDesc, ServerSoftware: &newSw, Category: &newCat,
		MinecraftVersion: &newVer, DefaultConfig: map[string]any{"memory": float64(4096)},
		AllowedNodeIDs: []string{"n1"}, SetAllowedNodes: true,
	}); err != nil || upd.Name != newName {
		t.Fatalf("Update failed: %+v err=%+v", upd, err)
	}

	// File operations: CreateFolder, WriteFileContent, UploadFiles, CopyFile, MoveFile, ExtractZip, GetFiles, SetEntryPoint, DeleteFile
	if err := svc.CreateFolder(ctx, created.ID, "plugins"); err != nil {
		t.Fatalf("CreateFolder: %+v", err)
	}
	if _, err := svc.WriteFileContent(ctx, created.ID, "plugins/config.yml", "motd: hi\n"); err != nil {
		t.Fatalf("WriteFileContent: %+v", err)
	}
	if _, err := svc.WriteFileContent(ctx, created.ID, "plugins/bad.exe", "x"); err == nil || err.Code != "NOT_EDITABLE" {
		t.Fatalf("WriteFileContent bad ext: %+v", err)
	}

	// Upload staged jar
	stageDir := t.TempDir()
	stagedJar := filepath.Join(stageDir, "paper.jar")
	if err := os.WriteFile(stagedJar, []byte("jar-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	upRes, svcErr := svc.UploadFiles(ctx, created.ID, []UploadedFile{{TempPath: stagedJar, OriginalName: "paper.jar"}}, UploadOptions{})
	if svcErr != nil || upRes.UploadedCount == 0 {
		t.Fatalf("UploadFiles: %+v err=%+v", upRes, svcErr)
	}
	if _, err := svc.UploadFiles(ctx, created.ID, nil, UploadOptions{}); err == nil || err.Code != "NO_FILES" {
		t.Fatalf("UploadFiles empty: %+v", err)
	}

	// SetEntryPoint
	jarPath := "paper.jar"
	if _, err := svc.SetEntryPoint(ctx, created.ID, &jarPath); err != nil {
		t.Fatalf("SetEntryPoint valid: %+v", err)
	}
	badJar := "missing.jar"
	if _, err := svc.SetEntryPoint(ctx, created.ID, &badJar); err == nil || err.Code != "FILE_NOT_FOUND" {
		t.Fatalf("SetEntryPoint missing: %+v", err)
	}
	nonJar := "plugins/config.yml"
	if _, err := svc.SetEntryPoint(ctx, created.ID, &nonJar); err == nil || err.Code != "INVALID_FILE" {
		t.Fatalf("SetEntryPoint non-jar: %+v", err)
	}

	// CopyFile (file and dir), MoveFile (including entrypoint rename), DeleteFile
	if err := svc.CopyFile(ctx, created.ID, "plugins/config.yml", "plugins/config-copy.yml"); err != nil {
		t.Fatalf("CopyFile file: %+v", err)
	}
	if err := svc.CopyFile(ctx, created.ID, "plugins", "plugins-bak"); err != nil {
		t.Fatalf("CopyFile dir: %+v", err)
	}
	if err := svc.MoveFile(ctx, created.ID, "paper.jar", "server.jar"); err != nil {
		t.Fatalf("MoveFile entrypoint: %+v", err)
	}
	if err := svc.DeleteFile(ctx, created.ID, "plugins-bak"); err != nil {
		t.Fatalf("DeleteFile dir: %+v", err)
	}
	if err := svc.DeleteFile(ctx, created.ID, "plugins/config-copy.yml"); err != nil {
		t.Fatalf("DeleteFile file: %+v", err)
	}

	// ExtractZip through Service
	z := createZipFile(t, t.TempDir(), "import.zip", map[string]string{"eula.txt": "eula=true\n"})
	if exRes, err := svc.ExtractZip(ctx, created.ID, z, false); err != nil || exRes.FileCount == 0 {
		t.Fatalf("ExtractZip: %+v err=%+v", exRes, err)
	}

	if gf, err := svc.GetFiles(ctx, created.ID); err != nil || gf.FileCount == 0 {
		t.Fatalf("GetFiles: %+v err=%+v", gf, err)
	}

	// Manifest & SyncStatus
	manifest, svcErr := svc.GetManifest(ctx, created.ID)
	if svcErr != nil || manifest.TemplateID != created.ID || len(manifest.Files) == 0 {
		t.Fatalf("GetManifest: %+v err=%+v", manifest, svcErr)
	}
	syncStatus, svcErr := svc.GetSyncStatus(ctx, created.ID)
	if svcErr != nil || len(syncStatus) != 2 {
		t.Fatalf("GetSyncStatus: %+v err=%+v", syncStatus, svcErr)
	}

	// Deployment: AssertTemplateAccessibleOnNode, SyncToAllNodes, WaitForTemplateSync, CheckSync, EnsureSynced, HandleTemplateSyncProgress, ReconcileNodeTemplates
	if err := svc.AssertTemplateAccessibleOnNode(ctx, created.ID, "n2"); err == nil || err.Code != "TEMPLATE_NODE_RESTRICTED" {
		t.Fatalf("restricted node: %+v", err)
	}
	if err := svc.AssertTemplateAccessibleOnNode(ctx, created.ID, "n1"); err == nil || err.Code != "TEMPLATE_NOT_ON_NODE" {
		t.Fatalf("not assigned node: %+v", err)
	}

	// SyncToAllNodes with no connected nodes
	if _, err := svc.SyncToAllNodes(ctx, created.ID); err == nil || err.Code != "NO_NODES" {
		t.Fatalf("no online nodes: %+v", err)
	}

	// Register daemon n1 responding to SyncTemplate, CheckTemplate, ListTemplates, ApplyTemplate, DeleteTemplate
	var deletedOrphans []string
	reg.Register("n1", func(ev *services.ControlEvent) error {
		payload := `{}`
		switch e := ev.GetEvent().(type) {
		case *services.ControlEvent_CheckTemplate:
			payload = `{"exists":true,"inSync":true}`
		case *services.ControlEvent_ListTemplates:
			payload = `{"templates":[{"templateId":"orphan-tpl"},{"templateId":"` + created.ID + `"}]}`
		case *services.ControlEvent_DeleteTemplate:
			deletedOrphans = append(deletedOrphans, e.DeleteTemplate.GetId())
		case *services.ControlEvent_ApplyTemplate:
			payload = `{"snapshot":{"id":"snap-1","serverName":"srv-1","size":1234,"compressed":true,"path":"/snap"}}`
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true, PayloadJson: []byte(payload)},
			},
		})
		return nil
	}, func() {})

	syncStart, svcErr := svc.SyncToAllNodes(ctx, created.ID)
	if svcErr != nil || len(syncStart.Started) != 1 || syncStart.Started[0] != "n1" {
		t.Fatalf("SyncToAllNodes: %+v err=%+v", syncStart, svcErr)
	}
	if err := svc.AssertTemplateAccessibleOnNode(ctx, created.ID, "n1"); err != nil {
		t.Fatalf("AssertTemplateAccessibleOnNode after sync start: %+v", err)
	}

	// Progress events: syncing -> error -> complete
	errDetail := "disk full"
	svc.HandleTemplateSyncProgress(ctx, created.ID, "n1", "downloading", nil)
	svc.HandleTemplateSyncProgress(ctx, created.ID, "n1", "ERROR", &errDetail)
	svc.HandleTemplateSyncProgress(ctx, created.ID, "n1", "COMPLETE", nil)

	waitRes, svcErr := svc.WaitForTemplateSync(ctx, created.ID, []string{"n1"}, time.Second)
	if svcErr != nil || len(waitRes.Synced) != 1 {
		t.Fatalf("WaitForTemplateSync: %+v err=%+v", waitRes, svcErr)
	}

	exists, outdated, svcErr := svc.CheckSync(ctx, created.ID, "n1", nil)
	if svcErr != nil || !exists || outdated {
		t.Fatalf("CheckSync: exists=%v outdated=%v err=%+v", exists, outdated, svcErr)
	}
	if err := svc.EnsureSynced(ctx, created.ID, "n1", time.Second); err != nil {
		t.Fatalf("EnsureSynced already synced: %+v", err)
	}

	svc.ReconcileNodeTemplates(ctx, "n1")
	if len(deletedOrphans) != 1 || deletedOrphans[0] != "orphan-tpl" {
		t.Fatalf("ReconcileNodeTemplates deleted=%v, want [orphan-tpl]", deletedOrphans)
	}

	// JobDomain: SyncTemplate, DeployTemplate, RolloutGroupTemplate
	stub.servers = map[string]db.Server{
		"srv-1":     {ID: "srv-1", Name: "S1", NodeID: "n1", ManagementType: db.ServerManagementTypeSTANDALONE},
		"srv-group": {ID: "srv-group", Name: "SG", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP},
	}
	resumed := ""
	rolledOut := ""
	jd := JobDomain{
		Svc:    svc,
		Q:      q,
		Groups: &fakeGroupRollout{onResume: func(id string) { resumed = id }, onExec: func(id string) { rolledOut = id }},
		Pub:    events.NopPublisher{},
	}
	// Set sync status back to SYNCED after SyncTemplate starts it by using a quick pre-populated check:
	// SyncTemplate calls SyncToNodes (sets SYNCING) then WaitForTemplateSync — test with already-complete progress in a callback or cancel ctx.
	if err := (JobDomain{}).SyncTemplate(ctx, jobs.TemplateSyncArgs{}); err == nil {
		t.Fatal("expected nil svc error")
	}
	if err := (JobDomain{}).DeployTemplate(ctx, jobs.TemplateDeployArgs{}); err == nil {
		t.Fatal("expected nil svc error")
	}
	if err := jd.DeployTemplate(ctx, jobs.TemplateDeployArgs{ServerID: "srv-group", TemplateID: created.ID}); err == nil {
		t.Fatal("expected group-managed server rejection")
	}
	if err := jd.DeployTemplate(ctx, jobs.TemplateDeployArgs{Tracked: jobs.Tracked{TrackingID: "j1"}, ServerID: "srv-1", TemplateID: created.ID, CreateSnapshot: true}); err != nil {
		t.Fatalf("DeployTemplate failed: %v", err)
	}
	if err := jd.RolloutGroupTemplate(ctx, jobs.GroupTemplateRolloutArgs{Tracked: jobs.Tracked{TrackingID: "j1"}, GroupID: "grp-1"}); err != nil || rolledOut != "grp-1" {
		t.Fatalf("RolloutGroupTemplate: err=%v rolledOut=%q", err, rolledOut)
	}
	_ = resumed

	// Delete guards (in use by groups/servers, then success)
	stub.groupCount = 1
	if err := svc.Delete(ctx, created.ID); err == nil || err.Code != "TEMPLATE_IN_USE" {
		t.Fatalf("delete in-use group: %+v", err)
	}
	stub.groupCount = 0
	stub.serverCount = 1
	if err := svc.Delete(ctx, created.ID); err == nil || err.Code != "TEMPLATE_IN_USE" {
		t.Fatalf("delete in-use server: %+v", err)
	}
	stub.serverCount = 0
	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete failed: %+v", err)
	}
	if raw, _ := json.Marshal(created); len(raw) == 0 {
		t.Fatal("marshal failed")
	}
}

type fakeGroupRollout struct {
	onResume func(string)
	onExec   func(string)
}

func (f *fakeGroupRollout) ResumePendingRollout(_ context.Context, groupID string) {
	if f.onResume != nil {
		f.onResume(groupID)
	}
}

func (*fakeGroupRollout) AbandonFullRollout(context.Context, string) {}

func (f *fakeGroupRollout) ExecuteFullRollout(_ context.Context, groupID string) (map[string]any, *common.ServiceError) {
	if f.onExec != nil {
		f.onExec(groupID)
	}
	return map[string]any{"ok": true}, nil
}
