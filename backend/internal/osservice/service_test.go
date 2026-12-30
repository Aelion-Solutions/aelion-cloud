package osservice

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
	"text/template"
)

func TestPanelConfigServiceArguments(t *testing.T) {
	cfg := PanelConfig("aelion-panel")
	if len(cfg.Arguments) != 1 || cfg.Arguments[0] != "service" {
		t.Fatalf("Arguments = %v, want [service]", cfg.Arguments)
	}
	if cfg.Name != "aelion-panel" {
		t.Fatalf("Name = %q", cfg.Name)
	}
	if cfg.EnvVars["AELION_SYSTEM"] != "1" {
		t.Fatal("service must set AELION_SYSTEM=1")
	}
	if runtime.GOOS == "linux" && cfg.WorkingDirectory != "/var/lib/aelion/panel" {
		t.Fatalf("WorkingDirectory = %q", cfg.WorkingDirectory)
	}
	if runtime.GOOS == "windows" && !strings.Contains(cfg.WorkingDirectory, `Aelion\panel`) {
		t.Fatalf("WorkingDirectory = %q", cfg.WorkingDirectory)
	}
}

func TestPanelSystemdTemplateWatchdogAndNotifyDirectives(t *testing.T) {
	tmpl, err := template.New("panel").Parse(panelSystemd)
	if err != nil {
		t.Fatalf("parse panelSystemd template: %v", err)
	}
	var rendered bytes.Buffer
	err = tmpl.Execute(&rendered, map[string]any{
		"Description":      "Aelion Cloud panel",
		"Path":             "/opt/aelion/bin/aelion-panel",
		"Arguments":        []string{"service"},
		"WorkingDirectory": "/var/lib/aelion/panel",
	})
	if err != nil {
		t.Fatalf("render panelSystemd template: %v", err)
	}
	unit := rendered.String()
	for _, want := range []string{
		"After=network-online.target postgresql.service",
		"Type=notify",
		"NotifyAccess=main",
		"WatchdogSec=30s",
		"TimeoutStartSec=60s",
		"Restart=on-failure",
		"RestartSec=5s",
		"ExecStart=/opt/aelion/bin/aelion-panel service",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("panelSystemd missing %q:\n%s", want, unit)
		}
	}
	if strings.Contains(unit, "Type=simple") {
		t.Errorf("panelSystemd must not use Type=simple:\n%s", unit)
	}
}
