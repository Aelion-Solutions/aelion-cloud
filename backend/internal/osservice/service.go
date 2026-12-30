// Package osservice installs and runs the panel as a systemd unit or Windows service.
package osservice

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/kardianos/service"
)

const panelSystemd = `[Unit]
Description={{.Description}}
# Ordered after a local database, so that it also stops before it.
After=network-online.target postgresql.service redis.service redis-server.service valkey.service
Wants=network-online.target

[Service]
Type=notify
NotifyAccess=main
ExecStart={{.Path}}{{range .Arguments}} {{.}}{{end}}
WorkingDirectory={{.WorkingDirectory}}
WatchdogSec=30s
TimeoutStartSec=60s
TimeoutStopSec=30
Restart=on-failure
RestartSec=5s
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
Environment=AELION_SYSTEM=1
EnvironmentFile=-/etc/aelion/panel.env
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
`

// PanelConfig returns the OS service definition for the panel binary.
func PanelConfig(binaryName string) *service.Config {
	exe, err := os.Executable()
	if err != nil {
		exe = binaryName
	}
	cfg := &service.Config{
		Name:             "aelion-panel",
		DisplayName:      "Aelion Cloud Panel",
		Description:      "Aelion Cloud panel (dashboard, API, and daemon RPC)",
		WorkingDirectory: panelWorkDir(exe),
		Arguments:        []string{"service"},
		EnvVars:          map[string]string{"AELION_SYSTEM": "1"},
		Option: service.KeyValue{
			"Restart":     "on-failure",
			"RestartSec":  "5",
			"LimitNOFILE": "1048576",
		},
	}
	if runtime.GOOS == "linux" {
		cfg.Option["SystemdScript"] = panelSystemd
	}
	return cfg
}

// Install registers the OS service.
func Install(cfg *service.Config) error {
	prg := nopProgram{}
	s, err := service.New(&prg, cfg)
	if err != nil {
		return err
	}
	if err := s.Install(); err != nil {
		return fmt.Errorf("install service %s: %w", cfg.Name, err)
	}
	return nil
}

// Uninstall removes the OS service.
func Uninstall(cfg *service.Config) error {
	prg := nopProgram{}
	s, err := service.New(&prg, cfg)
	if err != nil {
		return err
	}
	if err := s.Uninstall(); err != nil {
		return fmt.Errorf("uninstall service %s: %w", cfg.Name, err)
	}
	return nil
}

// Run blocks as an OS service (Start/Stop callbacks on prg).
func Run(cfg *service.Config, prg service.Interface) error {
	s, err := service.New(prg, cfg)
	if err != nil {
		return err
	}
	return s.Run()
}

func panelWorkDir(exe string) string {
	switch runtime.GOOS {
	case "linux":
		return "/var/lib/aelion/panel"
	case "windows":
		pd := os.Getenv("ProgramData")
		if pd == "" {
			pd = `C:\ProgramData`
		}
		return filepath.Join(pd, "Aelion", "panel")
	default:
		return filepath.Dir(exe)
	}
}

type nopProgram struct{}

func (nopProgram) Start(service.Service) error { return nil }
func (nopProgram) Stop(service.Service) error  { return nil }
