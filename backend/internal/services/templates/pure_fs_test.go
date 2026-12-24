package templates

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func createZipFile(t *testing.T, dir, name string, entries map[string]string) string {
	t.Helper()
	zipPath := filepath.Join(dir, name)
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for entryName, content := range entries {
		w, err := zw.Create(entryName)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(entryName, "/") {
			if _, err := w.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return zipPath
}

func TestExtractZipAndCompressPaths(t *testing.T) {
	StorageDir = t.TempDir()
	templateID := "tpl-zip"
	if err := os.MkdirAll(filepath.Join(StorageDir, templateID), 0o755); err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()

	// Normal extraction with nested folder & file
	goodZip := createZipFile(t, tmp, "good.zip", map[string]string{
		"plugins/":           "",
		"plugins/config.yml": "enabled: true\n",
		"server.properties":  "motd=Hello\n",
	})
	if err := ExtractZipToTemplate(templateID, goodZip, "imported"); err != nil {
		t.Fatalf("ExtractZipToTemplate failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(StorageDir, templateID, "imported", "plugins", "config.yml"))
	if err != nil || string(got) != "enabled: true\n" {
		t.Fatalf("extracted content mismatch: %q err=%v", string(got), err)
	}

	// Invalid target path
	if err := ExtractZipToTemplate(templateID, filepath.Join(tmp, "missing.zip"), "../escape"); err == nil {
		t.Fatal("expected invalid target path error")
	} else if ze, ok := err.(*ZipSecurityError); !ok || ze.Code != "INVALID_PATH" || ze.Error() == "" {
		t.Fatalf("unexpected error type: %T %v", err, err)
	}

	// Missing zip file
	if err := ExtractZipToTemplate(templateID, filepath.Join(tmp, "nope.zip"), ""); err == nil {
		t.Fatal("expected missing zip error")
	}

	// Zip slip traversal inside archive
	evilZip := createZipFile(t, tmp, "evil.zip", map[string]string{
		"../../escape.txt": "bad",
	})
	if err := ExtractZipToTemplate(templateID, evilZip, ""); err == nil {
		t.Fatal("expected zip slip rejection")
	} else if ze, ok := err.(*ZipSecurityError); !ok || ze.Code != "INVALID_PATH" {
		t.Fatalf("unexpected zip slip error: %T %v", err, err)
	}

	// Zip bomb compression ratio (>100x)
	bombZip := createZipFile(t, tmp, "bomb.zip", map[string]string{
		"zeros.txt": strings.Repeat("A", 512*1024),
	})
	if err := ExtractZipToTemplate(templateID, bombZip, ""); err == nil {
		t.Fatal("expected zip bomb rejection")
	} else if ze, ok := err.(*ZipSecurityError); !ok || ze.Code != "ZIP_BOMB_DETECTED" {
		t.Fatalf("unexpected zip bomb error: %T %v", err, err)
	}

	// Staging name format
	if name := BuildExtractStagingName(); !strings.HasPrefix(name, ".extract-staging-") {
		t.Fatalf("unexpected staging name: %q", name)
	}

	// Compress single directory & multiple paths
	root := filepath.Join(StorageDir, templateID)
	name, data, err := compressTemplatePaths(root, templateID, []string{"imported"})
	if err != nil || name != "imported.zip" || len(data) == 0 {
		t.Fatalf("compress dir failed: name=%q len=%d err=%v", name, len(data), err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) != 2 {
		t.Fatalf("zip contents: len=%d err=%v", len(zr.File), err)
	}

	multiName, multiData, err := compressTemplatePaths(root, templateID, []string{"imported/server.properties", "imported/plugins/config.yml"})
	if err != nil || multiName != "files.zip" || len(multiData) == 0 {
		t.Fatalf("compress multi failed: name=%q len=%d err=%v", multiName, len(multiData), err)
	}

	if _, _, err := compressTemplatePaths(root, templateID, []string{"missing.txt"}); err == nil {
		t.Fatal("expected error compressing missing path")
	}
}

func TestScanMetadataArchiveAndMapper(t *testing.T) {
	StorageDir = t.TempDir()
	templateID := "tpl-meta"
	root := filepath.Join(StorageDir, templateID)
	if err := os.MkdirAll(filepath.Join(root, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".archives"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "paper.jar"), []byte("jar-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plugins", "config.yml"), []byte("a: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	scan, err := ScanTemplateDirectory(templateID)
	if err != nil {
		t.Fatalf("ScanTemplateDirectory: %v", err)
	}
	if scan.FileCount != 3 || scan.TotalSize != int64(len("jar-bytes")+len("a: 1\n")) || len(scan.Checksum) != 64 {
		t.Fatalf("unexpected scan result: %+v", scan)
	}

	// Non-existent template directory returns empty scan without error
	emptyScan, err := ScanTemplateDirectory("does-not-exist")
	if err != nil || emptyScan.FileCount != 0 {
		t.Fatalf("empty scan: %+v err=%v", emptyScan, err)
	}

	// resolveEntryPointJar cases
	jar := "paper.jar"
	missing := "other.jar"
	notJar := "plugins/config.yml"
	empty := ""
	if got := resolveEntryPointJar(nil, scan.Files); got != nil {
		t.Fatalf("nil entry: %v", got)
	}
	if got := resolveEntryPointJar(&empty, scan.Files); got != nil {
		t.Fatalf("empty entry: %v", got)
	}
	if got := resolveEntryPointJar(&notJar, scan.Files); got != nil {
		t.Fatalf("non-jar entry: %v", got)
	}
	if got := resolveEntryPointJar(&missing, scan.Files); got != nil {
		t.Fatalf("missing jar: %v", got)
	}
	if got := resolveEntryPointJar(&jar, scan.Files); got == nil || *got != "paper.jar" {
		t.Fatalf("valid jar: %v", got)
	}

	// BuildTemplateArchive edge cases
	if p, err := BuildTemplateArchive(templateID, ""); err != nil || p != "" {
		t.Fatalf("empty checksum: p=%q err=%v", p, err)
	}
	if _, err := BuildTemplateArchive("missing-dir", "abc"); err == nil {
		t.Fatal("expected error for missing template dir")
	}
	emptyDirID := "tpl-empty-dir"
	if err := os.MkdirAll(filepath.Join(StorageDir, emptyDirID), 0o755); err != nil {
		t.Fatal(err)
	}
	if p, err := BuildTemplateArchive(emptyDirID, "abc"); err != nil || p != "" {
		t.Fatalf("empty dir archive: p=%q err=%v", p, err)
	}

	// Mapper helpers
	now := time.Now().UTC()
	desc := "Lobby template"
	row := db.Template{
		ID:               templateID,
		Name:             "Lobby",
		Description:      &desc,
		ServerSoftware:   db.ServerSoftwareVELOCITY,
		MinecraftVersion: "3.3.0",
		Category:         db.TemplateCategoryPROXY,
		EntryPointJar:    &jar,
		TotalSize:        100,
		FileCount:        2,
		AllowedNodeIds:   []byte(`["node-1"]`),
		DefaultConfig:    []byte(`{"memory":2048}`),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	mapped := mapTemplate(row, []NodeSyncInfo{{NodeID: "node-1", Status: "synced"}})
	if mapped.Type != "proxy" || mapped.Category != "proxy" || mapped.ServerSoftware != "velocity" || len(mapped.AllowedNodeIDs) != 1 {
		t.Fatalf("unexpected mapped template: %+v", mapped)
	}
	if deriveTemplateType("paper", "lobby") != "lobby" || deriveTemplateType("velocity", "custom") != "proxy" || deriveTemplateType("paper", "survival") != "java" {
		t.Fatal("deriveTemplateType mismatch")
	}
	for state, want := range map[db.TemplateSyncState]string{
		db.TemplateSyncStatePENDING:  "pending",
		db.TemplateSyncStateSYNCING:  "syncing",
		db.TemplateSyncStateSYNCED:   "synced",
		db.TemplateSyncStateERROR:    "error",
		db.TemplateSyncStateOUTDATED: "outdated",
		db.TemplateSyncState("?"):    "pending",
	} {
		if got := templateSyncStateToJSON(state); got != want {
			t.Errorf("templateSyncStateToJSON(%q) = %q, want %q", state, got, want)
		}
	}
	if files := parseFilesJSON(nil); len(files) != 0 {
		t.Fatalf("nil files json: %+v", files)
	}
	if files := parseFilesJSON([]byte("bad")); len(files) != 0 {
		t.Fatalf("bad files json: %+v", files)
	}
	if files := parseFilesJSON([]byte(`[{"path":"a.jar","size":1}]`)); len(files) != 1 || files[0].Path != "a.jar" {
		t.Fatalf("valid files json: %+v", files)
	}
}

func TestValidatorsSecurityAndPureHelpers(t *testing.T) {
	// Categories round-trip
	for _, cat := range []string{"lobby", "game", "survival", "creative", "proxy", "custom"} {
		if got := NormalizeTemplateCategoryWire(strings.ToUpper(cat)); got != cat {
			t.Errorf("NormalizeTemplateCategoryWire(%q) = %q", cat, got)
		}
		if !ValidateCategory(cat).Valid {
			t.Errorf("ValidateCategory(%q) should be valid", cat)
		}
		protoCat := templateCategoryFromJSON(cat)
		dbCat := templateCategoryToDB(protoCat)
		if templateCategoryToJSON(templateCategoryFromDB(string(dbCat))) != cat {
			t.Errorf("category round-trip failed for %q", cat)
		}
	}
	if templateCategoryToJSON(types.TemplateCategory_TEMPLATE_CATEGORY_UNSPECIFIED) != "custom" {
		t.Fatal("unspecified category should map to custom")
	}
	if templateCategoryFromDB("UNKNOWN") != types.TemplateCategory_TEMPLATE_CATEGORY_UNSPECIFIED {
		t.Fatal("unknown DB category should map to unspecified")
	}
	if templateCategoryToDB(types.TemplateCategory_TEMPLATE_CATEGORY_UNSPECIFIED) != db.TemplateCategoryGAME {
		t.Fatal("unspecified category to DB should default to GAME")
	}
	if NormalizeTemplateCategoryWire("") != "" || NormalizeTemplateCategoryWire("invalid") != "" {
		t.Fatal("unexpected category wire normalization")
	}
	if NormalizeServerSoftwareWire("") != "" || NormalizeServerSoftwareWire("invalid") != "" {
		t.Fatal("unexpected software wire normalization")
	}

	if ValidateTemplateName("  ").Valid || ValidateTemplateName(strings.Repeat("x", 101)).Valid || !ValidateTemplateName("Valid").Valid {
		t.Fatal("ValidateTemplateName failed")
	}
	if !ValidateServerSoftware("").Valid || ValidateServerSoftware("unknown").Valid {
		t.Fatal("ValidateServerSoftware failed")
	}
	if !ValidateCategory("").Valid || ValidateCategory("unknown").Valid {
		t.Fatal("ValidateCategory failed")
	}
	if !ValidateMinecraftVersion("").Valid || !ValidateMinecraftVersion("1.21.4-rc.1").Valid || ValidateMinecraftVersion("latest").Valid {
		t.Fatal("ValidateMinecraftVersion failed")
	}
	if ValidateTemplateCompatibility("", "game").Valid {
		t.Fatal("empty software compatibility should fail")
	}
	if !ValidateTemplateDefaultConfig(map[string]any{"memory": 1024, "plugins": []any{"  ", "Aero", "Signs"}}).Valid {
		t.Fatal("valid int memory + plugins should pass")
	}
	if ValidateTemplateDefaultConfig(map[string]any{"memory": "bad"}).Valid {
		t.Fatal("string memory should fail")
	}
	if ValidateTemplateDefaultConfig(map[string]any{"memory": 1024, "plugins": "not-array"}).Valid {
		t.Fatal("non-array plugins should fail")
	}
	if ValidateTemplateDefaultConfig(map[string]any{"memory": 1024, "plugins": []any{123}}).Valid {
		t.Fatal("non-string plugin item should fail")
	}
	if ValidateTemplateName("ok").ToServiceError("CODE") != nil {
		t.Fatal("valid result ToServiceError should be nil")
	}
	if err := ValidateTemplateName("").ToServiceError("CODE"); err == nil || err.Code != "CODE" {
		t.Fatalf("invalid result ToServiceError = %+v", err)
	}

	// Security edge cases
	longName := strings.Repeat("a", 300) + ".yml"
	san := SanitizeFilename("\x00  //a//..//b//" + longName)
	if len(san) > maxFilenameLength || !strings.HasSuffix(san, ".yml") {
		t.Fatalf("long sanitize unexpected: len=%d val=%q", len(san), san)
	}
	if IsFilenameValid("a/b/c/d/e/f/g/h/i/j/k.txt") {
		t.Fatal("path deeper than maxPathDepth should be invalid")
	}
	if IsRelativeUploadPathValid("") || IsRelativeUploadPathValid("///") || IsRelativeUploadPathValid("a/b/c/d/e/f/g/h/i/j/k.txt") || IsRelativeUploadPathValid("plugins/evil.exe") {
		t.Fatal("expected invalid upload paths rejected")
	}
	if !IsRelativeUploadPathValid("plugins/config.yml") {
		t.Fatal("expected valid relative upload path accepted")
	}

	// Sync & file pure helpers
	maint := db.PersistedNodeStatusMAINTENANCE
	errStatus := db.PersistedNodeStatusERROR
	if nodeLiveStatus(&maint, true) != "maintenance" || nodeLiveStatus(&errStatus, true) != "error" || nodeLiveStatus(nil, true) != "online" || nodeLiveStatus(nil, false) != "offline" {
		t.Fatal("nodeLiveStatus mismatch")
	}
	if stringsTrim(" \t hello \t ") != "hello" {
		t.Fatal("stringsTrim mismatch")
	}
	if normalizeTemplatePath("../../plugins/a.yml") != "plugins/a.yml" {
		t.Fatalf("normalizeTemplatePath = %q", normalizeTemplatePath("../../plugins/a.yml"))
	}
	if !containsString([]string{"a", "b"}, "b") || containsString([]string{"a"}, "z") {
		t.Fatal("containsString mismatch")
	}

	// Direct filesystem-only Service methods
	StorageDir = t.TempDir()
	svc := &Service{}
	tid := "tpl-direct"
	if err := os.MkdirAll(filepath.Join(StorageDir, tid), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(StorageDir, tid, "server.properties"), []byte("pvp=true"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(StorageDir, tid, "app.jar"), []byte("bin"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(StorageDir, tid, "huge.txt"), bytes.Repeat([]byte("x"), MaxEditableFileSize+1), 0o644); err != nil {
		t.Fatal(err)
	}

	res, svcErr := svc.ReadFileContent(context.Background(), tid, "server.properties")
	if svcErr != nil || res["content"] != "pvp=true" {
		t.Fatalf("ReadFileContent: res=%+v err=%+v", res, svcErr)
	}
	if _, err := svc.ReadFileContent(context.Background(), tid, "missing.txt"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing ReadFileContent: %+v", err)
	}
	if _, err := svc.ReadFileContent(context.Background(), tid, "app.jar"); err == nil || err.Code != "NOT_EDITABLE" {
		t.Fatalf("non-editable ReadFileContent: %+v", err)
	}
	if _, err := svc.ReadFileContent(context.Background(), tid, "huge.txt"); err == nil || err.Code != "FILE_TOO_LARGE" {
		t.Fatalf("too large ReadFileContent: %+v", err)
	}

	if _, _, err := svc.CompressPaths(context.Background(), tid, nil); err == nil || err.Code != "VALIDATION_ERROR" {
		t.Fatalf("empty CompressPaths: %+v", err)
	}
	if name, data, err := svc.CompressPaths(context.Background(), tid, []string{"server.properties"}); err != nil || name != "server.properties.zip" || len(data) == 0 {
		t.Fatalf("valid CompressPaths: name=%q len=%d err=%+v", name, len(data), err)
	}

	if _, err := svc.GetDownloadPath(context.Background(), tid, "../evil"); err == nil || err.Code != "INVALID_PATH" {
		t.Fatalf("unsafe download path: %+v", err)
	}
	if _, err := svc.GetDownloadPath(context.Background(), tid, "missing.jar"); err == nil || err.Code != "NOT_FOUND" {
		t.Fatalf("missing download path: %+v", err)
	}
	if p, err := svc.GetDownloadPath(context.Background(), tid, "app.jar"); err != nil || !strings.HasSuffix(p, "app.jar") {
		t.Fatalf("valid download path: p=%q err=%+v", p, err)
	}

	if dir, err := StagingDirForUpload(tid); err != nil || dir == "" {
		t.Fatalf("StagingDirForUpload: dir=%q err=%v", dir, err)
	}

	// Jobs helpers
	javaPath := "/usr/bin/java21"
	req := buildApplyTemplateRequest(db.Server{
		ID:          "srv-1",
		Name:        "Lobby-1",
		Memory:      2048,
		Port:        25565,
		JavaPath:    &javaPath,
		JvmArgs:     []byte(`["-XX:+UseG1GC"]`),
		ServerArgs:  []byte(`["nogui"]`),
		Environment: []byte(`{"EULA":"TRUE"}`),
	}, jobs.TemplateDeployArgs{TemplateID: tid, OverwriteFiles: true, RestartAfterApply: true, CreateSnapshot: true})
	if req.GetJavaPath() != javaPath || len(req.GetJvmArgs()) != 1 || req.GetEnvironment()["EULA"] != "TRUE" || !req.GetOverwriteFiles() {
		t.Fatalf("unexpected apply request: %+v", req)
	}
	if _, err := (Applier{}).ApplyTemplate(context.Background(), "srv-1", tid, servers.TemplateApplyOptions{}); err == nil {
		t.Fatal("expected error for nil Applier.Dispatcher")
	}
}
