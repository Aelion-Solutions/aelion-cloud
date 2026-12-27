package paths

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// RepoRoot returns the monorepo root (parent of daemon/).
func RepoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	// internal/paths/paths.go -> repo root is ../../../
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func DataRootDir() string {
	if v := os.Getenv("AELION_DATA_DIR"); v != "" {
		return v
	}
	if LaunchedFromGoTool() {
		return filepath.Join(RepoRoot(), "data")
	}
	return currentLayout().DataRoot
}

func ConfigDir() string {
	if os.Getenv("AELION_DATA_DIR") != "" || LaunchedFromGoTool() {
		return DataRootDir()
	}
	return currentLayout().Config
}

func CacheDir() string {
	if os.Getenv("AELION_DATA_DIR") != "" || LaunchedFromGoTool() {
		return filepath.Join(DataRootDir(), ".cache")
	}
	return currentLayout().Cache
}

func LogsDir() string {
	if os.Getenv("AELION_DATA_DIR") != "" || LaunchedFromGoTool() {
		return filepath.Join(DataRootDir(), "logs")
	}
	return currentLayout().Logs
}

// LaunchedFromGoTool is true for `go run` and `go test`.
func LaunchedFromGoTool() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.Contains(filepath.ToSlash(exe), "/go-build")
}

const (
	productWindows = "Aelion"
	productUnix    = "aelion"
	daemonName     = "daemon"
)

type dirs struct {
	Config   string
	EnvFile  string
	Data     string
	Logs     string
	Cache    string
	DataRoot string
}

// SystemMode is true for systemd/Windows service, root on Linux, or AELION_SYSTEM=1.
func SystemMode() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AELION_SYSTEM"))) {
	case "1", "true", "yes":
		return true
	}
	if os.Getenv("INVOCATION_ID") != "" || os.Getenv("NOTIFY_SOCKET") != "" {
		return true
	}
	if runtime.GOOS != "windows" && os.Geteuid() == 0 {
		return true
	}
	return false
}

func xdgBase(getenv func(string) string, home, key, rel string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	if home == "" {
		return filepath.FromSlash(rel)
	}
	return filepath.Join(home, filepath.FromSlash(rel))
}

func linuxSystem(component string) dirs {
	etc := filepath.FromSlash("/etc/aelion")
	lib := filepath.FromSlash("/var/lib/aelion")
	return dirs{
		Config:   etc,
		EnvFile:  filepath.Join(etc, component+".env"),
		Data:     filepath.Join(lib, component),
		Logs:     filepath.Join(filepath.FromSlash("/var/log/aelion"), component),
		Cache:    filepath.Join(filepath.FromSlash("/var/cache/aelion"), component),
		DataRoot: lib,
	}
}

const goosWindows = "windows"

func windowsDirs(root, component, envName string) dirs {
	product := filepath.Join(root, productWindows)
	base := filepath.Join(product, component)
	return dirs{
		Config:   base,
		EnvFile:  filepath.Join(base, envName),
		Data:     filepath.Join(base, "data"),
		Logs:     filepath.Join(base, "logs"),
		Cache:    filepath.Join(base, "cache"),
		DataRoot: product,
	}
}

func windowsSystem(component string, getenv func(string) string, home string) dirs {
	pd := strings.TrimSpace(getenv("ProgramData"))
	if pd == "" {
		drive := strings.TrimSpace(getenv("SystemDrive"))
		if drive == "" {
			if vol := filepath.VolumeName(home); vol != "" {
				drive = vol
			} else {
				drive = "C:"
			}
		}
		pd = filepath.Join(drive, "ProgramData")
	}
	return windowsDirs(pd, component, component+".env")
}

// layoutFor is the host layout for a shipped binary. Keep in sync with
// backend/internal/appdir.layoutFor.
func layoutFor(goos, component string, getenv func(string) string, home string, system bool) dirs {
	switch goos {
	case goosWindows:
		if system {
			return windowsSystem(component, getenv, home)
		}
		local := strings.TrimSpace(getenv("LOCALAPPDATA"))
		if local == "" {
			local = filepath.Join(home, "AppData", "Local")
		}
		return windowsDirs(local, component, ".env")
	default:
		if system {
			return linuxSystem(component)
		}
		cfg := xdgBase(getenv, home, "XDG_CONFIG_HOME", ".config")
		data := xdgBase(getenv, home, "XDG_DATA_HOME", ".local/share")
		state := xdgBase(getenv, home, "XDG_STATE_HOME", ".local/state")
		cache := xdgBase(getenv, home, "XDG_CACHE_HOME", ".cache")
		return dirs{
			Config:   filepath.Join(cfg, productUnix, component),
			EnvFile:  filepath.Join(cfg, productUnix, component, ".env"),
			Data:     filepath.Join(data, productUnix, component),
			Logs:     filepath.Join(state, productUnix, component),
			Cache:    filepath.Join(cache, productUnix, component),
			DataRoot: filepath.Join(data, productUnix),
		}
	}
}

func currentLayout() dirs {
	home, _ := os.UserHomeDir()
	return layoutFor(runtime.GOOS, daemonName, os.Getenv, home, SystemMode())
}

func EnvFile() string {
	if os.Getenv("AELION_DATA_DIR") != "" || LaunchedFromGoTool() {
		return filepath.Join(DataRootDir(), ".env")
	}
	return currentLayout().EnvFile
}

// EnsureLayout creates config/data/logs/cache so a service WorkingDirectory exists.
func EnsureLayout() error {
	for _, dir := range []string{ConfigDir(), DataDir(), LogsDir(), CacheDir(), ServersDir()} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}
	return nil
}

func DataDir() string {
	return filepath.Join(DataRootDir(), "daemon")
}

// AdminSocketPath is the default Unix socket path for the localhost admin API.
func AdminSocketPath() string {
	return filepath.Join(DataDir(), "admin.sock")
}

// AdminTokenPath is the default path for the daemon per-boot admin bearer token.
func AdminTokenPath() string {
	return filepath.Join(DataDir(), "admin.token")
}

// DefaultAdminBind returns the platform-default admin listen bind.
func DefaultAdminBind() string {
	if runtime.GOOS == "windows" {
		return "tcp:127.0.0.1:9100"
	}
	return "unix:" + AdminSocketPath()
}

func ServersDir() string {
	return filepath.Join(DataRootDir(), "servers")
}

func TemplatesDir() string {
	return filepath.Join(DataRootDir(), "templates")
}

func BackupsDir() string {
	return filepath.Join(DataRootDir(), "backups")
}

// DaemonBinary returns path to the aelion-daemon executable.
// Resolution order: AELION_DAEMON_BINARY → co-located with current binary → daemon/bin/ in repo.
func DaemonBinary() string {
	name := "aelion-daemon"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	if v := os.Getenv("AELION_DAEMON_BINARY"); v != "" {
		return v
	}

	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), name)
		if fileExists(candidate) {
			return candidate
		}
	}

	candidate := filepath.Join(RepoRoot(), "daemon", "bin", name)
	if fileExists(candidate) {
		return candidate
	}

	return name
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ValidateResourceID verifies that a server or template identifier is a single
// safe directory component with no traversal, path separators, colons, leading
// dots, or control characters.
func ValidateResourceID(id string) error {
	if id == "" || len(id) > 128 {
		return errors.New("invalid resource id")
	}
	if strings.HasPrefix(id, ".") || strings.Contains(id, "..") {
		return errors.New("invalid resource id")
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '_' && c != '.' {
			return errors.New("invalid resource id")
		}
	}
	return nil
}

// JoinUnder joins base with a single path element and ensures the result stays within base.
func JoinUnder(base, elem string) (string, error) {
	if elem == "" || elem == "." || elem == ".." || strings.Contains(elem, "/") || strings.Contains(elem, `\`) {
		return "", errors.New("invalid path element")
	}
	return JoinUnderPath(base, elem)
}

// JoinUnderPath joins base with a relative path and ensures the result stays within base.
func JoinUnderPath(base, rel string) (string, error) {
	if rel == "" || rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return "", errors.New("invalid relative path")
	}
	base = filepath.Clean(base)
	joined := filepath.Clean(filepath.Join(base, rel))
	if !pathWithin(base, joined) {
		return "", errors.New("path outside base directory")
	}
	return joined, nil
}

func pathWithin(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// ReadFileUnder resolves rel under base (rejecting traversal) then reads the file.
func ReadFileUnder(base, rel string) ([]byte, error) {
	target, err := JoinUnderPath(base, rel)
	if err != nil {
		return nil, err
	}
	// target is JoinUnderPath-validated; traversal outside base is rejected above.
	return os.ReadFile(target) // nosemgrep: go_filesystem_rule-fileread
}
