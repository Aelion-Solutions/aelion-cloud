package modules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	paper    = cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER
	velocity = cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY
)

type fixture struct {
	t      *testing.T
	store  *Store
	server string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := t.TempDir()
	server := filepath.Join(base, "servers", "srv1")
	if err := os.MkdirAll(server, 0o750); err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, server: server, store: NewStore(filepath.Join(base, "state"), filepath.Join(base, "cache"))}
}

func (f *fixture) upload(content string) string {
	f.t.Helper()
	raw := sha256.Sum256([]byte(content))
	sum := hex.EncodeToString(raw[:])
	half := len(content) / 2
	for _, c := range []Chunk{
		{SHA256: sum, UploadID: "u1", Content: []byte(content[:half])},
		{SHA256: sum, UploadID: "u1", Offset: int64(half), Content: []byte(content[half:]), Final: true},
	} {
		if err := f.store.PutChunk(c); err != nil {
			f.t.Fatal(err)
		}
	}
	return sum
}

func (f *fixture) sync(set Set) {
	f.t.Helper()
	missing, err := f.store.Sync("srv1", set)
	if err != nil || len(missing) > 0 {
		f.t.Fatalf("sync: missing=%v err=%v", missing, err)
	}
}

func (f *fixture) apply(sw cloudv2.ServerSoftware) {
	f.t.Helper()
	if err := f.store.Apply("srv1", f.server, sw); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) write(rel, content string) {
	f.t.Helper()
	p := filepath.Join(f.server, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) wantFile(rel, content string) {
	f.t.Helper()
	got, err := os.ReadFile(filepath.Join(f.server, rel))
	if err != nil || string(got) != content {
		f.t.Fatalf("%s = %q, %v; want %q", rel, got, err, content)
	}
}

func (f *fixture) wantGone(rel string) {
	f.t.Helper()
	if _, err := os.Lstat(filepath.Join(f.server, rel)); !os.IsNotExist(err) {
		f.t.Fatalf("%s still exists (%v)", rel, err)
	}
}

func module(id, sum string) File {
	return File{ID: id, Version: "1.0.0", File: id + "-1.0.0.jar", SHA256: sum, Target: TargetModule}
}

func TestServerWithoutSetIsUntouched(t *testing.T) {
	f := newFixture(t)
	f.write("plugins/aelion-signs-1.jar", "old")
	f.apply(paper)
	f.wantFile("plugins/aelion-signs-1.jar", "old")
	f.wantGone("plugins/AelionAero")
}

func TestSyncReportsMissingAndKeepsOldSet(t *testing.T) {
	f := newFixture(t)
	signs := f.upload("signs jar")
	f.sync(Set{LoaderEnabled: true, Files: []File{module("signs", signs)}})

	absent := strings.Repeat("a", 64)
	missing, err := f.store.Sync("srv1", Set{LoaderEnabled: true, Files: []File{module("party", absent)}})
	if err != nil || len(missing) != 1 || missing[0] != absent {
		t.Fatalf("missing=%v err=%v", missing, err)
	}
	f.apply(paper)
	f.wantFile("plugins/AelionAero/modules/signs-1.0.0.jar", "signs jar")
	f.wantGone("plugins/AelionAero/modules/party-1.0.0.jar")
}

func TestSyncDoesNotTouchServerBeforeStart(t *testing.T) {
	f := newFixture(t)
	f.sync(Set{LoaderEnabled: true, Files: []File{module("signs", f.upload("signs jar"))}})
	f.wantGone("plugins")
}

func TestApplyWritesManifestAndReplacesModules(t *testing.T) {
	f := newFixture(t)
	first := module("signs", f.upload("signs jar"))
	first.Required = true
	f.sync(Set{LoaderEnabled: true, Files: []File{first}})
	f.apply(paper)

	raw, err := os.ReadFile(filepath.Join(f.server, "plugins/AelionAero/modules.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.Schema != 1 || len(m.Modules) != 1 || m.Modules[0].ID != "signs" || !m.Modules[0].Required || m.Modules[0].SHA256 != first.SHA256 {
		t.Fatalf("unexpected manifest %+v", m)
	}

	f.write("plugins/AelionAero/modules/local-dev.jar", "local")
	f.write("plugins/AelionAero/modules/signs/config.yml", "settings")
	next := module("signs", f.upload("signs jar 2"))
	next.Version, next.File = "2.0.0", "signs-2.0.0.jar"
	f.sync(Set{LoaderEnabled: true, Files: []File{next}})
	f.apply(paper)
	f.wantFile("plugins/AelionAero/modules/signs-2.0.0.jar", "signs jar 2")
	f.wantGone("plugins/AelionAero/modules/signs-1.0.0.jar")
	f.wantFile("plugins/AelionAero/modules/local-dev.jar", "local")
	f.wantFile("plugins/AelionAero/modules/signs/config.yml", "settings")
}

func TestApplyRepairsChangedJar(t *testing.T) {
	f := newFixture(t)
	f.sync(Set{LoaderEnabled: true, Files: []File{module("signs", f.upload("signs jar"))}})
	f.apply(paper)
	f.write("plugins/AelionAero/modules/signs-1.0.0.jar", "tampered")
	f.apply(paper)
	f.wantFile("plugins/AelionAero/modules/signs-1.0.0.jar", "signs jar")
}

func TestApplyKeepsEverythingWhenCacheIsEmpty(t *testing.T) {
	f := newFixture(t)
	f.sync(Set{LoaderEnabled: true, Files: []File{module("signs", f.upload("signs jar"))}})
	f.apply(paper)
	next := module("signs", f.upload("signs jar 2"))
	next.File = "signs-2.0.0.jar"
	f.sync(Set{LoaderEnabled: true, Files: []File{next}})
	if err := os.RemoveAll(f.store.cacheDir); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Apply("srv1", f.server, paper); err == nil {
		t.Fatal("expected an error for a JAR that isn't on the node")
	}
	f.wantFile("plugins/AelionAero/modules/signs-1.0.0.jar", "signs jar")
}

func TestVelocityUsesLowercaseFolder(t *testing.T) {
	f := newFixture(t)
	f.sync(Set{LoaderEnabled: true, Files: []File{module("party", f.upload("party jar"))}})
	f.apply(velocity)
	f.wantFile("plugins/aelionaero/modules/party-1.0.0.jar", "party jar")
}

func TestPluginTargetCleansOldVersionsByPrefix(t *testing.T) {
	f := newFixture(t)
	f.write("plugins/aelion-signs-0.9.jar", "old")
	f.write("plugins/other.jar", "other")
	sum := f.upload("signs jar")
	f.sync(Set{CleanupPrefixes: []string{"aelion-signs-"}, Files: []File{
		{ID: "signs", Version: "1.0.0", File: "aelion-signs-1.0.0.jar", SHA256: sum, Target: TargetPlugin},
	}})
	f.apply(paper)
	f.wantFile("plugins/aelion-signs-1.0.0.jar", "signs jar")
	f.wantFile("plugins/other.jar", "other")
	f.wantGone("plugins/aelion-signs-0.9.jar")
	f.wantGone("plugins/AelionAero/modules.json")
}

func TestReleaseRemovesModulesAndForgetsServer(t *testing.T) {
	f := newFixture(t)
	f.sync(Set{LoaderEnabled: true, Files: []File{module("signs", f.upload("signs jar"))}})
	f.apply(paper)
	f.sync(Set{Release: true})
	f.apply(paper)
	f.wantGone("plugins/AelionAero/modules.json")
	f.wantGone("plugins/AelionAero/modules/signs-1.0.0.jar")
	if p, _ := f.store.statePath("srv1"); fileExists(p) {
		t.Fatal("state should be gone")
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestApplyRefusesSymlinkOutOfServerDirectory(t *testing.T) {
	f := newFixture(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(f.server, "plugins")); err != nil {
		t.Skip("symlinks not available")
	}
	f.sync(Set{LoaderEnabled: true, Files: []File{module("signs", f.upload("signs jar"))}})
	if err := f.store.Apply("srv1", f.server, paper); err == nil {
		t.Fatal("expected an error")
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 0 {
		t.Fatalf("wrote outside the server directory: %v", entries)
	}
}

func TestPutChunkRejectsBadUploads(t *testing.T) {
	f := newFixture(t)
	sum := strings.Repeat("b", 64)
	if err := f.store.PutChunk(Chunk{SHA256: sum, UploadID: "u", Content: []byte("x"), Final: true}); err == nil {
		t.Fatal("wrong hash accepted")
	}
	if err := f.store.PutChunk(Chunk{SHA256: sum, UploadID: "u", Offset: 5, Content: []byte("x")}); err == nil {
		t.Fatal("part without a start accepted")
	}
	if err := f.store.PutChunk(Chunk{SHA256: "../x", UploadID: "u"}); err == nil {
		t.Fatal("bad hash accepted")
	}
	if err := f.store.PutChunk(Chunk{SHA256: sum, UploadID: "../u"}); err == nil {
		t.Fatal("bad upload id accepted")
	}
}

func TestSyncRejectsInvalidSets(t *testing.T) {
	f := newFixture(t)
	sum := f.upload("jar")
	ok := module("signs", sum)
	bad := map[string]Set{
		"version":       {LoaderEnabled: true, Files: []File{{ID: "signs", Version: "1.0 beta", File: "x.jar", SHA256: sum, Target: TargetModule}}},
		"file name":     {LoaderEnabled: true, Files: []File{{ID: "signs", Version: "1", File: "../x.jar", SHA256: sum, Target: TargetModule}}},
		"module id":     {LoaderEnabled: true, Files: []File{{ID: "Signs", Version: "1", File: "x.jar", SHA256: sum, Target: TargetModule}}},
		"target":        {LoaderEnabled: true, Files: []File{{ID: "signs", Version: "1", File: "x.jar", SHA256: sum, Target: "world"}}},
		"twice":         {LoaderEnabled: true, Files: []File{ok, ok}},
		"loader is off": {Files: []File{ok}},
		"prefix":        {CleanupPrefixes: []string{""}},
	}
	for name, set := range bad {
		if _, err := f.store.Sync("srv1", set); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := f.store.Sync("../srv1", Set{}); err == nil {
		t.Error("server id: accepted")
	}
}

func TestPruneKeepsUsedJars(t *testing.T) {
	f := newFixture(t)
	used, unused := f.upload("used"), f.upload("unused")
	f.sync(Set{LoaderEnabled: true, Files: []File{module("signs", used)}})
	f.store.prune(time.Now().Add(2 * cacheRetention))
	if !f.store.cached(used) || f.store.cached(unused) {
		t.Fatal("prune must drop only JARs no server names")
	}
}

func TestKeptIDsStayAsTheyAre(t *testing.T) {
	f := newFixture(t)
	signs, party := f.upload("signs"), f.upload("party")
	plugin := File{ID: "nick", Version: "1.0.0", File: "nick-1.0.0.jar", SHA256: signs, Target: TargetPlugin}
	f.sync(Set{LoaderEnabled: true, Files: []File{module("signs", signs), module("party", party), plugin}})
	f.apply(paper)

	// Two starts: the record of a kept JAR must survive the first one.
	for range 2 {
		f.sync(Set{LoaderEnabled: true, Files: []File{module("party", party)}, KeepIDs: []string{"signs", "nick"}})
		f.apply(paper)
		f.wantFile("plugins/AelionAero/modules/signs-1.0.0.jar", "signs")
		f.wantFile("plugins/nick-1.0.0.jar", "signs")
		raw, err := os.ReadFile(filepath.Join(f.server, "plugins/AelionAero/modules.json"))
		if err != nil || !strings.Contains(string(raw), `"signs"`) || !strings.Contains(string(raw), `"party"`) {
			t.Fatalf("modules.json = %s, %v", raw, err)
		}
	}
	f.sync(Set{LoaderEnabled: true, KeepIDs: []string{"nick"}})
	f.apply(paper)
	f.wantGone("plugins/AelionAero/modules/signs-1.0.0.jar")
	f.wantGone("plugins/AelionAero/modules.json")
	f.wantFile("plugins/nick-1.0.0.jar", "signs")
	f.sync(Set{})
	f.apply(paper)
	f.wantGone("plugins/nick-1.0.0.jar")
}

func TestOldJarStaysWhenManifestCannotBeWritten(t *testing.T) {
	f := newFixture(t)
	f.write("plugins/aelion-signs-1.jar", "old")
	f.write("plugins/AelionAero/modules.json/file", "x")
	f.sync(Set{LoaderEnabled: true, Files: []File{module("signs", f.upload("new"))}, CleanupPrefixes: []string{"aelion-signs-"}})
	if err := f.store.Apply("srv1", f.server, paper); err == nil {
		t.Fatal("want an error")
	}
	f.wantFile("plugins/aelion-signs-1.jar", "old")
}

func TestInstalledJarNeedsNoCacheCopy(t *testing.T) {
	f := newFixture(t)
	set := Set{LoaderEnabled: true, Files: []File{module("signs", f.upload("signs"))}}
	f.sync(set)
	f.apply(paper)
	if err := os.RemoveAll(f.store.cacheDir); err != nil {
		t.Fatal(err)
	}
	f.sync(set)
	f.apply(paper)

	// Without the installed copy the node has to ask for the JAR again.
	if err := os.Remove(filepath.Join(f.server, "plugins/AelionAero/modules/signs-1.0.0.jar")); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Apply("srv1", f.server, paper); err == nil {
		t.Fatal("want an error")
	}
	if missing, err := f.store.Sync("srv1", set); err != nil || len(missing) != 1 {
		t.Fatalf("missing = %v, %v", missing, err)
	}
}

func TestPluginsThatIsNoDirectoryDoesNotBlock(t *testing.T) {
	f := newFixture(t)
	f.write("plugins", "not a directory")
	f.sync(Set{CleanupPrefixes: []string{"aelion-signs-"}})
	if err := f.store.Apply("srv1", f.server, paper); err == nil {
		t.Fatal("want an error")
	}
}

func TestStuckServerDoesNotHoldUpOthers(t *testing.T) {
	f := newFixture(t)
	defer f.store.lockServer("srv1")()
	done := make(chan error, 1)
	go func() {
		_, err := f.store.Sync("srv2", Set{})
		done <- errors.Join(err, f.store.Apply("srv2", f.server, paper), f.store.Apply("srv3", f.server, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER))
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("another server had to wait")
	}
}
