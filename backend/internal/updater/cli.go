package updater

import (
	"bufio"
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"

	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

// defaultPanelEnvFile is the systemd panel env file read for PORT/TLS defaults.
// Overridable in unit tests.
var defaultPanelEnvFile = "/etc/aelion/panel.env"

// RunCLI parses `aelion-panel upgrade [flags]` and executes the updater.
func RunCLI(binaryName string, args []string, currentVersion string, stdout, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return pkgupdater.ExecuteCLI(ctx, args, pkgupdater.CLIRunConfig{
		Parse: pkgupdater.CLIParseConfig{
			UsageHeader:                fmt.Sprintf("\nUsage:\n  %s upgrade [flags]\n\nFlags:\n", binaryName),
			CurrentVersion:             currentVersion,
			DefaultServiceName:         DefaultServiceName,
			DefaultHealthURL:           defaultPanelHealthURL(),
			DefaultHealthTLSServerName: defaultPanelHealthTLSServerName(),
			HealthURLHelp:              "Health check URL to poll after restart",
			CheckHelp:                  "Check for available updates without modifying the binary",
			DryRunHelp:                 "Download and verify signature + checksum without replacing the binary",
			NoRestartHelp:              "Replace binary without restarting the systemd service or running health checks",
			Stderr:                     stderr,
		},
		Subject:     binaryName,
		RestartHint: "Restart the service manually to activate.",
		Stdout:      stdout,
		Run: func(runCtx context.Context, opts Options) (*Result, string, error) {
			res, err := Run(runCtx, opts, "")
			if err != nil {
				return nil, "", err
			}
			binKey := PanelBinaryName(pkgupdater.FirstNonEmpty(opts.GOOS, runtime.GOOS))
			backup := res.BackupPaths[binKey]
			if backup == "" {
				backup = "none"
			}
			return res, "backup: " + backup, nil
		},
	})
}

func defaultPanelHealthURL() string {
	return defaultPanelHealthURLFrom(defaultPanelEnvFile)
}

func defaultPanelHealthTLSServerName() string {
	return defaultPanelHealthTLSServerNameFrom(defaultPanelEnvFile)
}

func defaultPanelHealthTLSServerNameFrom(envFile string) string {
	fileEnv := parseEnvFile(envFile)
	tlsCert := pkgupdater.FirstNonEmpty(
		os.Getenv("TLS_CERT"),
		os.Getenv("HTTPS_CERT"),
		fileEnv["TLS_CERT"],
		fileEnv["HTTPS_CERT"],
	)
	if tlsCert == "" {
		return ""
	}
	for _, key := range []string{"AELION_PUBLIC_URL", "PANEL_URL", "PUBLIC_URL", "API_URL", "BACKEND_URL"} {
		if host := extractTLSServerNameFromURL(pkgupdater.FirstNonEmpty(os.Getenv(key), fileEnv[key])); host != "" {
			return host
		}
	}
	return extractTLSServerNameFromCert(tlsCert)
}

func extractTLSServerNameFromURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	return validTLSDNSHost(u.Hostname())
}

func extractTLSServerNameFromCert(certPath string) string {
	data, err := os.ReadFile(strings.TrimSpace(certPath))
	if err != nil {
		return ""
	}
	for len(data) > 0 {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		for _, name := range cert.DNSNames {
			if host := validTLSDNSHost(name); host != "" {
				return host
			}
		}
		if host := validTLSDNSHost(cert.Subject.CommonName); host != "" {
			return host
		}
		return ""
	}
	return ""
}

func validTLSDNSHost(raw string) string {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if h == "" || h == "localhost" || strings.Contains(h, "*") || net.ParseIP(h) != nil {
		return ""
	}
	return h
}

func defaultPanelHealthURLFrom(envFile string) string {
	if v := strings.TrimSpace(os.Getenv("AELION_HEALTH_URL")); v != "" {
		return v
	}
	fileEnv := parseEnvFile(envFile)
	if v := strings.TrimSpace(fileEnv["AELION_HEALTH_URL"]); v != "" {
		return v
	}

	tlsCert := pkgupdater.FirstNonEmpty(
		os.Getenv("TLS_CERT"),
		os.Getenv("HTTPS_CERT"),
		fileEnv["TLS_CERT"],
		fileEnv["HTTPS_CERT"],
	)
	if tlsCert != "" {
		httpsPort := pkgupdater.FirstNonEmpty(os.Getenv("HTTPS_PORT"), fileEnv["HTTPS_PORT"], "443")
		if httpsPort != "" && httpsPort != "443" {
			return "https://127.0.0.1:" + httpsPort + "/api/health"
		}
		return "https://127.0.0.1/api/health"
	}

	port := pkgupdater.FirstNonEmpty(os.Getenv("PORT"), fileEnv["PORT"])
	if port != "" && port != "80" {
		return "http://127.0.0.1:" + port + "/api/health"
	}
	return "http://127.0.0.1/api/health"
}

func parseEnvFile(path string) map[string]string {
	out := make(map[string]string)
	if strings.TrimSpace(path) == "" {
		return out
	}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		val := strings.TrimSpace(v)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		out[key] = strings.TrimSpace(val)
	}
	return out
}
