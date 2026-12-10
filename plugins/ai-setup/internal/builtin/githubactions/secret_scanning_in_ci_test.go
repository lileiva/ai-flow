package githubactions_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/githubactions"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const secretScanningRecipe = "github-actions/secret-scanning"

func scanSecrets(t *testing.T, workflows map[string]string) model.Result {
	t.Helper()
	return githubactions.SecretScanningInCI(repo(workflows), model.Options{})
}

func TestSecretScanning_FailNoScanner(t *testing.T) {
	got := scanSecrets(t, map[string]string{".github/workflows/ci.yml": ciWorkflow})

	assertFail(t, got)
	if got.Score == nil || *got.Score != 0 {
		t.Errorf("score = %v, want 0", got.Score)
	}
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
	if got.Recipe != secretScanningRecipe {
		t.Errorf("recipe = %q, want %q", got.Recipe, secretScanningRecipe)
	}
}

const gitleaksActionOnPullRequest = `name: Secrets

on: [pull_request]

jobs:
  scan:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - uses: gitleaks/gitleaks-action@v2
`

func TestSecretScanning_PassGitleaksAction(t *testing.T) {
	got := scanSecrets(t, map[string]string{
		".github/workflows/ci.yml":      ciWorkflow,
		".github/workflows/secrets.yml": gitleaksActionOnPullRequest,
	})

	assertPass(t, got)
	if got.Summary != "" || got.Recipe != "" || len(got.Evidence) != 0 {
		t.Errorf("pass = %+v, want no summary, recipe or evidence", got)
	}
}

func scannerStep(on, step string) string {
	return `name: Secrets

on: ` + on + `

jobs:
  scan:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      ` + step + `
`
}

func TestSecretScanning_PassAcceptedScannerActions(t *testing.T) {
	for _, uses := range []string{
		"trufflesecurity/trufflehog@v3.82.0",
		"zricethezav/gitleaks-action@v1",
		"Gitleaks/Gitleaks-Action@v2",
	} {
		t.Run(uses, func(t *testing.T) {
			got := scanSecrets(t, map[string]string{".github/workflows/secrets.yml": scannerStep("[push]", "- uses: "+uses)})

			assertPass(t, got)
		})
	}
}

func TestSecretScanning_PassGGShieldAction(t *testing.T) {
	got := scanSecrets(t, map[string]string{".github/workflows/secrets.yml": scannerStep("[pull_request]", "- uses: GitGuardian/ggshield-action@v1")})

	assertPass(t, got)
}

func TestSecretScanning_PassRunTrufflehog(t *testing.T) {
	got := scanSecrets(t, map[string]string{".github/workflows/secrets.yml": scannerStep("[push]", "- run: trufflehog git file://. --fail")})

	assertPass(t, got)
}

func TestSecretScanning_PassRunScannerCommands(t *testing.T) {
	for name, run := range map[string]string{
		"gitleaks binary path":  `- run: ./gitleaks git --redact --exit-code 1`,
		"quoted binary path":    `- run: '"$RUNNER_TEMP/gitleaks" git --redact'`,
		"ggshield":              `- run: ggshield secret scan ci`,
		"detect-secrets":        `- run: detect-secrets scan --baseline .secrets.baseline`,
		"after other commands":  "- run: |\n          tar -xzf gitleaks.tar.gz gitleaks\n          ./gitleaks git --redact",
		"after a chained setup": `- run: cd src && gitleaks dir .`,
		"behind sudo":           `- run: sudo gitleaks git`,
	} {
		t.Run(name, func(t *testing.T) {
			assertPass(t, scanSecrets(t, map[string]string{".github/workflows/secrets.yml": scannerStep("[push]", run)}))
		})
	}
}

func TestSecretScanning_FailEchoOnly(t *testing.T) {
	for name, run := range map[string]string{
		"echo":          `- run: echo gitleaks`,
		"printf":        `- run: printf 'run trufflehog later\n'`,
		"download only": `- run: curl -sSL -o gitleaks.tar.gz https://example.com/gitleaks.tar.gz`,
	} {
		t.Run(name, func(t *testing.T) {
			assertFail(t, scanSecrets(t, map[string]string{".github/workflows/secrets.yml": scannerStep("[push]", run)}))
		})
	}
}

func TestSecretScanning_FailScannerOnlyOnSchedule(t *testing.T) {
	for _, on := range []string{
		"\n  schedule:\n    - cron: '0 3 * * *'",
		"[workflow_dispatch]",
		"[pull_request_target]",
	} {
		t.Run(on, func(t *testing.T) {
			got := scanSecrets(t, map[string]string{".github/workflows/secrets.yml": scannerStep(on, "- uses: gitleaks/gitleaks-action@v2")})

			assertFail(t, got)
		})
	}
}

func assertAdvisory(t *testing.T, got model.Result, path string, line int) {
	t.Helper()
	assertWarn(t, got, 0.5)
	if got.Recipe != secretScanningRecipe {
		t.Errorf("recipe = %q, want %q", got.Recipe, secretScanningRecipe)
	}
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	if ev := got.Evidence[0]; ev.Path != path || ev.Line != line || !strings.Contains(ev.Message, "advisory") {
		t.Errorf("evidence[0] = %+v, want %s:%d with an advisory message", ev, path, line)
	}
}

func TestSecretScanning_WarnStepContinueOnError(t *testing.T) {
	step := "- uses: gitleaks/gitleaks-action@v2\n        continue-on-error: true"

	got := scanSecrets(t, map[string]string{".github/workflows/secrets.yml": scannerStep("[pull_request]", step)})

	assertAdvisory(t, got, ".github/workflows/secrets.yml", 6)
}

const advisoryScanJob = `name: Secrets

on: [pull_request, push]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - run: npm test
  scan:
    runs-on: ubuntu-latest
    continue-on-error: true
    steps:
      - uses: actions/checkout@v4
      - run: ./gitleaks git --redact --exit-code 1
`

func TestSecretScanning_WarnJobContinueOnError(t *testing.T) {
	got := scanSecrets(t, map[string]string{".github/workflows/secrets.yml": advisoryScanJob})

	assertAdvisory(t, got, ".github/workflows/secrets.yml", 10)
}

func TestSecretScanning_WarnOrTrue(t *testing.T) {
	for name, run := range map[string]string{
		"or true":        `- run: gitleaks git --redact || true`,
		"or exit 0":      `- run: trufflehog git file://. --fail || exit 0`,
		"continued line": "- run: |\n          gitleaks git \\\n            --redact || true",
		"extra spaces":   `- run: ggshield secret scan ci ||   true  `,
	} {
		t.Run(name, func(t *testing.T) {
			got := scanSecrets(t, map[string]string{".github/workflows/secrets.yml": scannerStep("[push]", run)})

			assertAdvisory(t, got, ".github/workflows/secrets.yml", 6)
		})
	}
}

func TestSecretScanning_PassBlockingScannerBeatsAdvisory(t *testing.T) {
	got := scanSecrets(t, map[string]string{
		".github/workflows/advisory.yml": advisoryScanJob,
		".github/workflows/secrets.yml":  scannerStep("[push]", "- uses: gitleaks/gitleaks-action@v2\n        continue-on-error: false"),
	})

	assertPass(t, got)
	if len(got.Evidence) != 0 {
		t.Errorf("evidence = %v, want none", got.Evidence)
	}
}

func TestSecretScanning_ContinueOnErrorExpressionIsAdvisory(t *testing.T) {
	step := "- uses: gitleaks/gitleaks-action@v2\n        continue-on-error: ${{ github.event_name == 'push' }}"

	got := scanSecrets(t, map[string]string{".github/workflows/secrets.yml": scannerStep("[push]", step)})

	assertAdvisory(t, got, ".github/workflows/secrets.yml", 6)
}

func TestSecretScanning_EvidenceForEachAdvisoryScanner(t *testing.T) {
	got := scanSecrets(t, map[string]string{
		".github/workflows/b.yml": advisoryScanJob,
		".github/workflows/a.yml": scannerStep("[push]", "- run: gitleaks git || true"),
	})

	assertWarn(t, got, 0.5)
	var paths []string
	for _, ev := range got.Evidence {
		paths = append(paths, ev.Path)
	}
	if want := []string{".github/workflows/a.yml", ".github/workflows/b.yml"}; !slices.Equal(paths, want) {
		t.Errorf("evidence paths = %v, want %v", paths, want)
	}
}

func TestSecretScanning_ErrorOnUnparseableWorkflow(t *testing.T) {
	got := scanSecrets(t, map[string]string{".github/workflows/broken.yml": "on: [push\n"})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, ".github/workflows/broken.yml") {
		t.Errorf("summary = %q, want it to name the workflow", got.Summary)
	}
}
