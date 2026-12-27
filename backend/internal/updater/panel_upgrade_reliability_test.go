package updater

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

func TestTriggerPanelUpdate_HealthFailureRollsBackAndAllowsDevVersion(t *testing.T) {
	t.Cleanup(func() { panelUpgradeActive.Store(false) })

	// 1. Upgrading from non-semver "dev" build must not be blocked by downgrade pre-check.
	dir := t.TempDir()
	binPath := filepath.Join(dir, PanelBinaryName("linux"))
	bakPath := binPath + ".bak"
	if err := os.WriteFile(binPath, []byte("bad-new-panel"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bakPath, []byte("good-old-panel"), 0o755); err != nil {
		t.Fatal(err)
	}

	var restarts atomic.Int32
	rollbackDone := make(chan struct{}, 1)
	res, err := TriggerPanelUpdate(context.Background(), PanelUpdateInput{
		Channel:       "stable",
		TargetVersion: "v0.9.0",
	}, PanelUpgradeConfig{
		CurrentVersion:   "dev",
		TargetBinaryPath: binPath,
		RestartDelay:     5 * time.Millisecond,
		HealthTimeout:    40 * time.Millisecond,
		HealthInterval:   10 * time.Millisecond,
		Restorecon:       func(string) error { return nil },
		RunUpdater: func(_ context.Context, _ Options, _ string) (*Result, error) {
			return &Result{
				CurrentVersion:    "dev",
				TargetVersion:     "v0.9.0",
				Channel:           ChannelStable,
				UpdateAvailable:   true,
				VerifiedSignature: true,
				VerifiedChecksum:  true,
				Applied:           true,
				BackupPaths:       map[string]string{PanelBinaryName("linux"): bakPath},
			}, nil
		},
		RestartService: func(_ context.Context, _ string) error {
			if restarts.Add(1) == 2 {
				select {
				case rollbackDone <- struct{}{}:
				default:
				}
			}
			return nil
		},
		CheckHealth: func(_ context.Context, _ string) error {
			return errors.New("new panel failed startup health probe")
		},
	})
	if err != nil || !res.Applied || !res.RestartScheduled {
		t.Fatalf("TriggerPanelUpdate(dev): res=%+v err=%v", res, err)
	}

	select {
	case <-rollbackDone:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for rollback restart; restarts=%d", restarts.Load())
	}

	got, _ := os.ReadFile(binPath)
	if string(got) != "good-old-panel" {
		t.Fatalf("expected rollback to good-old-panel, got %q", string(got))
	}

	// 2. Detached restart helper receives target path and health TLS config.
	panelUpgradeActive.Store(false)
	launched := make(chan pkgupdater.CompleteRestartOptions, 1)
	res2, err := TriggerPanelUpdate(context.Background(), PanelUpdateInput{Channel: "stable"}, PanelUpgradeConfig{
		CurrentVersion:      "0.8.0",
		TargetBinaryPath:    binPath,
		HealthURL:           "https://127.0.0.1/api/health",
		HealthTLSServerName: "panel.example.com",
		RestartDelay:        5 * time.Millisecond,
		RunUpdater: func(_ context.Context, _ Options, _ string) (*Result, error) {
			return &Result{
				CurrentVersion:  "0.8.0",
				TargetVersion:   "v0.9.0",
				Channel:         ChannelStable,
				UpdateAvailable: true,
				Applied:         true,
				BackupPaths:     map[string]string{PanelBinaryName("linux"): bakPath},
			}, nil
		},
		LaunchRestartHelper: func(_ context.Context, helperBin string, opts pkgupdater.CompleteRestartOptions) error {
			if helperBin != binPath {
				return errors.New("unexpected helperBin")
			}
			launched <- opts
			return nil
		},
	})
	if err != nil || !res2.RestartScheduled {
		t.Fatalf("TriggerPanelUpdate detached: res=%+v err=%v", res2, err)
	}
	select {
	case gotOpts := <-launched:
		if gotOpts.HealthTLSServerName != "panel.example.com" || len(gotOpts.Targets) != 1 || gotOpts.Targets[0].TargetPath != binPath {
			t.Fatalf("unexpected detached CompleteRestartOptions: %+v", gotOpts)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for LaunchRestartHelper")
	}
}

func TestDefaultPanelHealthTLSServerNameFrom(t *testing.T) {
	t.Setenv("TLS_CERT", "")
	t.Setenv("HTTPS_CERT", "")
	t.Setenv("AELION_PUBLIC_URL", "")
	t.Setenv("PANEL_URL", "")
	t.Setenv("PUBLIC_URL", "")
	t.Setenv("API_URL", "")
	t.Setenv("BACKEND_URL", "")

	dir := t.TempDir()
	certPath := writeSelfSignedTestCert(t, dir, []string{"panel.aelion.test"})
	envFile := filepath.Join(dir, "panel.env")

	// 1. No TLS_CERT -> empty server name.
	if err := os.WriteFile(envFile, []byte("PORT=8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultPanelHealthTLSServerNameFrom(envFile); got != "" {
		t.Fatalf("non-TLS serverName = %q, want empty", got)
	}

	// 2. TLS_CERT + AELION_PUBLIC_URL -> extracts domain hostname.
	if err := os.WriteFile(envFile, []byte("TLS_CERT="+certPath+"\nAELION_PUBLIC_URL=https://cloud.example.org:8443/panel\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultPanelHealthTLSServerNameFrom(envFile); got != "cloud.example.org" {
		t.Fatalf("AELION_PUBLIC_URL serverName = %q, want cloud.example.org", got)
	}

	// 3. TLS_CERT without public URL -> falls back to leaf certificate DNS SAN.
	if err := os.WriteFile(envFile, []byte("TLS_CERT="+certPath+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := defaultPanelHealthTLSServerNameFrom(envFile); got != "panel.aelion.test" {
		t.Fatalf("cert SAN serverName = %q, want panel.aelion.test", got)
	}
}

func writeSelfSignedTestCert(t *testing.T, dir string, dnsNames []string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: dnsNames[0]},
		DNSNames:     dnsNames,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "cert.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(certPath, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	return certPath
}
