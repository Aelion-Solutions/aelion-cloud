package rpc

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/configmgr"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/healing"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/provision"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	sftpsvc "github.com/Aelion-Solutions/aelion-cloud/daemon/internal/sftp"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
	"google.golang.org/protobuf/types/known/emptypb"
)

var (
	rpcTestKeyOnce sync.Once
	rpcTestPrivKey string
)

func testPrivateKeyPEM(t *testing.T) string {
	t.Helper()
	rpcTestKeyOnce.Do(func() {
		_, priv, err := auth.GenerateKeyPair()
		if err != nil {
			panic(err)
		}
		rpcTestPrivKey = priv
	})
	return rpcTestPrivKey
}

func setupRPCPaths(t *testing.T) string {
	t.Helper()
	origPaths := config.C.Paths
	origBackups := config.C.Backups
	t.Cleanup(func() {
		config.C.Paths = origPaths
		config.C.Backups = origBackups
		sftpsvc.Default.SyncAccounts(nil)
	})
	root := t.TempDir()
	config.C.Paths.Servers = filepath.Join(root, "servers")
	config.C.Paths.Templates = filepath.Join(root, "templates")
	config.C.Paths.Backups = filepath.Join(root, "backups")
	config.C.Paths.Logs = filepath.Join(root, "logs")
	config.C.Paths.Cache = filepath.Join(root, "cache")
	config.C.Backups.MaxBackups = 5
	for _, p := range []string{config.C.Paths.Servers, config.C.Paths.Templates, config.C.Paths.Backups, config.C.Paths.Logs, config.C.Paths.Cache} {
		if err := fsperm.MkdirAll(p); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func dispatchAndCapture(t *testing.T, dc *DispatchContext, ev *services.ControlEvent) *services.ControlResponse {
	t.Helper()
	var mu sync.Mutex
	var got *services.ControlResponse
	origPush := dc.Push
	dc.Push = func(de *services.DaemonEvent) {
		if origPush != nil {
			origPush(de)
		}
		if cr := de.GetControlResponse(); cr != nil {
			mu.Lock()
			got = cr
			mu.Unlock()
		}
	}
	if err := HandleControlEvent(context.Background(), ev, dc); err != nil {
		t.Fatalf("HandleControlEvent: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got == nil {
		t.Fatal("expected ControlResponse")
	}
	return got
}

func makeZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDispatchFileHandlers(t *testing.T) {
	setupRPCPaths(t)
	srvID := "srv-files"
	if err := fsperm.MkdirAll(filepath.Join(config.C.Paths.Servers, srvID)); err != nil {
		t.Fatal(err)
	}

	b64Enc := "base64"
	utf8Enc := "utf-8"
	clearTrue := true
	finalTrue := true
	srcZip := "bundle.zip"

	run := func(cid string, event *services.ControlEvent) *services.ControlResponse {
		event.CorrelationId = &cid
		return dispatchAndCapture(t, &DispatchContext{}, event)
	}

	// CreateDirectory + error case.
	if resp := run("c1", &services.ControlEvent{Event: &services.ControlEvent_CreateDirectory{
		CreateDirectory: &cloudv2.CreateDirectoryRequest{ServerId: srvID, Path: "plugins"},
	}}); !resp.Success {
		t.Fatalf("CreateDirectory: %v", resp.Error)
	}
	if resp := run("c1e", &services.ControlEvent{Event: &services.ControlEvent_CreateDirectory{
		CreateDirectory: &cloudv2.CreateDirectoryRequest{ServerId: srvID, Path: "../escape"},
	}}); resp.Success {
		t.Fatal("expected traversal CreateDirectory to fail")
	}

	// WriteFile utf-8 and base64 + invalid base64.
	if resp := run("c2", &services.ControlEvent{Event: &services.ControlEvent_WriteFile{
		WriteFile: &cloudv2.WriteFileRequest{ServerId: srvID, Path: "plugins/a.txt", Content: "hello"},
	}}); !resp.Success {
		t.Fatalf("WriteFile utf8: %v", resp.Error)
	}
	if resp := run("c3", &services.ControlEvent{Event: &services.ControlEvent_WriteFile{
		WriteFile: &cloudv2.WriteFileRequest{ServerId: srvID, Path: "plugins/b.bin", Content: base64.StdEncoding.EncodeToString([]byte("raw")), Encoding: &b64Enc},
	}}); !resp.Success {
		t.Fatalf("WriteFile base64: %v", resp.Error)
	}
	if resp := run("c3e", &services.ControlEvent{Event: &services.ControlEvent_WriteFile{
		WriteFile: &cloudv2.WriteFileRequest{ServerId: srvID, Path: "plugins/bad.bin", Content: "!!!", Encoding: &b64Enc},
	}}); resp.Success {
		t.Fatal("expected invalid base64 WriteFile to fail")
	}

	// ListFiles + error.
	if resp := run("c4", &services.ControlEvent{Event: &services.ControlEvent_ListFiles{
		ListFiles: &cloudv2.ListFilesRequest{ServerId: srvID, Path: "plugins"},
	}}); !resp.Success || !strings.Contains(string(resp.PayloadJson), "a.txt") {
		t.Fatalf("ListFiles: success=%v payload=%s", resp.Success, resp.PayloadJson)
	}
	if resp := run("c4e", &services.ControlEvent{Event: &services.ControlEvent_ListFiles{
		ListFiles: &cloudv2.ListFilesRequest{ServerId: srvID, Path: "missing"},
	}}); resp.Success {
		t.Fatal("expected missing ListFiles to fail")
	}

	// ReadFile + error.
	if resp := run("c5", &services.ControlEvent{Event: &services.ControlEvent_ReadFile{
		ReadFile: &cloudv2.ReadFileRequest{ServerId: srvID, Path: "plugins/a.txt"},
	}}); !resp.Success || !strings.Contains(string(resp.PayloadJson), "hello") {
		t.Fatalf("ReadFile: success=%v payload=%s", resp.Success, resp.PayloadJson)
	}
	if resp := run("c5e", &services.ControlEvent{Event: &services.ControlEvent_ReadFile{
		ReadFile: &cloudv2.ReadFileRequest{ServerId: srvID, Path: "plugins/missing.txt"},
	}}); resp.Success {
		t.Fatal("expected missing ReadFile to fail")
	}

	// CopyFile + error.
	if resp := run("c6", &services.ControlEvent{Event: &services.ControlEvent_CopyFile{
		CopyFile: &cloudv2.CopyFileRequest{ServerId: srvID, Source: "plugins/a.txt", Destination: "plugins/a-copy.txt"},
	}}); !resp.Success {
		t.Fatalf("CopyFile: %v", resp.Error)
	}
	if resp := run("c6e", &services.ControlEvent{Event: &services.ControlEvent_CopyFile{
		CopyFile: &cloudv2.CopyFileRequest{ServerId: srvID, Source: "plugins/nope.txt", Destination: "plugins/x.txt"},
	}}); resp.Success {
		t.Fatal("expected missing CopyFile to fail")
	}

	// MoveFile + error.
	if resp := run("c7", &services.ControlEvent{Event: &services.ControlEvent_MoveFile{
		MoveFile: &cloudv2.MoveFileRequest{ServerId: srvID, Source: "plugins/a-copy.txt", Destination: "plugins/a-moved.txt"},
	}}); !resp.Success {
		t.Fatalf("MoveFile: %v", resp.Error)
	}
	if resp := run("c7e", &services.ControlEvent{Event: &services.ControlEvent_MoveFile{
		MoveFile: &cloudv2.MoveFileRequest{ServerId: srvID, Source: "plugins/nope.txt", Destination: "plugins/y.txt"},
	}}); resp.Success {
		t.Fatal("expected missing MoveFile to fail")
	}

	// WriteFileChunk (base64, utf-8, bad base64, negative offset).
	if resp := run("c8", &services.ControlEvent{Event: &services.ControlEvent_WriteFileChunk{
		WriteFileChunk: &cloudv2.WriteFileChunkRequest{ServerId: srvID, Path: "chunk.txt", Offset: 0, Content: base64.StdEncoding.EncodeToString([]byte("hello ")), Final: &finalTrue},
	}}); !resp.Success {
		t.Fatalf("WriteFileChunk b64: %v", resp.Error)
	}
	if resp := run("c8b", &services.ControlEvent{Event: &services.ControlEvent_WriteFileChunk{
		WriteFileChunk: &cloudv2.WriteFileChunkRequest{ServerId: srvID, Path: "chunk.txt", Offset: 6, Content: "world", Encoding: &utf8Enc, Final: &finalTrue},
	}}); !resp.Success {
		t.Fatalf("WriteFileChunk utf8: %v", resp.Error)
	}
	if resp := run("c8e1", &services.ControlEvent{Event: &services.ControlEvent_WriteFileChunk{
		WriteFileChunk: &cloudv2.WriteFileChunkRequest{ServerId: srvID, Path: "chunk.txt", Offset: 0, Content: "!!!", Encoding: &b64Enc},
	}}); resp.Success {
		t.Fatal("expected invalid base64 WriteFileChunk to fail")
	}
	if resp := run("c8e2", &services.ControlEvent{Event: &services.ControlEvent_WriteFileChunk{
		WriteFileChunk: &cloudv2.WriteFileChunkRequest{ServerId: srvID, Path: "chunk.txt", Offset: -1, Content: "a", Encoding: &utf8Enc},
	}}); resp.Success {
		t.Fatal("expected negative offset WriteFileChunk to fail")
	}

	// ReadFileChunk + error.
	if resp := run("c9", &services.ControlEvent{Event: &services.ControlEvent_ReadFileChunk{
		ReadFileChunk: &cloudv2.ReadFileChunkRequest{ServerId: srvID, Path: "chunk.txt", Offset: 0, Length: 11},
	}}); !resp.Success {
		t.Fatalf("ReadFileChunk: %v", resp.Error)
	}
	if resp := run("c9e", &services.ControlEvent{Event: &services.ControlEvent_ReadFileChunk{
		ReadFileChunk: &cloudv2.ReadFileChunkRequest{ServerId: srvID, Path: "missing.txt", Offset: 0, Length: 5},
	}}); resp.Success {
		t.Fatal("expected missing ReadFileChunk to fail")
	}

	// CompressFiles + error.
	if resp := run("c10", &services.ControlEvent{Event: &services.ControlEvent_CompressFiles{
		CompressFiles: &cloudv2.CompressFilesRequest{ServerId: srvID, Paths: []string{"chunk.txt"}},
	}}); !resp.Success || !strings.Contains(string(resp.PayloadJson), "chunk.txt.zip") {
		t.Fatalf("CompressFiles: success=%v payload=%s", resp.Success, resp.PayloadJson)
	}
	if resp := run("c10e", &services.ControlEvent{Event: &services.ControlEvent_CompressFiles{
		CompressFiles: &cloudv2.CompressFilesRequest{ServerId: srvID, Paths: nil},
	}}); resp.Success {
		t.Fatal("expected empty CompressFiles to fail")
	}

	// ExtractZip inline base64, inline bad base64, inline non-base64, and SourcePath.
	zBytes := makeZipBytes(t, map[string]string{"extracted.txt": "zip-body"})
	zB64 := base64.StdEncoding.EncodeToString(zBytes)
	zRaw := string(zBytes)
	if resp := run("c11", &services.ControlEvent{Event: &services.ControlEvent_ExtractZip{
		ExtractZip: &cloudv2.ExtractZipRequest{ServerId: srvID, TargetPath: "unzipped", Content: &zB64, ClearExisting: &clearTrue},
	}}); !resp.Success {
		t.Fatalf("ExtractZip base64: %v", resp.Error)
	}
	badB64 := "!!!"
	if resp := run("c11e1", &services.ControlEvent{Event: &services.ControlEvent_ExtractZip{
		ExtractZip: &cloudv2.ExtractZipRequest{ServerId: srvID, TargetPath: "unzipped", Content: &badB64, Encoding: &b64Enc},
	}}); resp.Success {
		t.Fatal("expected bad base64 ExtractZip to fail")
	}
	if resp := run("c11b", &services.ControlEvent{Event: &services.ControlEvent_ExtractZip{
		ExtractZip: &cloudv2.ExtractZipRequest{ServerId: srvID, TargetPath: "unzipped-raw", Content: &zRaw, Encoding: &utf8Enc},
	}}); !resp.Success {
		t.Fatalf("ExtractZip raw encoding: %v", resp.Error)
	}
	if err := fsperm.WriteFile(filepath.Join(config.C.Paths.Servers, srvID, srcZip), zBytes); err != nil {
		t.Fatal(err)
	}
	if resp := run("c11c", &services.ControlEvent{Event: &services.ControlEvent_ExtractZip{
		ExtractZip: &cloudv2.ExtractZipRequest{ServerId: srvID, TargetPath: "unzipped-file", SourcePath: &srcZip},
	}}); !resp.Success {
		t.Fatalf("ExtractZip sourcePath: %v", resp.Error)
	}
	missingSrc := "missing.zip"
	if resp := run("c11e2", &services.ControlEvent{Event: &services.ControlEvent_ExtractZip{
		ExtractZip: &cloudv2.ExtractZipRequest{ServerId: srvID, TargetPath: "unzipped-file", SourcePath: &missingSrc},
	}}); resp.Success {
		t.Fatal("expected missing SourcePath ExtractZip to fail")
	}

	// DeleteFile + error.
	if resp := run("c12", &services.ControlEvent{Event: &services.ControlEvent_DeleteFile{
		DeleteFile: &cloudv2.DeleteFileRequest{ServerId: srvID, Path: "plugins/a-moved.txt"},
	}}); !resp.Success {
		t.Fatalf("DeleteFile: %v", resp.Error)
	}
	if resp := run("c12e", &services.ControlEvent{Event: &services.ControlEvent_DeleteFile{
		DeleteFile: &cloudv2.DeleteFileRequest{ServerId: srvID, Path: "plugins/a-moved.txt"},
	}}); resp.Success {
		t.Fatal("expected DeleteFile on missing file to fail")
	}
}

func TestDispatchSFTPHandlers(t *testing.T) {
	setupRPCPaths(t)

	run := func(cid string, event *services.ControlEvent) *services.ControlResponse {
		event.CorrelationId = &cid
		return dispatchAndCapture(t, &DispatchContext{}, event)
	}

	// Validation errors.
	if resp := run("s1", &services.ControlEvent{Event: &services.ControlEvent_UpsertSftpAccount{
		UpsertSftpAccount: &cloudv2.UpsertSftpAccountRequest{Username: ""},
	}}); resp.Success {
		t.Fatal("expected empty username error")
	}
	if resp := run("s2", &services.ControlEvent{Event: &services.ControlEvent_UpsertSftpAccount{
		UpsertSftpAccount: &cloudv2.UpsertSftpAccountRequest{Username: "alice"},
	}}); resp.Success {
		t.Fatal("expected empty jails error")
	}

	// Legacy ServerId fallback.
	passHash := sftpsvc.HashPassword("pw")
	if resp := run("s3", &services.ControlEvent{Event: &services.ControlEvent_UpsertSftpAccount{
		UpsertSftpAccount: &cloudv2.UpsertSftpAccountRequest{
			Username: "legacy", PasswordHash: passHash, Enabled: true, ServerId: "srv-legacy",
			Jails: []*cloudv2.SftpJail{nil, {ServerId: "", Folder: "skip"}},
		},
	}}); !resp.Success {
		t.Fatalf("legacy UpsertSftpAccount: %v", resp.Error)
	}
	if acct, ok := sftpsvc.Default.Lookup("legacy", "pw"); !ok || len(acct.Jails) != 1 || acct.Jails[0].ServerID != "srv-legacy" {
		t.Fatalf("legacy lookup failed: ok=%v acct=%+v", ok, acct)
	}

	// Revoke validation and success.
	if resp := run("s4", &services.ControlEvent{Event: &services.ControlEvent_RevokeSftpAccount{
		RevokeSftpAccount: &cloudv2.RevokeSftpAccountRequest{Username: ""},
	}}); resp.Success {
		t.Fatal("expected empty revoke username error")
	}
	if resp := run("s5", &services.ControlEvent{Event: &services.ControlEvent_RevokeSftpAccount{
		RevokeSftpAccount: &cloudv2.RevokeSftpAccountRequest{Username: "legacy"},
	}}); !resp.Success {
		t.Fatalf("RevokeSftpAccount: %v", resp.Error)
	}

	// SyncSftpAccounts skips invalid entries and installs valid ones.
	if resp := run("s6", &services.ControlEvent{Event: &services.ControlEvent_SyncSftpAccounts{
		SyncSftpAccounts: &cloudv2.SyncSftpAccountsRequest{
			Accounts: []*cloudv2.UpsertSftpAccountRequest{
				nil,
				{Username: ""},
				{Username: "no-jails", PasswordHash: passHash, Enabled: true},
				{
					Username: "bob", PasswordHash: passHash, Enabled: true,
					Jails: []*cloudv2.SftpJail{{ServerId: "srv-1", Folder: "lobby", Writable: true}},
				},
			},
		},
	}}); !resp.Success {
		t.Fatalf("SyncSftpAccounts: %v", resp.Error)
	}
	if _, ok := sftpsvc.Default.Lookup("bob", "pw"); !ok {
		t.Fatal("expected bob synced")
	}
}

func TestDispatchSnapshotHandlers(t *testing.T) {
	setupRPCPaths(t)
	srvID := "srv-snap"
	srvDir := filepath.Join(config.C.Paths.Servers, srvID)
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srvDir, "server.properties"), []byte("motd=hi\n")); err != nil {
		t.Fatal(err)
	}

	run := func(cid string, event *services.ControlEvent) *services.ControlResponse {
		event.CorrelationId = &cid
		return dispatchAndCapture(t, &DispatchContext{}, event)
	}

	// CreateSnapshot (compressed=false).
	compressedFalse := false
	resp := run("sn1", &services.ControlEvent{Event: &services.ControlEvent_CreateSnapshot{
		CreateSnapshot: &cloudv2.CreateSnapshotRequest{ServerId: srvID, Compressed: &compressedFalse},
	}})
	if !resp.Success {
		t.Fatalf("CreateSnapshot: %v", resp.Error)
	}
	var snapInfo struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.PayloadJson, &snapInfo); err != nil || snapInfo.ID == "" {
		t.Fatalf("snapshot payload = %s err=%v", resp.PayloadJson, err)
	}

	// CreateSnapshot error on missing server.
	if r := run("sn1e", &services.ControlEvent{Event: &services.ControlEvent_CreateSnapshot{
		CreateSnapshot: &cloudv2.CreateSnapshotRequest{ServerId: "missing-srv"},
	}}); r.Success {
		t.Fatal("expected CreateSnapshot missing server to fail")
	}

	// ListSnapshots & SnapshotStats.
	if r := run("sn2", &services.ControlEvent{Event: &services.ControlEvent_ListSnapshots{
		ListSnapshots: &cloudv2.ListSnapshotsRequest{ServerId: srvID},
	}}); !r.Success || !strings.Contains(string(r.PayloadJson), snapInfo.ID) {
		t.Fatalf("ListSnapshots: success=%v payload=%s", r.Success, r.PayloadJson)
	}
	if r := run("sn3", &services.ControlEvent{Event: &services.ControlEvent_SnapshotStats{
		SnapshotStats: &cloudv2.SnapshotStatsRequest{ServerId: srvID},
	}}); !r.Success || !strings.Contains(string(r.PayloadJson), `"count":1`) {
		t.Fatalf("SnapshotStats: success=%v payload=%s", r.Success, r.PayloadJson)
	}

	// RestoreSnapshot (valid + missing).
	if r := run("sn4", &services.ControlEvent{Event: &services.ControlEvent_RestoreSnapshot{
		RestoreSnapshot: &cloudv2.RestoreSnapshotRequest{ServerId: srvID, SnapshotId: snapInfo.ID},
	}}); !r.Success {
		t.Fatalf("RestoreSnapshot: %v", r.Error)
	}
	if r := run("sn4e", &services.ControlEvent{Event: &services.ControlEvent_RestoreSnapshot{
		RestoreSnapshot: &cloudv2.RestoreSnapshotRequest{ServerId: srvID, SnapshotId: "nonexistent"},
	}}); r.Success {
		t.Fatal("expected RestoreSnapshot nonexistent to fail")
	}

	// DeleteSnapshot (valid + missing).
	if r := run("sn5", &services.ControlEvent{Event: &services.ControlEvent_DeleteSnapshot{
		DeleteSnapshot: &cloudv2.DeleteSnapshotRequest{ServerId: srvID, SnapshotId: snapInfo.ID},
	}}); !r.Success {
		t.Fatalf("DeleteSnapshot: %v", r.Error)
	}
	if r := run("sn5e", &services.ControlEvent{Event: &services.ControlEvent_DeleteSnapshot{
		DeleteSnapshot: &cloudv2.DeleteSnapshotRequest{ServerId: srvID, SnapshotId: snapInfo.ID},
	}}); r.Success {
		t.Fatal("expected second DeleteSnapshot to fail")
	}
}

func buildTarGzBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func TestDispatchTemplateHandlersAndBackgroundSync(t *testing.T) {
	setupRPCPaths(t)
	privKey := testPrivateKeyPEM(t)

	// Manifest conversion round-trip & validateTemplatePath.
	if empty := protoManifestToCached(nil); empty.TemplateID != "" {
		t.Fatalf("nil manifest = %+v", empty)
	}
	isDir := true
	mime := "text/plain"
	upAt := "2026-01-01T00:00:00Z"
	entryJar := "server.jar"
	pm := &cloudv2.TemplateManifest{
		TemplateId:    "t-conv",
		TemplateName:  "Lobby",
		Version:       "1.0",
		TotalSize:     10,
		Checksum:      "chk",
		EntryPointJar: &entryJar,
		Files: []*cloudv2.TemplateFile{
			{Path: "plugins", IsDirectory: &isDir},
			{Path: "eula.txt", Size: 10, Checksum: "abc", MimeType: &mime, UploadedAt: &upAt},
		},
	}
	rt := cachedManifestToProto(protoManifestToCached(pm))
	if rt.GetTemplateId() != "t-conv" || rt.GetEntryPointJar() != "server.jar" || len(rt.GetFiles()) != 2 {
		t.Fatalf("manifest round-trip failed: %+v", rt)
	}
	for _, bad := range []string{"", "../a", "/abs", `\win`} {
		if err := validateTemplatePath(bad); err == nil {
			t.Errorf("validateTemplatePath(%q) expected error", bad)
		}
	}
	if err := validateTemplatePath("plugins/a.jar"); err != nil {
		t.Fatalf("validateTemplatePath valid: %v", err)
	}

	// Mock backend serving template archive and per-file endpoints.
	fileContent := []byte("motd=${SERVER_NAME}\n")
	sumBytes := sha256.Sum256(fileContent)
	fileSum := hex.EncodeToString(sumBytes[:])
	archiveData := buildTarGzBytes(t, map[string]string{"server.properties": string(fileContent)})

	archiveMode := "ok"
	fileStatus := http.StatusOK
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/archive") {
			switch archiveMode {
			case "ok":
				_, _ = w.Write(archiveData)
			case "404":
				http.NotFound(w, r)
			case "500":
				http.Error(w, "err", http.StatusInternalServerError)
			case "corrupt":
				_, _ = w.Write([]byte("corrupt-archive"))
			}
			return
		}
		if strings.HasSuffix(r.URL.Path, "/files") {
			if fileStatus != http.StatusOK {
				http.Error(w, "fail", fileStatus)
				return
			}
			_, _ = w.Write(fileContent)
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()

	dc := &DispatchContext{NodeID: "node-1", PrivateKey: privKey, BackendURL: ts.URL}
	manifest := template.CachedTemplateManifest{
		TemplateID:   "tpl-arch",
		TemplateName: "ArchTpl",
		Version:      "1.0",
		Checksum:     "sum-1",
		Files: []template.CachedTemplateFile{
			{Path: "plugins", IsDirectory: true},
			{Path: "server.properties", Size: int64(len(fileContent)), Checksum: fileSum},
		},
	}

	// 1. Archive sync success.
	chk := "arch-chk"
	runTemplateSyncBackground(dc, &cloudv2.SyncTemplateRequest{TemplateId: "tpl-arch", ArchiveChecksum: &chk}, manifest)
	if !template.Default.HasTemplate("tpl-arch") {
		t.Fatal("expected tpl-arch cached from archive")
	}

	// 2. Archive 404 -> falls back to per-file download and succeeds.
	archiveMode = "404"
	manifest2 := manifest
	manifest2.TemplateID = "tpl-files"
	runTemplateSyncBackground(dc, &cloudv2.SyncTemplateRequest{TemplateId: "tpl-files", ArchiveChecksum: &chk}, manifest2)
	if !template.Default.HasTemplate("tpl-files") {
		t.Fatal("expected tpl-files cached from per-file fallback")
	}

	// 3. Corrupt archive -> falls back to per-file; 500 on files -> FailSync.
	archiveMode = "corrupt"
	fileStatus = http.StatusInternalServerError
	manifest3 := manifest
	manifest3.TemplateID = "tpl-fail"
	runTemplateSyncBackground(dc, &cloudv2.SyncTemplateRequest{TemplateId: "tpl-fail", ArchiveChecksum: &chk}, manifest3)
	if template.Default.HasTemplate("tpl-fail") {
		t.Fatal("expected tpl-fail not cached after failure")
	}

	// 4. Archive 500 branch.
	archiveMode = "500"
	runTemplateSyncBackground(dc, &cloudv2.SyncTemplateRequest{TemplateId: "tpl-fail", ArchiveChecksum: &chk}, manifest3)

	// 5. HandleControlEvent: SyncTemplate empty ID rejected, CheckTemplate, ListTemplates, ApplyTemplate, DeleteTemplate.
	run := func(cid string, event *services.ControlEvent) *services.ControlResponse {
		event.CorrelationId = &cid
		return dispatchAndCapture(t, &DispatchContext{NodeID: "node-1", PrivateKey: privKey, BackendURL: ts.URL}, event)
	}

	if r := run("t1", &services.ControlEvent{Event: &services.ControlEvent_SyncTemplate{
		SyncTemplate: &cloudv2.SyncTemplateRequest{},
	}}); r.Success {
		t.Fatal("expected empty templateId SyncTemplate error")
	}
	if r := run("t2", &services.ControlEvent{Event: &services.ControlEvent_CheckTemplate{
		CheckTemplate: &cloudv2.CheckTemplateRequest{TemplateId: "missing", Checksum: "sum-1"},
	}}); !r.Success || !strings.Contains(string(r.PayloadJson), `"exists":false`) {
		t.Fatalf("CheckTemplate missing: %s", r.PayloadJson)
	}
	if r := run("t3", &services.ControlEvent{Event: &services.ControlEvent_CheckTemplate{
		CheckTemplate: &cloudv2.CheckTemplateRequest{TemplateId: "tpl-arch", Checksum: "sum-1"},
	}}); !r.Success || !strings.Contains(string(r.PayloadJson), `"inSync":true`) {
		t.Fatalf("CheckTemplate inSync: %s", r.PayloadJson)
	}
	if r := run("t4", &services.ControlEvent{Event: &services.ControlEvent_ListTemplates{
		ListTemplates: &emptypb.Empty{},
	}}); !r.Success || !strings.Contains(string(r.PayloadJson), "tpl-arch") {
		t.Fatalf("ListTemplates: %s", r.PayloadJson)
	}

	// ApplyTemplate success (with CreateSnapshot=true) and failure (missing template).
	srvDir := filepath.Join(config.C.Paths.Servers, "srv-apply")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	overTrue := true
	snapTrue := true
	if r := run("t5", &services.ControlEvent{Event: &services.ControlEvent_ApplyTemplate{
		ApplyTemplate: &cloudv2.ApplyTemplateRequest{
			ServerId:       "srv-apply",
			TemplateId:     "tpl-arch",
			ServerName:     "LobbyOne",
			Memory:         1024,
			Port:           25565,
			OverwriteFiles: &overTrue,
			CreateSnapshot: &snapTrue,
		},
	}}); !r.Success {
		t.Fatalf("ApplyTemplate: %v", r.Error)
	}
	if r := run("t5e", &services.ControlEvent{Event: &services.ControlEvent_ApplyTemplate{
		ApplyTemplate: &cloudv2.ApplyTemplateRequest{ServerId: "srv-apply", TemplateId: "missing-tpl"},
	}}); r.Success {
		t.Fatal("expected ApplyTemplate missing template to fail")
	}

	// DeleteTemplate valid + invalid.
	if r := run("t6", &services.ControlEvent{Event: &services.ControlEvent_DeleteTemplate{
		DeleteTemplate: &cloudv2.IdRequest{Id: "tpl-arch"},
	}}); !r.Success {
		t.Fatalf("DeleteTemplate: %v", r.Error)
	}
	if r := run("t6e", &services.ControlEvent{Event: &services.ControlEvent_DeleteTemplate{
		DeleteTemplate: &cloudv2.IdRequest{Id: "../bad"},
	}}); r.Success {
		t.Fatal("expected invalid DeleteTemplate to fail")
	}
}

func TestDispatchAeroPlayerAndFleetHandlers(t *testing.T) {
	setupRPCPaths(t)

	statusCode := http.StatusOK
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if statusCode != http.StatusOK {
			http.Error(w, "fail", statusCode)
			return
		}
		if r.URL.Path == "/v1/players" {
			_, _ = w.Write([]byte(`{"players":[{"uuid":"u1","name":"Steve"}]}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	_, portStr, _ := net.SplitHostPort(ts.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	srvID := "srv-aero"
	srvDir := filepath.Join(config.C.Paths.Servers, srvID)
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	if err := aero.WriteConfig(srvDir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, aero.Config{
		PanelURL: "http://127.0.0.1:8080",
		ServerID: srvID,
		Token:    "tok",
		Control:  aero.Control{Enabled: true, Bind: "127.0.0.1", Port: port, Token: "ctrl-tok"},
	}); err != nil {
		t.Fatal(err)
	}

	run := func(cid string, event *services.ControlEvent) *services.ControlResponse {
		event.CorrelationId = &cid
		return dispatchAndCapture(t, &DispatchContext{}, event)
	}

	// Kick: missing serverId, missing uuid, missing sidecar, success, 500 error.
	if r := run("a1", &services.ControlEvent{Event: &services.ControlEvent_AeroKickPlayer{
		AeroKickPlayer: &cloudv2.AeroKickPlayerRequest{},
	}}); r.Success {
		t.Fatal("expected missing serverId error")
	}
	if r := run("a2", &services.ControlEvent{Event: &services.ControlEvent_AeroKickPlayer{
		AeroKickPlayer: &cloudv2.AeroKickPlayerRequest{ServerId: srvID},
	}}); r.Success {
		t.Fatal("expected missing playerUuid error")
	}
	if r := run("a3", &services.ControlEvent{Event: &services.ControlEvent_AeroKickPlayer{
		AeroKickPlayer: &cloudv2.AeroKickPlayerRequest{ServerId: "no-sidecar", PlayerUuid: "u1"},
	}}); r.Success {
		t.Fatal("expected missing sidecar error")
	}
	if r := run("a4", &services.ControlEvent{Event: &services.ControlEvent_AeroKickPlayer{
		AeroKickPlayer: &cloudv2.AeroKickPlayerRequest{ServerId: srvID, PlayerUuid: "u1", Message: "bye"},
	}}); !r.Success {
		t.Fatalf("AeroKickPlayer: %v", r.Error)
	}

	// Transfer: validation + success.
	if r := run("a5", &services.ControlEvent{Event: &services.ControlEvent_AeroTransferPlayer{
		AeroTransferPlayer: &cloudv2.AeroTransferPlayerRequest{},
	}}); r.Success {
		t.Fatal("expected missing serverId error")
	}
	if r := run("a6", &services.ControlEvent{Event: &services.ControlEvent_AeroTransferPlayer{
		AeroTransferPlayer: &cloudv2.AeroTransferPlayerRequest{ServerId: srvID},
	}}); r.Success {
		t.Fatal("expected missing playerUuid error")
	}
	if r := run("a7", &services.ControlEvent{Event: &services.ControlEvent_AeroTransferPlayer{
		AeroTransferPlayer: &cloudv2.AeroTransferPlayerRequest{ServerId: "no-sidecar", PlayerUuid: "u1"},
	}}); r.Success {
		t.Fatal("expected missing sidecar error")
	}
	if r := run("a8", &services.ControlEvent{Event: &services.ControlEvent_AeroTransferPlayer{
		AeroTransferPlayer: &cloudv2.AeroTransferPlayerRequest{ServerId: srvID, PlayerUuid: "u1", ProxyServerName: "lobby"},
	}}); !r.Success {
		t.Fatalf("AeroTransferPlayer: %v", r.Error)
	}

	// ListPlayers: missing serverId, success.
	if r := run("a9", &services.ControlEvent{Event: &services.ControlEvent_AeroListPlayers{
		AeroListPlayers: &cloudv2.AeroListPlayersRequest{},
	}}); r.Success {
		t.Fatal("expected missing serverId error")
	}
	if r := run("a10", &services.ControlEvent{Event: &services.ControlEvent_AeroListPlayers{
		AeroListPlayers: &cloudv2.AeroListPlayersRequest{ServerId: srvID},
	}}); !r.Success || !strings.Contains(string(r.PayloadJson), "Steve") {
		t.Fatalf("AeroListPlayers: %s", r.PayloadJson)
	}

	// FleetNotify: missing serverId, missing sidecar, success.
	if r := run("a11", &services.ControlEvent{Event: &services.ControlEvent_AeroFleetNotify{
		AeroFleetNotify: &cloudv2.AeroFleetNotifyRequest{},
	}}); r.Success {
		t.Fatal("expected missing serverId error")
	}
	if r := run("a12", &services.ControlEvent{Event: &services.ControlEvent_AeroFleetNotify{
		AeroFleetNotify: &cloudv2.AeroFleetNotifyRequest{ServerId: "no-sidecar"},
	}}); r.Success {
		t.Fatal("expected missing sidecar error")
	}
	if r := run("a13", &services.ControlEvent{Event: &services.ControlEvent_AeroFleetNotify{
		AeroFleetNotify: &cloudv2.AeroFleetNotifyRequest{
			ServerId: srvID,
			Events: []*cloudv2.AeroFleetNotifyEvent{
				nil,
				{Id: "s1", Name: "lobby-1", Status: "RUNNING", GroupId: "g1", GroupName: "lobby"},
			},
		},
	}}); !r.Success {
		t.Fatalf("AeroFleetNotify: %v", r.Error)
	}

	// Error responses from Aero control API.
	statusCode = http.StatusInternalServerError
	if r := run("a14", &services.ControlEvent{Event: &services.ControlEvent_AeroKickPlayer{
		AeroKickPlayer: &cloudv2.AeroKickPlayerRequest{ServerId: srvID, PlayerUuid: "u1"},
	}}); r.Success {
		t.Fatal("expected kick 500 failure")
	}
	if r := run("a15", &services.ControlEvent{Event: &services.ControlEvent_AeroTransferPlayer{
		AeroTransferPlayer: &cloudv2.AeroTransferPlayerRequest{ServerId: srvID, PlayerUuid: "u1"},
	}}); r.Success {
		t.Fatal("expected transfer 500 failure")
	}
	if r := run("a16", &services.ControlEvent{Event: &services.ControlEvent_AeroListPlayers{
		AeroListPlayers: &cloudv2.AeroListPlayersRequest{ServerId: srvID},
	}}); r.Success {
		t.Fatal("expected list players 500 failure")
	}
	if r := run("a17", &services.ControlEvent{Event: &services.ControlEvent_AeroFleetNotify{
		AeroFleetNotify: &cloudv2.AeroFleetNotifyRequest{
			ServerId: srvID,
			Events:   []*cloudv2.AeroFleetNotifyEvent{{Id: "s1", Name: "l", Status: "STOPPED"}},
		},
	}}); r.Success {
		t.Fatal("expected fleet notify 500 failure")
	}
}

func TestDispatchBindingsHeartbeatHealthAndConfig(t *testing.T) {
	root := setupRPCPaths(t)
	healing.Default.SetDataDir(root)
	if err := configmgr.Default.Initialize(root); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var events []*services.DaemonEvent
	push := func(ev *services.DaemonEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}

	// bindServiceEvents wires server, provision, and template callbacks.
	unbind := bindServiceEvents("node-bind", push)
	code := int32(0)
	bootMs := int64(1234)
	server.Default.OnStatus(server.StatusEvent{
		ServerID:       "s1",
		Status:         cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
		Reason:         "ready",
		ExitCode:       &code,
		Signal:         "none",
		BootDurationMs: &bootMs,
	})
	server.Default.OnConsole(server.ConsoleMessage{
		ServerID: "s1", Timestamp: time.Now(), Type: cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, Content: "hello",
	})
	server.Default.OnStats(server.Stats{
		ServerID: "s1", Timestamp: time.Now(), CPU: 12.5, Memory: 256, MemoryMax: 1024,
		Players: &server.PlayerCount{Online: 3, Max: 20}, Uptime: 60,
	})
	clearServerTelemetry("s1")
	// Suppressed lines/stats should be ignored cleanly.
	server.Default.OnConsole(server.ConsoleMessage{ServerID: "s1", Content: "ignored"})
	server.Default.OnStats(server.Stats{ServerID: "s1"})

	// Fire provision and template progress callbacks.
	_ = provision.Default.SetupServer(provision.SetupRequest{ServerID: "s-prog", TemplateID: "missing-tpl"})
	template.Default.FailSync("t1", "boom")
	unbind()

	// Heartbeat and hardware info helpers.
	origPubIP := config.C.PublicIP
	config.C.PublicIP = "203.0.113.5"
	t.Cleanup(func() { config.C.PublicIP = origPubIP })

	sendHeartbeat("node-bind", push)
	hw, err := collectHardwareInfo()
	if err != nil || hw == nil {
		t.Fatalf("collectHardwareInfo: hw=%v err=%v", hw, err)
	}
	pushHardwareUpdate(push, hw)

	mu.Lock()
	eventCount := len(events)
	mu.Unlock()
	if eventCount < 4 {
		t.Fatalf("expected >=4 pushed events, got %d", eventCount)
	}

	// RunHealthCheck & UpdateConfig via HandleControlEvent.
	cid1 := "hc1"
	r1 := dispatchAndCapture(t, &DispatchContext{}, &services.ControlEvent{
		CorrelationId: &cid1,
		Event:         &services.ControlEvent_RunHealthCheck{RunHealthCheck: &services.RunHealthCheckRequest{}},
	})
	if !r1.Success {
		t.Fatalf("RunHealthCheck: %v", r1.Error)
	}

	cid2 := "uc1"
	r2 := dispatchAndCapture(t, &DispatchContext{}, &services.ControlEvent{
		CorrelationId: &cid2,
		Event:         &services.ControlEvent_UpdateConfig{UpdateConfig: &cloudv2.NodeRemoteConfig{Version: 3}},
	})
	if !r2.Success {
		t.Fatalf("UpdateConfig: %v", r2.Error)
	}

	// buildAuthHeaders success + invalid key error.
	hdrs, err := buildAuthHeaders("node-bind", testPrivateKeyPEM(t))
	if err != nil || hdrs["x-node-id"] != "node-bind" || hdrs["x-signature"] == "" {
		t.Fatalf("buildAuthHeaders: %+v err=%v", hdrs, err)
	}
	if _, err := buildAuthHeaders("node-bind", "bad-key"); err == nil {
		t.Fatal("expected buildAuthHeaders error on invalid key")
	}
}
