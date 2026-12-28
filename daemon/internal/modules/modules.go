// Package modules keeps the module set of each server. The panel sends the set
// while a server may still be running. AEmon stores it and applies it at the
// next start, before the process runs, so files never change under a live server.
package modules

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	TargetModule = "module"
	TargetPlugin = "plugin"

	manifestName   = "modules.json"
	manifestSchema = 1
	maxFiles       = 64
	pluginsDir     = "plugins"
)

var (
	moduleIDRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	versionRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	pluginIDRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	jarNameRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}\.jar$`)
	prefixRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{3,63}$`)
)

// File is one JAR a server should have.
type File struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	File     string `json:"file"`
	SHA256   string `json:"sha256"`
	Target   string `json:"target"`
	Required bool   `json:"required,omitempty"`
}

// Set is everything the panel wants on a server.
type Set struct {
	Files           []File   `json:"files"`
	LoaderEnabled   bool     `json:"loaderEnabled"`
	CleanupPrefixes []string `json:"cleanupPrefixes,omitempty"`
	Release         bool     `json:"release,omitempty"`
	// KeepIDs are listed, but the panel has no JAR for them right now. The server
	// keeps what it has of them.
	KeepIDs []string `json:"keepIds,omitempty"`
}

type state struct {
	Set       Set    `json:"set"`
	Installed []File `json:"installed,omitempty"`
}

type manifest struct {
	Schema  int             `json:"schema"`
	Modules []manifestEntry `json:"modules"`
}

type manifestEntry struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	File     string `json:"file"`
	SHA256   string `json:"sha256"`
	Required bool   `json:"required"`
}

// Store holds the sets and the JAR cache of this node.
type Store struct {
	// mu guards the state files and the cache, and is never held during work in a
	// server directory: one stuck server must not hold up the others.
	mu       sync.Mutex
	servers  sync.Map // server id -> *sync.Mutex, taken before mu
	stateDir string
	cacheDir string
}

// NewStore uses the given directories, which must be outside any server directory.
func NewStore(stateDir, cacheDir string) *Store {
	return &Store{stateDir: stateDir, cacheDir: cacheDir}
}

var (
	defaultMu    sync.Mutex
	defaultStore *Store
)

// Default returns the store for the configured servers directory.
func Default() *Store {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	probe, err := filepath.Abs(filepath.Join(config.C.Paths.Servers, "_"))
	if err != nil {
		probe = filepath.Join(config.C.Paths.Servers, "_")
	}
	stateDir := aero.StateDir(probe, "modules")
	if defaultStore == nil || defaultStore.stateDir != stateDir {
		defaultStore = NewStore(stateDir, aero.StateDir(probe, "module-cache"))
	}
	return defaultStore
}

func (s *Store) lockServer(serverID string) (unlock func()) {
	lock, _ := s.servers.LoadOrStore(serverID, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *Store) load(path string) (state, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return readState(path)
}

func (s *Store) save(path string, st state) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeState(path, st)
}

func (s *Store) statePath(serverID string) (string, error) {
	if err := paths.ValidateResourceID(serverID); err != nil {
		return "", err
	}
	return filepath.Join(s.stateDir, serverID+".json"), nil
}

func readState(path string) (state, bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return state{}, false, nil
	}
	if err != nil {
		return state{}, false, err
	}
	var st state
	if err := json.Unmarshal(raw, &st); err != nil {
		return state{}, false, fmt.Errorf("read module set: %w", err)
	}
	return st, true, nil
}

func writeState(path string, st state) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := fsperm.MkdirPrivate(filepath.Dir(path)); err != nil {
		return err
	}
	return fsperm.WriteFilePrivate(path, raw)
}

func validateFile(f File) error {
	if !versionRE.MatchString(f.Version) {
		return fmt.Errorf("module %q has an invalid version", f.ID)
	}
	if !jarNameRE.MatchString(f.File) {
		return fmt.Errorf("module %q has an invalid file name", f.ID)
	}
	if !sha256RE.MatchString(f.SHA256) {
		return fmt.Errorf("module %q has an invalid sha256", f.ID)
	}
	switch f.Target {
	case TargetModule:
		if !moduleIDRE.MatchString(f.ID) {
			return fmt.Errorf("invalid module id %q", f.ID)
		}
	case TargetPlugin:
		if !pluginIDRE.MatchString(f.ID) {
			return fmt.Errorf("invalid plugin id %q", f.ID)
		}
	default:
		return fmt.Errorf("module %q has an unknown target", f.ID)
	}
	return nil
}

func (set Set) validate() error {
	if len(set.Files) > maxFiles {
		return fmt.Errorf("a server can have at most %d modules", maxFiles)
	}
	ids := map[string]bool{}
	names := map[string]bool{}
	for _, f := range set.Files {
		if err := validateFile(f); err != nil {
			return err
		}
		if f.Target == TargetModule && !set.LoaderEnabled {
			return fmt.Errorf("module %q needs the module loader", f.ID)
		}
		name := f.Target + "/" + strings.ToLower(f.File)
		if ids[f.ID] || names[name] {
			return fmt.Errorf("module %q is listed twice", f.ID)
		}
		ids[f.ID], names[name] = true, true
	}
	for _, p := range set.CleanupPrefixes {
		if !prefixRE.MatchString(p) {
			return fmt.Errorf("invalid cleanup prefix %q", p)
		}
	}
	for _, id := range set.KeepIDs {
		if !pluginIDRE.MatchString(id) || ids[id] {
			return fmt.Errorf("invalid module id %q to keep", id)
		}
	}
	return nil
}

// Sync stores the set for the next start. If JARs are missing on this node it
// stores nothing and returns their hashes, so the old set stays in place until
// the new one is complete.
func (s *Store) Sync(serverID string, set Set) (missing []string, err error) {
	statePath, err := s.statePath(serverID)
	if err != nil {
		return nil, err
	}
	if err := set.validate(); err != nil {
		return nil, err
	}
	defer s.lockServer(serverID)()
	s.mu.Lock()
	defer s.mu.Unlock()
	st, _, err := readState(statePath)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, f := range set.Files {
		// A JAR the server already has doesn't need a copy in the cache.
		if !seen[f.SHA256] && !containsFile(st.Installed, f) && !s.cached(f.SHA256) {
			missing = append(missing, f.SHA256)
		}
		seen[f.SHA256] = true
	}
	if len(missing) > 0 {
		return missing, nil
	}
	st.Set = set
	return nil, writeState(statePath, st)
}

// Forget drops the set of a deleted server.
func (s *Store) Forget(serverID string) {
	if statePath, err := s.statePath(serverID); err == nil {
		unlock := s.lockServer(serverID)
		s.mu.Lock()
		_ = os.Remove(statePath)
		s.mu.Unlock()
		unlock()
	}
}

func (s *Store) referenced() (map[string]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	used := map[string]bool{}
	entries, err := os.ReadDir(s.stateDir)
	if errors.Is(err, os.ErrNotExist) {
		return used, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		st, _, err := readState(filepath.Join(s.stateDir, e.Name()))
		if err != nil {
			return nil, err
		}
		for _, f := range st.Set.Files {
			used[f.SHA256] = true
		}
	}
	return used, nil
}

type layout struct {
	manifest string
	dirs     map[string]string
}

func layoutFor(software cloudv2.ServerSoftware) layout {
	aeroDir := path.Dir(filepath.ToSlash(aero.IdentityRelativePath(software)))
	return layout{
		manifest: path.Join(aeroDir, manifestName),
		dirs: map[string]string{
			TargetModule: path.Join(aeroDir, "modules"),
			TargetPlugin: pluginsDir,
		},
	}
}

// Dir is the folder of the module JARs, relative to the server directory.
func Dir(software cloudv2.ServerSoftware) string {
	return filepath.FromSlash(layoutFor(software).dirs[TargetModule])
}

// Apply brings the server directory in line with the stored set. Call it only
// while the server is stopped. A server without a set is left alone. On an error
// before the first change the server keeps the modules it already has.
func (s *Store) Apply(serverID, serverPath string, software cloudv2.ServerSoftware) error {
	statePath, err := s.statePath(serverID)
	if err != nil {
		return err
	}
	if _, found, err := s.load(statePath); err != nil || !found {
		return err
	}
	defer s.lockServer(serverID)()
	st, found, err := s.load(statePath)
	if err != nil || !found {
		return err
	}
	if !aero.SoftwareSupportsAero(software) {
		return nil
	}
	// Root refuses paths that leave the server directory through symlinks.
	root, err := os.OpenRoot(serverPath)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	lay := layoutFor(software)
	var toCopy []File
	for _, f := range st.Set.Files {
		if rootFileHash(root, lay.path(f)) == f.SHA256 {
			continue
		}
		s.mu.Lock()
		cached := s.cached(f.SHA256)
		s.mu.Unlock()
		if !cached {
			// Forget the JAR, so the next Sync asks for it.
			st.Installed = slices.DeleteFunc(st.Installed, func(have File) bool { return sameJar(have, f) })
			return errors.Join(fmt.Errorf("module %s %s is not on this node", f.ID, f.Version), s.save(statePath, st))
		}
		toCopy = append(toCopy, f)
	}

	kept := keptFiles(root, lay, st)
	wanted := append(slices.Clone(st.Set.Files), kept...)
	// Record new files first: after a crash the next run still knows what to clean up.
	previous := st.Installed
	for _, f := range st.Set.Files {
		if !containsFile(previous, f) {
			previous = append(previous, f)
		}
	}
	st.Installed = previous
	if err := s.save(statePath, st); err != nil {
		return err
	}
	for _, f := range toCopy {
		if err := s.copyJar(root, f, lay.path(f)); err != nil {
			return fmt.Errorf("write module %s: %w", f.ID, err)
		}
	}
	// Old JARs go last. If anything fails before that, the server still has them.
	if err := writeManifest(root, lay.manifest, st.Set.LoaderEnabled, wanted); err != nil {
		return err
	}
	if err := removeStaleFiles(root, lay, previous, wanted, st.Set.CleanupPrefixes); err != nil {
		return err
	}
	if st.Set.Release {
		s.mu.Lock()
		defer s.mu.Unlock()
		return os.Remove(statePath)
	}
	st.Installed = wanted
	return s.save(statePath, st)
}

// keptFiles are the installed JARs of the ids to keep. After an interrupted
// update there can be two of one id: the newer record wins if its JAR is intact.
func keptFiles(root *os.Root, lay layout, st state) []File {
	var kept []File
	for _, id := range st.Set.KeepIDs {
		for _, f := range slices.Backward(st.Installed) {
			if f.ID != id || !jarNameRE.MatchString(f.File) || lay.dirs[f.Target] == "" || clashes(st.Set.Files, f) {
				continue
			}
			if rootFileHash(root, lay.path(f)) == f.SHA256 {
				kept = append(kept, f)
				break
			}
		}
	}
	return kept
}

func (l layout) path(f File) string {
	return path.Join(l.dirs[f.Target], f.File)
}

func sameJar(a, b File) bool {
	return a.Target == b.Target && a.File == b.File && a.SHA256 == b.SHA256
}

func containsFile(list []File, want File) bool {
	return slices.ContainsFunc(list, func(f File) bool { return f.ID == want.ID && sameJar(f, want) })
}

func clashes(list []File, want File) bool {
	return slices.ContainsFunc(list, func(f File) bool {
		return f.Target == want.Target && strings.EqualFold(f.File, want.File)
	})
}

func rootFileHash(root *os.Root, name string) string {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	f, err := root.Open(name)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	sum, err := hashFile(f)
	if err != nil {
		return ""
	}
	return sum
}

func (s *Store) copyJar(root *os.Root, f File, dest string) error {
	src, err := os.Open(s.cachePath(f.SHA256))
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	return replaceFile(root, dest, src, fsperm.File)
}

// replaceFile writes next to dest and renames, so dest is never half written.
func replaceFile(root *os.Root, dest string, src io.Reader, perm os.FileMode) error {
	if err := root.MkdirAll(path.Dir(dest), fsperm.Dir); err != nil {
		return err
	}
	tmp := path.Join(path.Dir(dest), "."+path.Base(dest)+".tmp")
	if err := root.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	out, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	if err == nil {
		err = out.Sync()
	}
	if err = errors.Join(err, out.Close()); err == nil {
		err = root.Rename(tmp, dest)
	}
	if err != nil {
		_ = root.Remove(tmp)
	}
	return err
}

func removeStaleFiles(root *os.Root, lay layout, previous, wanted []File, prefixes []string) error {
	keep := map[string]bool{}
	for _, f := range wanted {
		keep[lay.path(f)] = true
	}
	stale := map[string]bool{}
	for _, f := range previous {
		if name := lay.path(f); !keep[name] && jarNameRE.MatchString(f.File) && lay.dirs[f.Target] != "" {
			stale[name] = true
		}
	}
	names, err := listDir(root, pluginsDir)
	if err != nil {
		return err
	}
	for _, file := range names {
		name := path.Join(pluginsDir, file)
		if keep[name] || !strings.HasSuffix(strings.ToLower(file), ".jar") {
			continue
		}
		for _, p := range prefixes {
			if strings.HasPrefix(file, p) {
				stale[name] = true
			}
		}
	}
	for name := range stale {
		info, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) || (err == nil && info.IsDir()) {
			continue
		}
		if err != nil {
			return err
		}
		if err := root.Remove(name); err != nil {
			return err
		}
	}
	return nil
}

func listDir(root *os.Root, name string) ([]string, error) {
	info, err := root.Stat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Opening a named pipe would wait forever.
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", name)
	}
	dir, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	return dir.Readdirnames(-1)
}

func writeManifest(root *os.Root, name string, loader bool, files []File) error {
	m := manifest{Schema: manifestSchema}
	for _, f := range files {
		if f.Target == TargetModule {
			m.Modules = append(m.Modules, manifestEntry{
				ID: f.ID, Version: f.Version, File: f.File, SHA256: f.SHA256, Required: f.Required,
			})
		}
	}
	if !loader || len(m.Modules) == 0 {
		if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(root, name, strings.NewReader(string(raw)+"\n"), fsperm.File)
}
