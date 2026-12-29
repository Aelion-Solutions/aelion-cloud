package templates

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

type w3TplStubDB struct {
	tplStubDB
	errBySQL map[string]error
}

func (d *w3TplStubDB) matchErr(sql string) error {
	for sub, err := range d.errBySQL {
		if err != nil && strings.Contains(sql, sub) {
			return err
		}
	}
	return nil
}

func (d *w3TplStubDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if err := d.matchErr(sql); err != nil {
		return pgconn.CommandTag{}, err
	}
	return d.tplStubDB.Exec(ctx, sql, args...)
}

func (d *w3TplStubDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := d.matchErr(sql); err != nil {
		return nil, err
	}
	return d.tplStubDB.Query(ctx, sql, args...)
}

func (d *w3TplStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := d.matchErr(sql); err != nil {
		return tplRow{scan: func(...any) error { return err }}
	}
	return d.tplStubDB.QueryRow(ctx, sql, args...)
}

type w3RolloutStub struct {
	resumed    []string
	execErr    *common.ServiceError
	execCalled int
}

func (r *w3RolloutStub) ResumePendingRollout(_ context.Context, groupID string) {
	r.resumed = append(r.resumed, groupID)
}

func (*w3RolloutStub) AbandonFullRollout(context.Context, string) {}

func (r *w3RolloutStub) ExecuteFullRollout(_ context.Context, _ string) (map[string]any, *common.ServiceError) {
	r.execCalled++
	if r.execErr != nil {
		return nil, r.execErr
	}
	return map[string]any{"ok": true}, nil
}

type w3ResumeOnlyStub struct{}

func (w3ResumeOnlyStub) ResumePendingRollout(context.Context, string) {}

func writeTestZip(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zipPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestW3TemplatesDeploymentAndJobsFlows(t *testing.T) {
	applog.InitTest()
	origStorage := StorageDir
	t.Cleanup(func() { StorageDir = origStorage })

	tplID := "tpl-w3"
	emptyTplID := "tpl-empty"
	entry := "server.jar"

	stub := &w3TplStubDB{
		tplStubDB: tplStubDB{
			templates: map[string]db.Template{},
			syncByKey: map[string]db.TemplateNodeSync{},
			servers: map[string]db.Server{
				"srv-standalone": {ID: "srv-standalone", Name: "s1", NodeID: "n1", ManagementType: db.ServerManagementTypeSTANDALONE},
				"srv-group":      {ID: "srv-group", Name: "s2", NodeID: "n1", ManagementType: db.ServerManagementTypeGROUP},
			},
		},
	}

	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	svc := NewService(q, mgr, t.TempDir())
	ctx := context.Background()

	tplDir := filepath.Join(StorageDir, tplID)
	if err := os.MkdirAll(filepath.Join(tplDir, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "server.properties"), []byte("motd=hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "plugins", "a.yml"), []byte("enabled: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(StorageDir, emptyTplID, "empty-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	scan, err := ScanTemplateDirectory(tplID)
	if err != nil {
		t.Fatal(err)
	}
	cs := scan.Checksum
	stub.templates[tplID] = db.Template{ID: tplID, Name: "Survival", MinecraftVersion: "1.21.4", Checksum: &cs, EntryPointJar: &entry, AllowedNodeIds: []byte(`["n1"]`)}
	stub.templates[emptyTplID] = db.Template{ID: emptyTplID, Name: "Empty", MinecraftVersion: "1.21.4", AllowedNodeIds: []byte(`["n-other"]`)}
	stub.templates["tpl-nodir"] = db.Template{ID: "tpl-nodir", Name: "NoDir", MinecraftVersion: "1.21.4"}

	// Daemon responder controllable per test step.
	var syncRespSuccess = true
	var syncRespErr *string
	var checkPayload = `{"exists":true,"in_sync":false}`
	var applySuccess = true
	var applyErr *string
	var listPayload = `{"templates":[{"templateId":""},{"templateId":"orphan-tpl"}]}`

	reg.Register("n1", func(ev *services.ControlEvent) error {
		resp := &services.ControlResponse{CorrelationId: ev.GetCorrelationId(), Success: true}
		switch ev.GetEvent().(type) {
		case *services.ControlEvent_SyncTemplate:
			resp.Success = syncRespSuccess
			resp.Error = syncRespErr
			if syncRespSuccess {
				// Mark synced immediately so WaitForTemplateSync completes without polling sleep.
				stub.mu.Lock()
				stub.syncByKey[tplID+":n1"] = db.TemplateNodeSync{
					ID: "s1", TemplateID: tplID, NodeID: "n1", Status: db.TemplateSyncStateSYNCED, Checksum: &cs,
				}
				stub.mu.Unlock()
			}
		case *services.ControlEvent_CheckTemplate:
			resp.PayloadJson = []byte(checkPayload)
		case *services.ControlEvent_ApplyTemplate:
			resp.Success = applySuccess
			resp.Error = applyErr
		case *services.ControlEvent_ListTemplates:
			resp.PayloadJson = []byte(listPayload)
		}
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	// 1. Archive edge cases: empty checksum, missing dir, empty dir, nested archive creation + cache hit.
	if p, err := BuildTemplateArchive(tplID, ""); err != nil || p != "" {
		t.Fatalf("empty checksum archive: %q %v", p, err)
	}
	if _, err := BuildTemplateArchive("missing-dir", "abc"); err == nil {
		t.Fatal("expected error for missing template dir")
	}
	if p, err := BuildTemplateArchive(tplID, cs); err != nil || p == "" {
		t.Fatalf("BuildTemplateArchive failed: %q %v", p, err)
	}
	if p2, err := BuildTemplateArchive(tplID, cs); err != nil || p2 == "" {
		t.Fatalf("BuildTemplateArchive cache hit failed: %q %v", p2, err)
	}

	// 2. AssertTemplateAccessibleOnNode error branches.
	if err := svc.AssertTemplateAccessibleOnNode(ctx, "missing", "n1"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("AssertTemplateAccessibleOnNode missing: %+v", err)
	}
	if err := svc.AssertTemplateAccessibleOnNode(ctx, tplID, "n-denied"); err == nil || err.Code != "TEMPLATE_NODE_RESTRICTED" {
		t.Fatalf("AssertTemplateAccessibleOnNode restricted: %+v", err)
	}
	if err := svc.AssertTemplateAccessibleOnNode(ctx, tplID, "n1"); err == nil || err.Code != "TEMPLATE_NOT_ON_NODE" {
		t.Fatalf("AssertTemplateAccessibleOnNode not assigned: %+v", err)
	}
	dbErr := errors.New("db fail")
	stub.errBySQL = map[string]error{"GetTemplateAllowedNodeIDs": dbErr}
	if err := svc.AssertTemplateAccessibleOnNode(ctx, tplID, "n1"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("AssertTemplateAccessibleOnNode db err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetTemplateNodeSync": dbErr}
	if err := svc.AssertTemplateAccessibleOnNode(ctx, tplID, "n1"); err == nil || err.Code != "TEMPLATE_NOT_ON_NODE" {
		t.Fatalf("AssertTemplateAccessibleOnNode sync db err: %+v", err)
	}
	stub.errBySQL = nil

	// 3. SyncToNodes & SyncToAllNodes edge cases.
	if _, err := svc.SyncToNodes(ctx, "missing", []string{"n1"}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("SyncToNodes missing: %+v", err)
	}
	if _, err := svc.SyncToNodes(ctx, "tpl-nodir", []string{"n1"}); err == nil || err.Code != "MANIFEST_ERROR" {
		t.Fatalf("SyncToNodes nodir: %+v", err)
	}
	if _, err := svc.SyncToNodes(ctx, emptyTplID, []string{"n1"}); err == nil || err.Code != "MANIFEST_EMPTY" {
		t.Fatalf("SyncToNodes empty: %+v", err)
	}
	// Offline node + daemon reject with custom message.
	rejMsg := "disk full"
	syncRespSuccess = false
	syncRespErr = &rejMsg
	resFail, svcErr := svc.SyncToNodes(ctx, tplID, []string{"n-offline", "n1"})
	if svcErr != nil || len(resFail.Failed) != 2 || resFail.Failed[1].Error != "disk full" {
		t.Fatalf("SyncToNodes failures: %+v %+v", resFail, svcErr)
	}
	syncRespSuccess = true
	syncRespErr = nil

	if _, err := svc.SyncToAllNodes(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("SyncToAllNodes missing: %+v", err)
	}
	if _, err := svc.SyncToAllNodes(ctx, emptyTplID); err == nil || err.Code != "NO_ALLOWED_NODES" {
		t.Fatalf("SyncToAllNodes no allowed online: %+v", err)
	}

	// 4. WaitForTemplateSync: empty, ERROR with message, ctx canceled, tiny timeout expiry, DB error.
	if _, err := svc.WaitForTemplateSync(ctx, tplID, nil, 0); err != nil {
		t.Fatalf("WaitForTemplateSync empty: %+v", err)
	}
	errMsg := "checksum bad"
	stub.syncByKey[tplID+":n-err"] = db.TemplateNodeSync{TemplateID: tplID, NodeID: "n-err", Status: db.TemplateSyncStateERROR, ErrorMessage: &errMsg}
	if _, err := svc.WaitForTemplateSync(ctx, tplID, []string{"n-err"}, time.Second); err == nil || err.Code != "SYNC_FAILED" || err.Message != errMsg {
		t.Fatalf("WaitForTemplateSync error row: %+v", err)
	}
	stub.syncByKey[tplID+":n-pend"] = db.TemplateNodeSync{TemplateID: tplID, NodeID: "n-pend", Status: db.TemplateSyncStateSYNCING}
	cCtx, cCancel := context.WithCancel(ctx)
	cCancel()
	if _, err := svc.WaitForTemplateSync(cCtx, tplID, []string{"n-pend"}, time.Second); err == nil || err.Code != "SYNC_TIMEOUT" {
		t.Fatalf("WaitForTemplateSync canceled: %+v", err)
	}
	if _, err := svc.WaitForTemplateSync(ctx, tplID, []string{"n-pend"}, time.Nanosecond); err == nil || err.Code != "SYNC_TIMEOUT" {
		t.Fatalf("WaitForTemplateSync expired: %+v", err)
	}
	stub.errBySQL = map[string]error{"ListTemplateNodeSyncForNodes": dbErr}
	if _, err := svc.WaitForTemplateSync(ctx, tplID, []string{"n1"}, time.Second); err == nil || err.Code != "SYNC_TIMEOUT" {
		t.Fatalf("WaitForTemplateSync db err: %+v", err)
	}
	stub.errBySQL = nil

	// 5. CheckSync: legacy JSON, invalid JSON, daemon offline, not found, DB error.
	if _, _, err := svc.CheckSync(ctx, "missing", "n1", nil); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("CheckSync missing: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetTemplateChecksum": dbErr}
	if _, _, err := svc.CheckSync(ctx, tplID, "n1", nil); err == nil || err.Code != "CHECK_ERROR" {
		t.Fatalf("CheckSync db err: %+v", err)
	}
	stub.errBySQL = nil
	if ex, out, err := svc.CheckSync(ctx, tplID, "n1", &cs); err != nil || !ex || !out {
		t.Fatalf("CheckSync legacy outdated: ex=%v out=%v err=%+v", ex, out, err)
	}
	checkPayload = `not-json`
	if ex, out, err := svc.CheckSync(ctx, tplID, "n1", nil); err != nil || ex || !out {
		t.Fatalf("CheckSync bad json: ex=%v out=%v err=%+v", ex, out, err)
	}
	if ex, out, err := svc.CheckSync(ctx, tplID, "n-offline", nil); err != nil || ex || !out {
		t.Fatalf("CheckSync offline: ex=%v out=%v err=%+v", ex, out, err)
	}

	// 6. EnsureSynced: not found, DB err, already SYNCED fast return, SYNCING -> wait, outdated -> sync+wait.
	if err := svc.EnsureSynced(ctx, "missing", "n1", time.Second); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("EnsureSynced missing: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetTemplateChecksum": dbErr}
	if err := svc.EnsureSynced(ctx, tplID, "n1", time.Second); err == nil || err.Code != "ENSURE_SYNC_ERROR" {
		t.Fatalf("EnsureSynced db err: %+v", err)
	}
	stub.errBySQL = nil
	stub.syncByKey[tplID+":n1"] = db.TemplateNodeSync{TemplateID: tplID, NodeID: "n1", Status: db.TemplateSyncStateSYNCED, Checksum: &cs}
	if err := svc.EnsureSynced(ctx, tplID, "n1", time.Second); err != nil {
		t.Fatalf("EnsureSynced fast path: %+v", err)
	}
	// Outdated path triggers SyncToNodes + WaitForTemplateSync.
	delete(stub.syncByKey, tplID+":n1")
	checkPayload = `{"exists":true,"inSync":false}`
	if err := svc.EnsureSynced(ctx, tplID, "n1", 2*time.Second); err != nil {
		t.Fatalf("EnsureSynced outdated->sync failed: %+v", err)
	}
	// Currently SYNCING -> WaitForTemplateSync fails on canceled ctx.
	stub.syncByKey[tplID+":n1"] = db.TemplateNodeSync{TemplateID: tplID, NodeID: "n1", Status: db.TemplateSyncStateSYNCING}
	if err := svc.EnsureSynced(cCtx, tplID, "n1", time.Second); err == nil || err.Code != "SYNC_TIMEOUT" {
		t.Fatalf("EnsureSynced syncing canceled: %+v", err)
	}

	// 7. finalizeTemplateSyncComplete: outdated -> ERROR, in-sync -> SYNCED.
	checkPayload = `{"exists":true,"inSync":false}`
	svc.finalizeTemplateSyncComplete(ctx, tplID, "n1")
	if stub.syncByKey[tplID+":n1"].Status != db.TemplateSyncStateERROR {
		t.Fatalf("expected ERROR on checksum mismatch, got %v", stub.syncByKey[tplID+":n1"].Status)
	}
	checkPayload = `{"exists":true,"inSync":true}`
	svc.finalizeTemplateSyncComplete(ctx, tplID, "n1")
	if stub.syncByKey[tplID+":n1"].Status != db.TemplateSyncStateSYNCED {
		t.Fatalf("expected SYNCED on match, got %v", stub.syncByKey[tplID+":n1"].Status)
	}

	// 8. ReconcileNodeTemplates edge cases: invalid json, offline, DB error, empty id skipped.
	svc.ReconcileNodeTemplates(ctx, "n-offline")
	svc.ReconcileNodeTemplates(ctx, "n1")
	listPayload = `{bad-json`
	svc.ReconcileNodeTemplates(ctx, "n1")
	listPayload = `{"templates":[{"templateId":"orphan"}]}`
	stub.errBySQL = map[string]error{"ListAllTemplateIDs": dbErr}
	svc.ReconcileNodeTemplates(ctx, "n1")
	stub.errBySQL = nil

	// 9. JobDomain: SyncTemplate, DeployTemplate, RolloutGroupTemplate, Applier.ApplyTemplate.
	rolloutStub := &w3RolloutStub{}
	jd := JobDomain{Svc: svc, Q: q, Groups: rolloutStub}
	if err := (JobDomain{}).SyncTemplate(ctx, jobs.TemplateSyncArgs{}); err == nil {
		t.Fatal("expected nil svc error")
	}
	if err := jd.SyncTemplate(ctx, jobs.TemplateSyncArgs{
		Tracked: jobs.Tracked{TrackingID: "trk-1"}, TemplateID: tplID, NodeIDs: []string{"n1"}, GroupID: "grp-1",
	}); err != nil {
		t.Fatalf("SyncTemplate explicit nodes failed: %v", err)
	}
	if len(rolloutStub.resumed) != 1 || rolloutStub.resumed[0] != "grp-1" {
		t.Fatalf("expected ResumePendingRollout called, got %v", rolloutStub.resumed)
	}
	if err := jd.SyncTemplate(ctx, jobs.TemplateSyncArgs{TemplateID: tplID}); err != nil {
		t.Fatalf("SyncTemplate all nodes failed: %v", err)
	}
	if err := jd.SyncTemplate(ctx, jobs.TemplateSyncArgs{TemplateID: tplID, NodeIDs: []string{"n-offline"}}); err == nil {
		t.Fatal("expected SyncTemplate failed node error")
	}
	if err := jd.SyncTemplate(ctx, jobs.TemplateSyncArgs{TemplateID: "missing", NodeIDs: []string{"n1"}}); err == nil {
		t.Fatal("expected SyncTemplate not found error")
	}

	if err := (JobDomain{}).DeployTemplate(ctx, jobs.TemplateDeployArgs{}); err == nil {
		t.Fatal("expected DeployTemplate nil svc error")
	}
	if err := jd.DeployTemplate(ctx, jobs.TemplateDeployArgs{ServerID: "missing"}); err == nil {
		t.Fatal("expected DeployTemplate missing server")
	}
	if err := jd.DeployTemplate(ctx, jobs.TemplateDeployArgs{ServerID: "srv-group"}); err == nil {
		t.Fatal("expected DeployTemplate group server rejected")
	}
	applySuccess = false
	if err := jd.DeployTemplate(ctx, jobs.TemplateDeployArgs{ServerID: "srv-standalone", TemplateID: tplID}); err == nil {
		t.Fatal("expected DeployTemplate daemon rejected")
	}
	applySuccess = true
	stub.errBySQL = map[string]error{"UpdateServerTemplateAssignment": dbErr}
	if err := jd.DeployTemplate(ctx, jobs.TemplateDeployArgs{ServerID: "srv-standalone", TemplateID: tplID}); err == nil {
		t.Fatal("expected DeployTemplate db update err")
	}
	stub.errBySQL = nil

	if err := (JobDomain{}).RolloutGroupTemplate(ctx, jobs.GroupTemplateRolloutArgs{}); err == nil {
		t.Fatal("expected RolloutGroupTemplate nil groups err")
	}
	if err := (JobDomain{Groups: w3ResumeOnlyStub{}}).RolloutGroupTemplate(ctx, jobs.GroupTemplateRolloutArgs{}); err == nil {
		t.Fatal("expected RolloutGroupTemplate missing ExecuteFullRollout err")
	}
	rolloutStub.execErr = common.Err("rollout failed", "ERR")
	if err := jd.RolloutGroupTemplate(ctx, jobs.GroupTemplateRolloutArgs{GroupID: "g1"}); err == nil {
		t.Fatal("expected RolloutGroupTemplate exec err")
	}
}

func TestW3TemplatesCRUDFilesAndSyncErrors(t *testing.T) {
	applog.InitTest()
	origStorage := StorageDir
	t.Cleanup(func() { StorageDir = origStorage })

	tplID := "tpl-files"
	entryJar := "plugins/app.jar"
	maint := db.PersistedNodeStatusMAINTENANCE
	errStat := db.PersistedNodeStatusERROR
	stub := &w3TplStubDB{
		tplStubDB: tplStubDB{
			templates: map[string]db.Template{
				tplID: {ID: tplID, Name: "FilesTpl", MinecraftVersion: "1.21.4", EntryPointJar: &entryJar, DefaultConfig: []byte(`{}`)},
			},
			nodesBasic: []db.ListNodesBasicRow{
				{ID: "n1", Name: "N1", Status: &maint},
				{ID: "n2", Name: "N2", Status: &errStat},
				{ID: "n3", Name: "N3"},
			},
		},
	}

	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	svc := NewService(q, mgr, t.TempDir())
	ctx := context.Background()
	dbErr := errors.New("db fail")

	tplDir := filepath.Join(StorageDir, tplID)
	if err := os.MkdirAll(filepath.Join(tplDir, "plugins", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "plugins", "app.jar"), []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "plugins", "sub", "cfg.yml"), []byte("k: v\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// ExtractZip with clearExisting=true and nested dirs + zip security error + invalid zip.
	zipPath := filepath.Join(t.TempDir(), "pack.zip")
	writeTestZip(t, zipPath, map[string]string{
		"nested/config.yml": "a: 1\n",
		"server.properties": "motd=zip\n",
	})
	if res, err := svc.ExtractZip(ctx, tplID, zipPath, true); err != nil || len(res.Files) == 0 {
		t.Fatalf("ExtractZip clearExisting failed: %+v %+v", res, err)
	}
	// Bad zip path -> EXTRACT_ERROR.
	if _, err := svc.ExtractZip(ctx, tplID, filepath.Join(t.TempDir(), "missing.zip"), false); err == nil || err.Code != "EXTRACT_ERROR" {
		t.Fatalf("ExtractZip missing zip: %+v", err)
	}
	// Zip traversal -> ZipSecurityError.
	badZip := filepath.Join(t.TempDir(), "evil.zip")
	writeTestZip(t, badZip, map[string]string{"../escape.txt": "nope"})
	if _, err := svc.ExtractZip(ctx, tplID, badZip, false); err == nil {
		t.Fatal("expected traversal zip rejected")
	}

	// CopyFile directory recursively + MoveFile directory updating EntryPointJar prefix + MoveFile direct EntryPointJar.
	if err := os.MkdirAll(filepath.Join(tplDir, "dirA", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "dirA", "deep", "app.jar"), []byte("jar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := svc.CopyFile(ctx, tplID, "dirA", "dirB"); err != nil {
		t.Fatalf("CopyFile dir failed: %+v", err)
	}
	if err := svc.CopyFile(ctx, tplID, "dirA", "dirB"); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("CopyFile conflict: %+v", err)
	}
	ep1 := "dirA/deep/app.jar"
	tRow := stub.templates[tplID]
	tRow.EntryPointJar = &ep1
	stub.templates[tplID] = tRow
	if err := svc.MoveFile(ctx, tplID, "dirA", "dirC"); err != nil {
		t.Fatalf("MoveFile dir updating entry prefix failed: %+v", err)
	}
	ep2 := "dirC/deep/app.jar"
	tRow.EntryPointJar = &ep2
	stub.templates[tplID] = tRow
	if err := svc.MoveFile(ctx, tplID, "dirC/deep/app.jar", "dirC/deep/main.jar"); err != nil {
		t.Fatalf("MoveFile exact entry jar failed: %+v", err)
	}
	if err := svc.MoveFile(ctx, tplID, "dirC/deep/main.jar", "dirC/deep/main.jar"); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("MoveFile target exists: %+v", err)
	}

	// moveUploadedFileIntoRoot error when source missing.
	tmpRootDir := t.TempDir()
	tmpRoot, rootErr := os.OpenRoot(tmpRootDir)
	if rootErr != nil {
		t.Fatal(rootErr)
	}
	defer func() { _ = tmpRoot.Close() }()
	if err := moveUploadedFileIntoRoot(tmpRoot, filepath.Join(t.TempDir(), "no-such-file"), "dest"); err == nil {
		t.Fatal("expected moveUploadedFileIntoRoot error on missing source")
	}
	// UploadFiles validation errors: empty files, disallowed extension, invalid target path.
	if _, err := svc.UploadFiles(ctx, tplID, nil, UploadOptions{}); err == nil || err.Code != "NO_FILES" {
		t.Fatalf("UploadFiles empty: %+v", err)
	}
	if _, err := svc.UploadFiles(ctx, tplID, []UploadedFile{{TempPath: "x", OriginalName: "bad.exe"}}, UploadOptions{}); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("UploadFiles bad path: %+v", err)
	}
	// CompressPaths empty paths + WriteFileContent too large / non-editable + DeleteFile missing + CreateFolder.
	if _, _, err := svc.CompressPaths(ctx, tplID, nil); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("CompressPaths empty: %+v", err)
	}
	if _, err := svc.WriteFileContent(ctx, tplID, "bad.exe", "hi"); err == nil || err.Code != "NOT_EDITABLE" {
		t.Fatalf("WriteFileContent not editable: %+v", err)
	}
	if _, err := svc.WriteFileContent(ctx, tplID, "big.yml", strings.Repeat("a", MaxEditableFileSize+1)); err == nil || err.Code != "CONTENT_TOO_LARGE" {
		t.Fatalf("WriteFileContent too large: %+v", err)
	}
	if err := svc.DeleteFile(ctx, tplID, "does-not-exist.yml"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("DeleteFile missing: %+v", err)
	}
	if err := svc.CreateFolder(ctx, tplID, "newfolder/nested"); err != nil {
		t.Fatalf("CreateFolder failed: %+v", err)
	}
	if err := svc.DeleteFile(ctx, tplID, "newfolder"); err != nil {
		t.Fatalf("DeleteFile dir failed: %+v", err)
	}

	// CRUD Create with proxy/lobby defaults + Update version/category/software + GetSyncStatus nodeLiveStatus.
	if _, err := svc.Create(ctx, CreateInput{Name: "ProxyTpl", Type: "proxy", DefaultConfig: map[string]any{"memory": float64(512)}}); err != nil {
		t.Fatalf("Create proxy defaults: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "LobbyTpl", Type: "lobby", Version: "1.21.4", DefaultConfig: map[string]any{"memory": float64(1024)}}); err != nil {
		t.Fatalf("Create lobby defaults: %+v", err)
	}
	statuses, svcErr := svc.GetSyncStatus(ctx, tplID)
	if svcErr != nil || len(statuses) != 3 || statuses[0].NodeStatus != "maintenance" || statuses[1].NodeStatus != "error" || statuses[2].NodeStatus != "offline" {
		t.Fatalf("GetSyncStatus node statuses: %+v %+v", statuses, svcErr)
	}

	// DB error branches across CRUD / sync / files.
	stub.errBySQL = map[string]error{"ListTemplates": dbErr}
	if _, err := svc.FindAll(ctx); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindAll err: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetTemplateByID": dbErr}
	if _, err := svc.FindByID(ctx, tplID); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("FindByID err: %+v", err)
	}
	if _, err := svc.GetManifest(ctx, tplID); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("GetManifest err: %+v", err)
	}
	if _, err := svc.GetSyncStatus(ctx, tplID); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("GetSyncStatus err: %+v", err)
	}
	if _, err := svc.GetFiles(ctx, tplID); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("GetFiles err: %+v", err)
	}
	if _, err := svc.UploadFiles(ctx, tplID, nil, UploadOptions{}); err == nil || err.Code != "UPLOAD_ERROR" {
		t.Fatalf("UploadFiles err: %+v", err)
	}
	if _, err := svc.ExtractZip(ctx, tplID, zipPath, false); err == nil || err.Code != "EXTRACT_ERROR" {
		t.Fatalf("ExtractZip err: %+v", err)
	}
	if _, err := svc.WriteFileContent(ctx, tplID, "a.yml", "x"); err == nil || err.Code != "WRITE_ERROR" {
		t.Fatalf("WriteFileContent err: %+v", err)
	}
	if err := svc.DeleteFile(ctx, tplID, "a.yml"); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("DeleteFile err: %+v", err)
	}
	if err := svc.MoveFile(ctx, tplID, "a.yml", "b.yml"); err == nil || err.Code != "MOVE_ERROR" {
		t.Fatalf("MoveFile err: %+v", err)
	}
	if err := svc.CopyFile(ctx, tplID, "a.yml", "b.yml"); err == nil || err.Code != "COPY_ERROR" {
		t.Fatalf("CopyFile err: %+v", err)
	}
	if err := svc.CreateFolder(ctx, tplID, "x"); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("CreateFolder err: %+v", err)
	}
	if _, err := svc.Update(ctx, tplID, UpdateInput{}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update err: %+v", err)
	}
	epArg := "a.jar"
	if _, err := svc.SetEntryPoint(ctx, tplID, &epArg); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("SetEntryPoint err: %+v", err)
	}
	if err := svc.Delete(ctx, tplID); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete err: %+v", err)
	}
	stub.errBySQL = map[string]error{"ListTemplateNodeSyncRows": dbErr}
	if _, err := svc.FindByID(ctx, tplID); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("mapTemplateRow sync err: %+v", err)
	}
	if _, err := svc.GetSyncStatus(ctx, tplID); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("GetSyncStatus syncRows err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CountServersUsingTemplate": dbErr}
	if _, err := svc.FindByID(ctx, tplID); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("mapTemplateRow servers err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CountGroupsUsingTemplate": dbErr}
	if _, err := svc.FindByID(ctx, tplID); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("mapTemplateRow groups err: %+v", err)
	}
	stub.errBySQL = map[string]error{"ListNodesBasic": dbErr}
	if _, err := svc.GetSyncStatus(ctx, tplID); err == nil || err.Code != "FETCH_ERROR" {
		t.Fatalf("GetSyncStatus nodes err: %+v", err)
	}
	validCfg := map[string]any{"memory": float64(1024)}
	stub.errBySQL = map[string]error{"FindTemplateByName": dbErr}
	if _, err := svc.Create(ctx, CreateInput{Name: "Fresh", Type: "java", DefaultConfig: validCfg}); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create find err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CreateTemplate": dbErr}
	if _, err := svc.Create(ctx, CreateInput{Name: "Fresh", Type: "java", DefaultConfig: validCfg}); err == nil || err.Code != "CREATE_ERROR" {
		t.Fatalf("Create insert err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateTemplateFileMetadata": dbErr}
	if _, err := svc.finalizeFileMutation(ctx, tplID); err == nil || err.Code != "UPLOAD_ERROR" {
		t.Fatalf("finalizeFileMutation update err: %+v", err)
	}
	stub.errBySQL = map[string]error{"FindTemplateByNameExcludingID": dbErr}
	newName := "Renamed"
	if _, err := svc.Update(ctx, tplID, UpdateInput{Name: &newName}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update name check err: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateTemplate": dbErr}
	desc := "updated desc"
	if _, err := svc.Update(ctx, tplID, UpdateInput{Description: &desc}); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("Update save err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CountGroupsUsingTemplate": dbErr}
	if err := svc.Delete(ctx, tplID); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete groups count err: %+v", err)
	}
	stub.errBySQL = map[string]error{"CountServersUsingTemplate": dbErr}
	if err := svc.Delete(ctx, tplID); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete servers count err: %+v", err)
	}
	stub.errBySQL = map[string]error{"DeleteTemplate": dbErr}
	if err := svc.Delete(ctx, tplID); err == nil || err.Code != "DELETE_ERROR" {
		t.Fatalf("Delete exec err: %+v", err)
	}
	stub.errBySQL = nil

	// Update validation branches: invalid software/category/version/compatibility & Version fallback.
	badSw := "notreal"
	if _, err := svc.Update(ctx, tplID, UpdateInput{ServerSoftware: &badSw}); err == nil || err.Code != "INVALID_SOFTWARE" {
		t.Fatalf("Update bad sw: %+v", err)
	}
	badCat := "notreal"
	if _, err := svc.Update(ctx, tplID, UpdateInput{Category: &badCat}); err == nil || err.Code != "INVALID_CATEGORY" {
		t.Fatalf("Update bad cat: %+v", err)
	}
	badVer := "!!!"
	if _, err := svc.Update(ctx, tplID, UpdateInput{Version: &badVer}); err == nil || err.Code != "INVALID_VERSION" {
		t.Fatalf("Update bad ver: %+v", err)
	}
	if _, err := svc.Update(ctx, tplID, UpdateInput{}); err == nil || err.Code != "NO_UPDATES" {
		t.Fatalf("Update no updates: %+v", err)
	}
	velSw := "velocity"
	survCat := "survival"
	if _, err := svc.Update(ctx, tplID, UpdateInput{ServerSoftware: &velSw, Category: &survCat}); err == nil || err.Code != "INVALID_COMPATIBILITY" {
		t.Fatalf("Update bad compat: %+v", err)
	}
	// SetEntryPoint validation & DB error branches.
	if _, err := svc.SetEntryPoint(ctx, "missing", nil); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("SetEntryPoint missing: %+v", err)
	}
	stub.errBySQL = map[string]error{"UpdateTemplateEntryPoint": dbErr}
	if _, err := svc.SetEntryPoint(ctx, tplID, nil); err == nil || err.Code != "UPDATE_ERROR" {
		t.Fatalf("SetEntryPoint update err: %+v", err)
	}
	stub.errBySQL = nil
	// CompressPaths error on missing file + multi-path zip ("files.zip") + ExtractZipToTemplate zip bomb & dir entry.
	if _, _, err := svc.CompressPaths(ctx, tplID, []string{"no-such-file.yml"}); err == nil || err.Code != "ZIP_ERROR" {
		t.Fatalf("CompressPaths missing: %+v", err)
	}
	if err := os.MkdirAll(filepath.Join(tplDir, "dirB"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tplDir, "dirC"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "dirB", "b.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "dirC", "c.txt"), []byte("gamma"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fname, zbytes, err := svc.CompressPaths(ctx, tplID, []string{"dirB", "dirC"}); err != nil || fname != "files.zip" || len(zbytes) == 0 {
		t.Fatalf("CompressPaths multi-dir: %q len=%d err=%+v", fname, len(zbytes), err)
	}
	// CopyFile directory path (copyTemplateDir) + MoveFile/CopyFile/CreateFolder/Write/Read/Delete validation branches.
	if err := svc.CopyFile(ctx, tplID, "dirB", "dirB-copy"); err != nil {
		t.Fatalf("CopyFile dir failed: %+v", err)
	}
	if err := svc.CopyFile(ctx, tplID, "dirB", "dirB-copy"); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("CopyFile conflict: %+v", err)
	}
	if err := svc.CopyFile(ctx, tplID, "no-such-src", "dst"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("CopyFile missing src: %+v", err)
	}
	if err := svc.CopyFile(ctx, "missing", "dirB", "dirB-2"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("CopyFile missing tpl: %+v", err)
	}
	if err := svc.CopyFile(ctx, tplID, "..", "dst"); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("CopyFile bad src: %+v", err)
	}
	if err := svc.MoveFile(ctx, "missing", "dirB", "dst"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("MoveFile missing tpl: %+v", err)
	}
	if err := svc.MoveFile(ctx, tplID, "..", "dst"); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("MoveFile bad src: %+v", err)
	}
	if err := svc.MoveFile(ctx, tplID, "no-such-src", "dst"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("MoveFile missing src: %+v", err)
	}
	if err := svc.MoveFile(ctx, tplID, "dirB", "dirB-copy"); err == nil || err.Code != "CONFLICT" {
		t.Fatalf("MoveFile conflict: %+v", err)
	}
	if err := svc.CreateFolder(ctx, "missing", "x"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("CreateFolder missing tpl: %+v", err)
	}
	if err := svc.CreateFolder(ctx, tplID, ".."); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("CreateFolder bad path: %+v", err)
	}
	if _, err := svc.WriteFileContent(ctx, "missing", "a.yml", "hi"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("WriteFileContent missing tpl: %+v", err)
	}
	if _, err := svc.WriteFileContent(ctx, tplID, "..", "hi"); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("WriteFileContent bad path: %+v", err)
	}
	if _, err := svc.ReadFileContent(ctx, "missing", "a.yml"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("ReadFileContent missing tpl: %+v", err)
	}
	if _, err := svc.ReadFileContent(ctx, tplID, ".."); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("ReadFileContent bad path: %+v", err)
	}
	if err := svc.DeleteFile(ctx, "missing", "a.yml"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("DeleteFile missing tpl: %+v", err)
	}
	if err := svc.DeleteFile(ctx, tplID, ".."); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("DeleteFile bad path: %+v", err)
	}
	if _, err := svc.GetDownloadPath(ctx, tplID, "../escape"); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("GetDownloadPath bad path: %+v", err)
	}
	if _, err := svc.GetDownloadPath(ctx, "../evil", "a.txt"); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("GetDownloadPath bad tplID: %+v", err)
	}
	if _, err := svc.GetDownloadPath(ctx, tplID, "no-such-dl.txt"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("GetDownloadPath missing: %+v", err)
	}
	if dlp, err := svc.GetDownloadPath(ctx, tplID, "dirB/b.txt"); err != nil || dlp == "" {
		t.Fatalf("GetDownloadPath ok: %q %+v", dlp, err)
	}
	if IsPathSafe("../evil", "a.txt") || IsPathSafe(".", "a.txt") {
		t.Fatal("IsPathSafe should reject traversal/dot template IDs")
	}
	if _, err := svc.UploadFiles(ctx, "missing", nil, UploadOptions{}); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("UploadFiles missing tpl: %+v", err)
	}
	if _, err := svc.UploadFiles(ctx, tplID, nil, UploadOptions{}); err == nil || err.Code != "NO_FILES" {
		t.Fatalf("UploadFiles no files: %+v", err)
	}

	// BuildTemplateArchive: empty checksum, bad ID/checksum, missing dir, empty dir, build new, cached hit.
	if p, err := BuildTemplateArchive(tplID, ""); err != nil || p != "" {
		t.Fatalf("BuildTemplateArchive empty checksum: %q %v", p, err)
	}
	if _, err := BuildTemplateArchive("../evil", "chk1"); err == nil {
		t.Fatal("BuildTemplateArchive bad tplID expected err")
	}
	if _, err := BuildTemplateArchive(tplID, "../evil"); err == nil {
		t.Fatal("BuildTemplateArchive bad checksum expected err")
	}
	if _, err := BuildTemplateArchive("no-such-tpl-dir", "chk1"); err == nil {
		t.Fatal("BuildTemplateArchive missing dir expected err")
	}
	emptyTplDir := filepath.Join(StorageDir, "tpl-empty-arch")
	if err := os.MkdirAll(emptyTplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if p, err := BuildTemplateArchive("tpl-empty-arch", "chk1"); err != nil || p != "" {
		t.Fatalf("BuildTemplateArchive empty dir: %q %v", p, err)
	}
	arch1, err := BuildTemplateArchive(tplID, "chk-w3")
	if err != nil || arch1 == "" {
		t.Fatalf("BuildTemplateArchive build failed: %q %v", arch1, err)
	}
	arch2, err := BuildTemplateArchive(tplID, "chk-w3")
	if err != nil || arch2 != arch1 {
		t.Fatalf("BuildTemplateArchive cache hit failed: %q %v", arch2, err)
	}

	// validateCreate branches: empty name, bad software, bad category, bad version, bad compat, missing memory.
	if _, err := svc.Create(ctx, CreateInput{Name: "   "}); err == nil || err.Code != "INVALID_NAME" {
		t.Fatalf("Create empty name: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "T", ServerSoftware: "bogus", DefaultConfig: map[string]any{"memory": float64(512)}}); err == nil || err.Code != "INVALID_SOFTWARE" {
		t.Fatalf("Create bad sw: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "T", ServerSoftware: "paper", Category: "bogus", DefaultConfig: map[string]any{"memory": float64(512)}}); err == nil || err.Code != "INVALID_CATEGORY" {
		t.Fatalf("Create bad cat: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "T", ServerSoftware: "paper", Category: "survival", MinecraftVersion: "???", DefaultConfig: map[string]any{"memory": float64(512)}}); err == nil || err.Code != "INVALID_VERSION" {
		t.Fatalf("Create bad ver: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "T", ServerSoftware: "velocity", Category: "survival", MinecraftVersion: "3.3.0", DefaultConfig: map[string]any{"memory": float64(512)}}); err == nil || err.Code != "INVALID_COMPATIBILITY" {
		t.Fatalf("Create bad compat: %+v", err)
	}
	if _, err := svc.Create(ctx, CreateInput{Name: "T", ServerSoftware: "paper", Category: "survival", MinecraftVersion: "1.21.4", DefaultConfig: map[string]any{}}); err == nil || err.Code != "INVALID_DEFAULT_CONFIG" {
		t.Fatalf("Create missing memory: %+v", err)
	}

	// CheckSync & EnsureSynced branches (not found, DB err, protojson fallback, invalid json, already synced, offline).
	if _, _, err := svc.CheckSync(ctx, "missing", "n-offline", nil); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("CheckSync missing: %+v", err)
	}
	if err := svc.EnsureSynced(ctx, "missing", "n-offline", time.Second); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("EnsureSynced missing: %+v", err)
	}
	stub.errBySQL = map[string]error{"GetTemplateChecksum": dbErr}
	if _, _, err := svc.CheckSync(ctx, tplID, "n-offline", nil); err == nil || err.Code != "CHECK_ERROR" {
		t.Fatalf("CheckSync db err: %+v", err)
	}
	if err := svc.EnsureSynced(ctx, tplID, "n-offline", time.Second); err == nil || err.Code != "ENSURE_SYNC_ERROR" {
		t.Fatalf("EnsureSynced db err: %+v", err)
	}
	stub.errBySQL = nil
	// Register a mock node responder for CheckSync legacy JSON + invalid JSON + inSync responses.
	checkRespPayload := `{"exists":true,"inSync":true}`
	reg.Register("n-chk", func(ev *services.ControlEvent) error {
		go reg.HandleDaemonEvent("n-chk", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: &services.ControlResponse{
					CorrelationId: ev.GetCorrelationId(),
					Success:       true,
					PayloadJson:   []byte(checkRespPayload),
				},
			},
		})
		return nil
	}, func() {})
	mgr.RegisterNode("n-chk")
	expChk := "sha-expected"
	if ex, out, err := svc.CheckSync(ctx, tplID, "n-chk", &expChk); err != nil || !ex || out {
		t.Fatalf("CheckSync inSync: ex=%v out=%v err=%+v", ex, out, err)
	}
	if err := svc.EnsureSynced(ctx, tplID, "n-chk", time.Second); err != nil {
		t.Fatalf("EnsureSynced already inSync via CheckSync: %+v", err)
	}
	// Duplicate JSON key makes protojson fail while encoding/json succeeds -> hits legacy fallback!
	checkRespPayload = `{"exists":true,"in_sync":false,"inSync":false}`
	if ex, out, err := svc.CheckSync(ctx, tplID, "n-chk", nil); err != nil || !ex || !out {
		t.Fatalf("CheckSync legacy fallback: ex=%v out=%v err=%+v", ex, out, err)
	}
	checkRespPayload = `{invalid-json`
	if ex, out, err := svc.CheckSync(ctx, tplID, "n-chk", nil); err != nil || ex || !out {
		t.Fatalf("CheckSync bad json: ex=%v out=%v err=%+v", ex, out, err)
	}
	if err := svc.EnsureSynced(ctx, tplID, "n-offline", time.Second); err == nil || err.Code != "SYNC_FAILED" {
		t.Fatalf("EnsureSynced offline node: %+v", err)
	}

	// GetManifest / GetSyncStatus NOT_FOUND branches.
	if _, err := svc.GetManifest(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("GetManifest missing: %+v", err)
	}
	if _, err := svc.GetSyncStatus(ctx, "missing"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("GetSyncStatus missing: %+v", err)
	}

	bombZip := filepath.Join(t.TempDir(), "bomb.zip")
	writeTestZip(t, bombZip, map[string]string{"zeros.txt": strings.Repeat("0", 512*1024)})
	if err := ExtractZipToTemplate(tplID, bombZip, "sub"); err == nil {
		t.Fatal("expected zip bomb ratio rejected")
	}

	// NormalizeTemplateCategoryWire uppercase & unknown
	if NormalizeTemplateCategoryWire("PROXY") != "proxy" || NormalizeTemplateCategoryWire("not-a-cat") != "" {
		t.Fatal("NormalizeTemplateCategoryWire mismatch")
	}
}
