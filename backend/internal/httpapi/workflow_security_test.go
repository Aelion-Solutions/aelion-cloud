package httpapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type workflowDoc struct {
	Jobs map[string]struct {
		If    string `yaml:"if"`
		Steps []struct {
			Name string `yaml:"name"`
			Run  string `yaml:"run"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func TestWorkflowExpressionInjectionGuard(t *testing.T) {
	workflowsDir := filepath.Join("..", "..", "..", ".github", "workflows")
	targets := []string{
		"release.yml",
		"docker.yml",
		"release-binaries.yml",
		"commit-lint.yml",
	}

	for _, name := range targets {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(workflowsDir, name))
			if err != nil {
				t.Fatalf("read workflow %s: %v", name, err)
			}
			var doc workflowDoc
			if err := yaml.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("parse workflow %s: %v", name, err)
			}
			if len(doc.Jobs) == 0 {
				t.Fatalf("expected jobs in %s", name)
			}
			for jobName, job := range doc.Jobs {
				for _, step := range job.Steps {
					if strings.Contains(step.Run, "${{") {
						t.Errorf("%s job %q step %q interpolates GitHub Actions expression directly inside run: script", name, jobName, step.Name)
					}
				}
			}
			if name == "release.yml" {
				job, ok := doc.Jobs["release-please"]
				if !ok {
					t.Fatalf("release.yml missing release-please job")
				}
				if !strings.Contains(job.If, "github.event.workflow_run.event == 'push'") {
					t.Errorf("release.yml release-please job must require workflow_run.event == 'push'")
				}
				if !strings.Contains(job.If, "github.event.workflow_run.head_repository.full_name == github.repository") {
					t.Errorf("release.yml release-please job must require head_repository.full_name == github.repository")
				}
				if !strings.Contains(string(raw), `^(devel|master|main|release/[0-9A-Za-z._-]+|release-please/[0-9A-Za-z._-]+)$`) {
					t.Errorf("release.yml must validate TARGET_BRANCH against strict allowlist regex")
				}
			}
		})
	}

	t.Run("daemon version.go carries release-please marker", func(t *testing.T) {
		versionFile := filepath.Join("..", "..", "..", "daemon", "internal", "version", "version.go")
		raw, err := os.ReadFile(versionFile)
		if err != nil {
			t.Fatalf("read daemon version.go: %v", err)
		}
		if !strings.Contains(string(raw), "x-release-please-version") {
			t.Fatalf("daemon/internal/version/version.go missing x-release-please-version marker")
		}
	})
}
