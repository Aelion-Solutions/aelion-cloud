package startup

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/version"
)

type CheckResult struct {
	Name    string
	Status  string
	Message string
	Details string
}

type SelfCheckOutcome struct {
	Passed          bool
	Results         []CheckResult
	CriticalFailure bool
}

const (
	colorReset  = "\x1b[0m"
	colorBright = "\x1b[1m"
	colorDim    = "\x1b[2m"
	colorGreen  = "\x1b[32m"
	colorYellow = "\x1b[33m"
	colorRed    = "\x1b[31m"
	colorCyan   = "\x1b[36m"
)

func IsTTY() bool {
	stat, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (stat.Mode() & os.ModeCharDevice) != 0
}

func DisplayBanner() {
	versionStr := version.Version
	if version.VersionLabel != "" {
		versionStr = version.Version + "-" + version.VersionLabel
	}
	fmt.Println()
	fmt.Printf("%s%s%s\n", colorCyan, colorBright, "    ╔══════════════════════════════════════╗")
	fmt.Printf("    ║        AELION CLOUD DAEMON           ║%s\n", colorReset)
	fmt.Printf("%s%s    ╚══════════════════════════════════════╝%s\n", colorCyan, colorBright, colorReset)
	fmt.Printf("%s                      Version %s%s\n\n", colorDim, versionStr, colorReset)
}

func DisplayCompactBanner() {
	versionStr := version.Version
	if version.VersionLabel != "" {
		versionStr = version.Version + "-" + version.VersionLabel
	}
	fmt.Printf("\n%s Daemon v%s\n\n", version.ProductNameShort, versionStr)
}

func DisplaySeparator() {
	fmt.Printf("%s%s%s\n", colorDim, "────────────────────────────────────────────────────────────", colorReset)
}

func DisplayConnectionInfo(nodeName, nodeID, backendURL string) {
	fmt.Printf("%sConnection Details%s\n", colorBright, colorReset)
	fmt.Printf("  Node Name:   %s%s%s\n", colorCyan, nodeName, colorReset)
	fmt.Printf("  Node ID:     %s%s%s\n", colorDim, nodeID, colorReset)
	fmt.Printf("  Backend:     %s\n\n", backendURL)
}

func DisplayStartupComplete() {
	fmt.Printf("%s%sDaemon started successfully!%s\n", colorGreen, colorBright, colorReset)
	fmt.Printf("%sPress Ctrl+C to stop%s\n\n", colorDim, colorReset)
}

func RunSelfChecks(dataDir string) (SelfCheckOutcome, error) {
	var results []CheckResult
	critical := false

	fmt.Printf("%sRunning self-checks...%s\n\n", colorBright, colorReset)

	// Go version
	goVer := runtime.Version()
	results = append(results, CheckResult{Name: "Go Version", Status: "pass", Message: goVer})

	// Data directory
	if err := os.MkdirAll(dataDir, fsperm.Dir); err != nil {
		results = append(results, CheckResult{Name: "Data Directory", Status: "fail", Message: err.Error()})
		critical = true
	} else {
		fsperm.ChmodDir(dataDir)
		results = append(results, CheckResult{Name: "Data Directory", Status: "pass", Message: dataDir})
	}

	// Credentials
	credPath := auth.CredentialsPath(dataDir)
	data, err := os.ReadFile(credPath)
	if err != nil {
		results = append(results, CheckResult{
			Name: "Registration", Status: "fail", Message: "Not registered",
			Details: "Run: aelion-daemon register --token <TOKEN> --panel-url <URL>",
		})
		critical = true
	} else {
		var creds map[string]any
		if json.Unmarshal(data, &creds) != nil || creds["nodeId"] == nil {
			results = append(results, CheckResult{Name: "Registration", Status: "fail", Message: "Credentials incomplete"})
			critical = true
		} else {
			name, _ := creds["nodeName"].(string)
			if name == "" {
				name, _ = creds["nodeId"].(string)
			}
			results = append(results, CheckResult{Name: "Registration", Status: "pass", Message: "Registered as " + name})
		}
	}

	for _, dir := range []struct{ name, path string }{
		{"Servers Directory", config.C.Paths.Servers},
		{"Templates Directory", config.C.Paths.Templates},
	} {
		if err := os.MkdirAll(dir.path, fsperm.Dir); err != nil {
			results = append(results, CheckResult{Name: dir.name, Status: "warn", Message: err.Error()})
		} else {
			fsperm.ChmodDir(dir.path)
			results = append(results, CheckResult{Name: dir.name, Status: "pass", Message: dir.path})
		}
	}

	results = append(results, CheckResult{
		Name: "Platform", Status: "pass", Message: fmt.Sprintf("%s %s", runtime.GOOS, runtime.GOARCH),
	})

	for _, r := range results {
		displayCheck(r)
	}
	fmt.Println()
	if critical {
		fmt.Printf("%s%sSelf-check failed%s\n\n", colorRed, colorBright, colorReset)
	} else {
		fmt.Printf("%sAll checks passed%s\n\n", colorGreen, colorReset)
	}

	return SelfCheckOutcome{Passed: !critical, Results: results, CriticalFailure: critical}, nil
}

func displayCheck(r CheckResult) {
	icon := colorGreen + "✓" + colorReset
	nameColor := colorReset
	switch r.Status {
	case "warn":
		icon = colorYellow + "⚠" + colorReset
		nameColor = colorYellow
	case "fail":
		icon = colorRed + "✗" + colorReset
		nameColor = colorRed
	}
	fmt.Printf("  %s %s%s%s: %s\n", icon, nameColor, r.Name, colorReset, r.Message)
	if r.Details != "" && r.Status != "pass" {
		fmt.Printf("      %s%s%s\n", colorDim, r.Details, colorReset)
	}
}
