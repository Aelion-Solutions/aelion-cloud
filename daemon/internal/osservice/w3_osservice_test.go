package osservice

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"text/template"

	"github.com/kardianos/service"
)

type w3FakeService struct {
	name         string
	installErr   error
	uninstallErr error
	runErr       error
	installed    bool
	uninstalled  bool
	ran          bool
}

func (f *w3FakeService) Run() error {
	f.ran = true
	return f.runErr
}
func (f *w3FakeService) Start() error   { return nil }
func (f *w3FakeService) Stop() error    { return nil }
func (f *w3FakeService) Restart() error { return nil }
func (f *w3FakeService) Install() error {
	f.installed = true
	return f.installErr
}
func (f *w3FakeService) Uninstall() error {
	f.uninstalled = true
	return f.uninstallErr
}
func (f *w3FakeService) Logger(_ chan<- error) (service.Logger, error)       { return nil, nil }
func (f *w3FakeService) SystemLogger(_ chan<- error) (service.Logger, error) { return nil, nil }
func (f *w3FakeService) String() string                                      { return f.name }
func (f *w3FakeService) Platform() string                                    { return "fake-system" }
func (f *w3FakeService) Status() (service.Status, error)                     { return service.StatusStopped, nil }

type w3FakeSystem struct {
	newErr error
	svc    *w3FakeService
}

func (s *w3FakeSystem) String() string    { return "fake-system" }
func (s *w3FakeSystem) Detect() bool      { return true }
func (s *w3FakeSystem) Interactive() bool { return true }
func (s *w3FakeSystem) New(_ service.Interface, c *service.Config) (service.Service, error) {
	if s.newErr != nil {
		return nil, s.newErr
	}
	s.svc.name = c.Name
	return s.svc, nil
}

func TestW3InstallUninstallAndRun(t *testing.T) {
	origSystems := service.AvailableSystems()
	t.Cleanup(func() { service.ChooseSystem(origSystems...) })

	cfg := DaemonConfig()

	t.Run("Install success and errors", func(t *testing.T) {
		fs := &w3FakeService{}
		service.ChooseSystem(&w3FakeSystem{svc: fs})

		if err := Install(cfg); err != nil {
			t.Fatalf("Install: %v", err)
		}
		if !fs.installed {
			t.Fatal("expected fake service Install called")
		}

		// Empty config name fails service.New.
		if err := Install(&service.Config{}); err == nil {
			t.Fatal("expected service.New error on empty Name")
		}

		// Underlying s.Install error is wrapped with service name.
		fs.installErr = errors.New("access denied")
		err := Install(cfg)
		if err == nil || !strings.Contains(err.Error(), cfg.Name) {
			t.Fatalf("expected wrapped install error, got %v", err)
		}
	})

	t.Run("Uninstall success and errors", func(t *testing.T) {
		fs := &w3FakeService{}
		service.ChooseSystem(&w3FakeSystem{svc: fs})

		if err := Uninstall(cfg); err != nil {
			t.Fatalf("Uninstall: %v", err)
		}
		if !fs.uninstalled {
			t.Fatal("expected fake service Uninstall called")
		}

		if err := Uninstall(&service.Config{}); err == nil {
			t.Fatal("expected service.New error on empty Name")
		}

		fs.uninstallErr = errors.New("not installed")
		err := Uninstall(cfg)
		if err == nil || !strings.Contains(err.Error(), cfg.Name) {
			t.Fatalf("expected wrapped uninstall error, got %v", err)
		}
	})

	t.Run("Run success and errors", func(t *testing.T) {
		fs := &w3FakeService{}
		service.ChooseSystem(&w3FakeSystem{svc: fs})

		if err := Run(cfg, &nopProgram{}); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if !fs.ran {
			t.Fatal("expected fake service Run called")
		}

		if err := Run(&service.Config{}, &nopProgram{}); err == nil {
			t.Fatal("expected service.New error on empty Name")
		}

		fs.runErr = errors.New("run failed")
		if err := Run(cfg, &nopProgram{}); err == nil {
			t.Fatal("expected Run error propagation")
		}
	})
}

func TestDaemonSystemdTemplateWatchdogAndSoftOrdering(t *testing.T) {
	tmpl, err := template.New("daemon").Parse(daemonSystemd)
	if err != nil {
		t.Fatalf("parse daemonSystemd template: %v", err)
	}
	var rendered bytes.Buffer
	err = tmpl.Execute(&rendered, map[string]any{
		"Description":      "Aelion Cloud node agent",
		"Path":             "/opt/aelion/bin/aelion-daemon",
		"Arguments":        []string{"service"},
		"WorkingDirectory": "/var/lib/aelion/daemon",
	})
	if err != nil {
		t.Fatalf("render daemonSystemd template: %v", err)
	}
	unit := rendered.String()
	for _, want := range []string{
		"After=network-online.target aelion-panel.service",
		"Type=notify",
		"NotifyAccess=main",
		"WatchdogSec=30s",
		"TimeoutStartSec=60s",
		"Restart=on-failure",
		"RestartSec=5s",
		"ExecStart=/opt/aelion/bin/aelion-daemon service",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("daemonSystemd missing %q:\n%s", want, unit)
		}
	}
	for _, forbidden := range []string{
		"Type=simple",
		"Requires=aelion-panel",
		"Wants=aelion-panel",
		"BindsTo=aelion-panel",
		"PartOf=aelion-panel",
	} {
		if strings.Contains(unit, forbidden) {
			t.Errorf("daemonSystemd must not contain %q:\n%s", forbidden, unit)
		}
	}
}
