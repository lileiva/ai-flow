package distribution_test

import (
	"path"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const ciWorkflowFile = "../../../../.github/workflows/ai-setup.yml"

// The release workflow and the marketplace entry are read by the plugin's
// own tests, so a change to them is checked like a change to the plugin.
var ciPaths = []any{"plugins/ai-setup/**", ".github/workflows/ai-setup*.yml", ".claude-plugin/marketplace.json"}

func TestCIPathsFilter(t *testing.T) {
	w := readWorkflow(t, ciWorkflowFile)

	want := map[string]any{
		"pull_request": map[string]any{"paths": ciPaths},
		"push":         map[string]any{"branches": []any{"main"}, "paths": ciPaths},
	}
	if !reflect.DeepEqual(w.On, want) {
		t.Errorf("on = %v, want %v", w.On, want)
	}
}

// pathFilterMatches answers whether GitHub's paths filter pattern matches a
// changed file, for the two pattern shapes the workflow uses: `dir/**` and
// a single-segment `*` glob.
func pathFilterMatches(pattern, file string) bool {
	if dir, ok := strings.CutSuffix(pattern, "/**"); ok {
		return strings.HasPrefix(file, dir+"/")
	}
	matched, _ := path.Match(pattern, file)
	return matched
}

func ciRunsFor(t *testing.T, w workflow, file string) bool {
	t.Helper()
	on, _ := w.On.(map[string]any)
	pr, _ := on["pull_request"].(map[string]any)
	paths, _ := pr["paths"].([]any)
	for _, p := range paths {
		if pattern, _ := p.(string); pathFilterMatches(pattern, file) {
			return true
		}
	}
	return false
}

// A pull request that only touches ai-flow never starts the ai-setup CI.
func TestCISkipsChangesOutsideThePlugin(t *testing.T) {
	w := readWorkflow(t, ciWorkflowFile)

	for _, file := range []string{
		"plugins/ai-flow/.claude-plugin/plugin.json",
		"plugins/ai-flow/tests/run.sh",
		"plugins/ai-flow/skills/flow-new/SKILL.md",
		".github/workflows/ai-flow.yml",
		"CHANGELOG.md",
		"README.md",
		"plugins/ai-setup-extra/file",
	} {
		if ciRunsFor(t, w, file) {
			t.Errorf("a pull request changing only %s runs the ai-setup CI, want it skipped", file)
		}
	}
	for _, file := range []string{
		"plugins/ai-setup/go.mod",
		"plugins/ai-setup/internal/cli/cli.go",
		".github/workflows/ai-setup.yml",
		".github/workflows/ai-setup-release.yml",
	} {
		if !ciRunsFor(t, w, file) {
			t.Errorf("a pull request changing %s does not run the ai-setup CI, want it to", file)
		}
	}
}

// The full suite with its 100% coverage gate runs on Linux and macOS, so the
// golden report is compared byte for byte on both (determinism across OS).
func TestCIMatrixUbuntuMacosRunsCoverage(t *testing.T) {
	test := readWorkflow(t, ciWorkflowFile).Jobs["test"]

	if test.RunsOn != "${{ matrix.os }}" {
		t.Errorf("test runs-on = %q, want ${{ matrix.os }}", test.RunsOn)
	}
	if want := []string{"ubuntu-24.04", "macos-15"}; !reflect.DeepEqual(test.Strategy.Matrix.OS, want) {
		t.Errorf("test matrix os = %q, want %q", test.Strategy.Matrix.OS, want)
	}
	vet, coverage := runIndex(test, "go vet ./..."), runIndex(test, "sh tests/coverage.sh")
	if vet < 0 || coverage < vet {
		t.Errorf("test job: go vet at step %d and tests/coverage.sh at step %d, want vet followed by the coverage gate", vet, coverage)
	}
}

// govulncheck in its default text mode exits non-zero when the code reaches
// a known vulnerability (-format json would exit 0), and nothing in the
// workflow lets a failing step pass.
var govulncheckRun = regexp.MustCompile(`^go run golang\.org/x/vuln/cmd/govulncheck@v[0-9]+\.[0-9]+\.[0-9]+ \./\.\.\.\n?$`)

func TestCIGovulncheckPinned(t *testing.T) {
	vuln := readWorkflow(t, ciWorkflowFile).Jobs["vuln"]

	if i := firstStep(vuln.Steps, func(s actionStep) bool { return govulncheckRun.MatchString(s.Run) }); i < 0 {
		t.Errorf("vuln job runs no `go run golang.org/x/vuln/cmd/govulncheck@vX.Y.Z ./...` step")
	}
	src := readText(t, ciWorkflowFile)
	for _, ignore := range []string{"continue-on-error", "|| true"} {
		if strings.Contains(src, ignore) {
			t.Errorf("workflow contains %q, want every failing step to fail its job", ignore)
		}
	}
}

// Every change cross-builds the five release targets through the release
// script; the committed checksums are verified against the build when the
// change edits them, and the history is fetched so the edit can be seen.
func TestCIBuildAndConditionalVerify(t *testing.T) {
	build := readWorkflow(t, ciWorkflowFile).Jobs["build"]

	b, v := runIndex(build, releaseBuild), firstStep(build.Steps, withID("verify"))
	if b < 0 || v < b {
		t.Errorf("build job: %q at step %d and the verify step at %d, want the build followed by verify", releaseBuild, b, v)
	}
	checkout := firstStep(build.Steps, usesAction("actions/checkout"))
	if checkout < 0 || build.Steps[checkout].With["fetch-depth"] != "0" {
		t.Errorf("build checkout at step %d, want it with fetch-depth 0 to compare with the base commit", checkout)
	}
}

var (
	exactVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	sha256Hex    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// shellcheck comes from a release pinned by version and hash, not from
// whatever version the runner image ships, and it lints every shell script
// of the plugin, the ones embedded in YAML included.
func TestCIShellcheck(t *testing.T) {
	lint := readWorkflow(t, ciWorkflowFile).Jobs["lint-shell"]

	install := firstStep(lint.Steps, withID("shellcheck"))
	if install < 0 {
		t.Fatalf("lint-shell job has no step with id shellcheck installing it")
	}
	env := lint.Steps[install].Env
	if !exactVersion.MatchString(env["SHELLCHECK_VERSION"]) {
		t.Errorf("SHELLCHECK_VERSION = %q, want an exact vX.Y.Z", env["SHELLCHECK_VERSION"])
	}
	if !sha256Hex.MatchString(env["SHELLCHECK_SHA256"]) {
		t.Errorf("SHELLCHECK_SHA256 = %q, want the 64 hex sha256 of the release archive", env["SHELLCHECK_SHA256"])
	}
	if i := runIndex(lint, "sh tests/shellcheck.sh"); i < install {
		t.Errorf("tests/shellcheck.sh at step %d, want it after the install (%d)", i, install)
	}
}

// goJobs are the CI jobs that run the plugin's Go toolchain.
var goJobs = []string{"test", "build", "vuln"}

// Every action runs from a reviewed commit, and each job checks out the
// change it tests.
func TestCIAllUsesPinned(t *testing.T) {
	w := readWorkflow(t, ciWorkflowFile)

	for id, job := range w.Jobs {
		for _, s := range job.Steps {
			if s.Uses != "" && !pinnedUses.MatchString(s.Uses) {
				t.Errorf("job %q uses = %q, want owner/repo@<40 hex commit sha>", id, s.Uses)
			}
		}
		if firstStep(job.Steps, usesAction("actions/checkout")) != 0 {
			t.Errorf("job %q does not start with actions/checkout", id)
		}
	}
	for _, id := range goJobs {
		if firstStep(w.Jobs[id].Steps, usesAction("actions/setup-go")) < 0 {
			t.Errorf("job %q does not use actions/setup-go", id)
		}
	}
}

// Go jobs use the toolchain go.mod pins: setup-go installs it and
// GOTOOLCHAIN=local stops go from fetching another, so CI builds what the
// release build checks (release-build.sh refuses any other version).
func TestCIUsesPinnedToolchain(t *testing.T) {
	w := readWorkflow(t, ciWorkflowFile)

	for _, id := range goJobs {
		job := w.Jobs[id]
		if got := job.Env["GOTOOLCHAIN"]; got != "local" {
			t.Errorf("job %q env GOTOOLCHAIN = %q, want local", id, got)
		}
		setup := firstStep(job.Steps, usesAction("actions/setup-go"))
		if setup < 0 || job.Steps[setup].With["go-version-file"] != "plugins/ai-setup/go.mod" {
			t.Errorf("job %q setup-go at step %d, want it with go-version-file plugins/ai-setup/go.mod", id, setup)
		}
	}
}

// ai-flow has its own suite; this workflow never runs it, nor anything else
// under plugins/ai-flow.
func TestCINoAiFlowSuite(t *testing.T) {
	src := readText(t, ciWorkflowFile)

	for _, aiFlow := range []string{"plugins/ai-flow/", "--with-ai-flow"} {
		if strings.Contains(src, aiFlow) {
			t.Errorf("workflow contains %q, want nothing of ai-flow run", aiFlow)
		}
	}
}

func TestCIRunsTakeNoExpressions(t *testing.T) {
	assertRunsTakeNoExpressions(t, readWorkflow(t, ciWorkflowFile))
}

func TestCICheckoutKeepsNoCredentials(t *testing.T) {
	assertCheckoutKeepsNoCredentials(t, readWorkflow(t, ciWorkflowFile))
}

// CI only reads the repository: no job gets a write token.
func TestCIPermissionsReadOnly(t *testing.T) {
	w := readWorkflow(t, ciWorkflowFile)

	if want := map[string]string{"contents": "read"}; !reflect.DeepEqual(w.Permissions, want) {
		t.Errorf("workflow permissions = %v, want %v", w.Permissions, want)
	}
	if len(w.Jobs) == 0 {
		t.Errorf("workflow has no jobs")
	}
	for id, job := range w.Jobs {
		if job.Permissions != nil {
			t.Errorf("job %q permissions = %v, want the workflow's read-only token", id, job.Permissions)
		}
	}
}
