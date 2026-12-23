// Package appdir resolves writable panel directories.
//
// go run / go test keep repo-relative cwd paths (data/, logs/).
// AELION_DATA_DIR forces a compact root: <dir>/{.env,data/,logs/} (Docker).
// Otherwise a built binary follows the host conventions:
//
//	Linux service / root:  config /etc/aelion/panel.env
//	                       data   /var/lib/aelion/panel
//	                       logs   /var/log/aelion/panel
//	                       binary install prefix (docs): /opt/aelion/bin
//	Linux unprivileged:    XDG (~/.config, ~/.local/share, ~/.local/state)/aelion/panel
//	Windows service:       %ProgramData%\Aelion\panel
//	Windows console:       %LOCALAPPDATA%\Aelion\panel
//	                       binary install prefix (docs): %ProgramFiles%\Aelion
package appdir

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	productWindows = "Aelion"
	productUnix    = "aelion"
	panelName      = "panel"
)

const starterEnv = `# Aelion Cloud panel config - created on first run. Edit and restart.
# Override all paths with AELION_DATA_DIR.

PORT=8080
# DATABASE_URL=postgresql://aelion:aelion@localhost:5432/aelion
# REDIS_URL=redis://localhost:6379
# JWT_SECRET=
# JWT_REFRESH_SECRET=
`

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

func compact(root string) dirs {
	return dirs{
		Config:   root,
		EnvFile:  filepath.Join(root, ".env"),
		Data:     filepath.Join(root, "data"),
		Logs:     filepath.Join(root, "logs"),
		Cache:    filepath.Join(root, ".cache"),
		DataRoot: root,
	}
}

// LaunchedFromGoTool is true for `go run` and `go test` (temp go-build exe).
func LaunchedFromGoTool() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.Contains(filepath.ToSlash(exe), "/go-build")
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
	product := filepath.Join(pd, productWindows)
	base := filepath.Join(product, component)
	return dirs{
		Config:   base,
		EnvFile:  filepath.Join(base, component+".env"),
		Data:     filepath.Join(base, "data"),
		Logs:     filepath.Join(base, "logs"),
		Cache:    filepath.Join(base, "cache"),
		DataRoot: product,
	}
}

// layoutFor is the host layout for a shipped binary. Keep in sync with
// daemon/internal/paths.layoutFor.
func layoutFor(goos, component string, getenv func(string) string, home string, system bool) dirs {
	switch goos {
	case "windows":
		if system {
			return windowsSystem(component, getenv, home)
		}
		local := strings.TrimSpace(getenv("LOCALAPPDATA"))
		if local == "" {
			local = filepath.Join(home, "AppData", "Local")
		}
		product := filepath.Join(local, productWindows)
		base := filepath.Join(product, component)
		return dirs{
			Config:   base,
			EnvFile:  filepath.Join(base, ".env"),
			Data:     filepath.Join(base, "data"),
			Logs:     filepath.Join(base, "logs"),
			Cache:    filepath.Join(base, "cache"),
			DataRoot: product,
		}
	default:
		// Linux is the supported Unix. Unprivileged console runs use XDG;
		// services and root use FHS (/etc, /var/lib, /var/log). macOS is not supported.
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

func current() dirs {
	if v := strings.TrimSpace(os.Getenv("AELION_DATA_DIR")); v != "" {
		return compact(v)
	}
	if LaunchedFromGoTool() {
		cwd, err := os.Getwd()
		if err != nil {
			return compact(".")
		}
		return compact(cwd)
	}
	home, _ := os.UserHomeDir()
	return layoutFor(runtime.GOOS, panelName, os.Getenv, home, SystemMode())
}

// Root is the config directory (AELION_DATA_DIR / cwd for go run).
func Root() string { return current().Config }

func ConfigDir() string { return current().Config }
func DataDir() string   { return current().Data }
func LogsDir() string   { return current().Logs }
func CacheDir() string  { return current().Cache }
func LogFile() string   { return filepath.Join(LogsDir(), "aelion.log") }
func EnvFile() string   { return current().EnvFile }

func isCloudRepo(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "backend", "go.mod")); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "package.json"))
	return err == nil
}

// DetectRepoRoot walks cwd and the executable directory for the monorepo root.
// Used so a binary launched from a checkout still picks up the repo .env
// for DATABASE_URL / REDIS_URL without copying secrets into the user dirs.
func DetectRepoRoot() (string, bool) {
	var starts []string
	if cwd, err := os.Getwd(); err == nil {
		starts = append(starts, cwd)
	}
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	for _, start := range starts {
		dir := start
		for range 10 {
			if isCloudRepo(dir) {
				return dir, true
			}
			next := filepath.Dir(dir)
			if next == dir {
				break
			}
			dir = next
		}
	}
	return "", false
}

// InstallPath is used for secrets HWID. go run uses cwd; binaries use the exe dir.
func InstallPath() string {
	if LaunchedFromGoTool() {
		cwd, err := os.Getwd()
		if err != nil {
			return "."
		}
		return cwd
	}
	exe, err := os.Executable()
	if err != nil {
		return ConfigDir()
	}
	return filepath.Dir(exe)
}

// Ensure creates config/data/logs and writes a starter env file for shipped binaries.
func Ensure() error {
	return ensure(LaunchedFromGoTool())
}

func ensure(fromGoTool bool) error {
	if err := os.MkdirAll(ConfigDir(), 0o750); err != nil {
		return err
	}
	if err := os.MkdirAll(DataDir(), 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(LogsDir(), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(CacheDir(), 0o700); err != nil {
		return err
	}
	if fromGoTool {
		return nil
	}
	path := EnvFile()
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte(starterEnv), 0o600)
}
