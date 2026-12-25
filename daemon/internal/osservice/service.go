// Package osservice installs and runs the daemon as a systemd unit or Windows service.
package osservice

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/kardianos/service"
)

const daemonSystemd = `[Unit]
Description={{.Description}}
After=network-online.target aelion-panel.service
Wants=network-online.target

[Service]
Type=notify
NotifyAccess=main
ExecStart={{.Path}}{{range .Arguments}} {{.}}{{end}}
WorkingDirectory={{.WorkingDirectory}}
WatchdogSec=30s
TimeoutStartSec=60s
TimeoutStopSec=90
Restart=on-failure
RestartSec=5s
Environment=AELION_SYSTEM=1
EnvironmentFile=-/etc/aelion/daemon.env
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
`

func DaemonConfig() *service.Config {
	exe, err := os.Executable()
	if err != nil {
		exe = "aelion-daemon"
	}
	cfg := &service.Config{
		Name:             "aelion-daemon",
		DisplayName:      "Aelion Cloud Daemon",
		Description:      "Aelion Cloud node agent (Minecraft process host)",
		WorkingDirectory: daemonWorkDir(exe),
		Arguments:        []string{"service"},
		EnvVars:          map[string]string{"AELION_SYSTEM": "1"},
		Option: service.KeyValue{
			"Restart":     "on-failure",
			"RestartSec":  "5",
			"LimitNOFILE": "1048576",
		},
	}
	if runtime.GOOS == "linux" {
		cfg.Option["SystemdScript"] = daemonSystemd
	}
	return cfg
}

func Install(cfg *service.Config) error {
	s, err := service.New(&nopProgram{}, cfg)
	if err != nil {
		return err
	}
	if err := s.Install(); err != nil {
		return fmt.Errorf("install service %s: %w", cfg.Name, err)
	}
	return nil
}

func Uninstall(cfg *service.Config) error {
	s, err := service.New(&nopProgram{}, cfg)
	if err != nil {
		return err
	}
	if err := s.Uninstall(); err != nil {
		return fmt.Errorf("uninstall service %s: %w", cfg.Name, err)
	}
	return nil
}

func Run(cfg *service.Config, prg service.Interface) error {
	s, err := service.New(prg, cfg)
	if err != nil {
		return err
	}
	return s.Run()
}

func daemonWorkDir(exe string) string {
	switch runtime.GOOS {
	case "linux":
		return "/var/lib/aelion/daemon"
	case "windows":
		pd := os.Getenv("ProgramData")
		if pd == "" {
			pd = `C:\ProgramData`
		}
		return filepath.Join(pd, "Aelion", "daemon")
	default:
		return filepath.Dir(exe)
	}
}

type nopProgram struct{}

func (nopProgram) Start(service.Service) error { return nil }
func (nopProgram) Stop(service.Service) error  { return nil }
