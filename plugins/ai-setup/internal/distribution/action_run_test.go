package distribution_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/testbin"
)

// actionRun plays the part of a GitHub runner for the composite action's
// run steps: the action directory holds the launcher and the test release,
// and each step runs the way GitHub runs `shell: bash`.
type actionRun struct {
	tree      launcherTree
	workspace string
	temp      string
	// contexts answers the ${{ }} expressions in a step's env.
	contexts map[string]string
	// env is added after the runner's own variables, e.g. AI_SETUP_BIN.
	env []string
}

func newActionRun(t *testing.T) actionRun {
	t.Helper()
	tree := newLauncherTree(t)
	withRelease(t, tree)
	temp := t.TempDir()
	return actionRun{
		tree:      tree,
		workspace: t.TempDir(),
		temp:      temp,
		contexts: map[string]string{
			"runner.tool_cache":        filepath.Join(temp, "tool-cache"),
			"inputs.working-directory": ".",
			"inputs.baseline":          "",
		},
	}
}

func (r actionRun) outputFile() string  { return filepath.Join(r.temp, "github-output") }
func (r actionRun) summaryFile() string { return filepath.Join(r.temp, "step-summary.md") }

var expression = regexp.MustCompile(`\$\{\{\s*(.*?)\s*\}\}`)

// resolveEnv resolves a step's env the way GitHub does before the shell
// starts, answering each ${{ }} expression from contexts.
func resolveEnv(t *testing.T, stepEnv, contexts map[string]string) []string {
	t.Helper()
	var env []string
	for name, value := range stepEnv {
		resolved := expression.ReplaceAllStringFunc(value, func(expr string) string {
			key := expression.FindStringSubmatch(expr)[1]
			answer, ok := contexts[key]
			if !ok {
				t.Fatalf("env %s: no context value for %q", name, key)
			}
			return answer
		})
		env = append(env, name+"="+resolved)
	}
	return env
}

// runBash runs a step's script from dir the way GitHub runs `shell: bash`.
func runBash(t *testing.T, s actionStep, dir string, env []string) scriptRun {
	t.Helper()
	script := filepath.Join(t.TempDir(), "step.sh")
	if err := os.WriteFile(script, []byte(s.Run), 0o644); err != nil {
		t.Fatalf("writing step script: %v", err)
	}
	cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", script)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running step %q: %v", s.ID, err)
	}
	return scriptRun{exit: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

func (r actionRun) step(t *testing.T, s actionStep) result {
	t.Helper()
	got := runBash(t, s, r.workspace, append([]string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + r.workspace,
		"GITHUB_ACTION_PATH=" + r.tree.dir,
		"GITHUB_OUTPUT=" + r.outputFile(),
		"GITHUB_STEP_SUMMARY=" + r.summaryFile(),
		"RUNNER_TEMP=" + r.temp,
	}, append(resolveEnv(t, s.Env, r.contexts), r.env...)...))
	return result{exit: got.exit, stderr: got.stderr}
}

// outputs reads the name=value lines the steps wrote to $GITHUB_OUTPUT.
func (r actionRun) outputs(t *testing.T) map[string]string {
	t.Helper()
	outputs := map[string]string{}
	src, err := os.ReadFile(r.outputFile())
	if errors.Is(err, os.ErrNotExist) {
		return outputs
	}
	if err != nil {
		t.Fatalf("reading $GITHUB_OUTPUT: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSuffix(string(src), "\n"), "\n") {
		name, value, _ := strings.Cut(line, "=")
		outputs[name] = value
	}
	return outputs
}

func stepWithID(t *testing.T, a action, id string) actionStep {
	t.Helper()
	i := stepIndex(a, withID(id))
	if i < 0 {
		t.Fatalf("no step with id %q", id)
	}
	return a.Runs.Steps[i]
}

func TestActionVersionStepReadsCommittedChecksums(t *testing.T) {
	r := newActionRun(t)

	got := r.step(t, stepWithID(t, readAction(t), "version"))

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	if version := r.outputs(t)["version"]; version != testVersion {
		t.Errorf("version output = %q, want %q", version, testVersion)
	}
}

func summaryStep(t *testing.T, a action) actionStep {
	t.Helper()
	i := stepIndex(a, func(s actionStep) bool {
		return strings.Contains(s.If, "always()") && strings.Contains(s.Run, "$GITHUB_STEP_SUMMARY")
	})
	if i < 0 || i < stepIndex(a, withID("audit")) {
		t.Fatalf("summary step at %d, want an `if: always()` step writing $GITHUB_STEP_SUMMARY after the audit step", i)
	}
	return a.Runs.Steps[i]
}

func readSummary(t *testing.T, r actionRun) string {
	t.Helper()
	src, err := os.ReadFile(r.summaryFile())
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatalf("reading $GITHUB_STEP_SUMMARY: %v", err)
	}
	return string(src)
}

func TestActionSummaryAlways(t *testing.T) {
	step := summaryStep(t, readAction(t))

	t.Run("report written", func(t *testing.T) {
		r := newActionRun(t)
		const report = "# ai-setup report\n\n**Total offline: 7.2/10** (coverage 8/8 layers)\n"
		if err := os.WriteFile(filepath.Join(r.temp, "ai-setup.md"), []byte(report), 0o644); err != nil {
			t.Fatal(err)
		}

		got := r.step(t, step)

		if got.exit != 0 {
			t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
		}
		if summary := readSummary(t, r); summary != report {
			t.Errorf("summary = %q, want the report %q", summary, report)
		}
	})
	t.Run("audit failed before writing", func(t *testing.T) {
		r := newActionRun(t)

		got := r.step(t, step)

		if got.exit != 0 {
			t.Errorf("exit = %d, want 0 so the audit step's failure is the one reported (stderr %q)", got.exit, got.stderr)
		}
		if summary := readSummary(t, r); summary != "" {
			t.Errorf("summary = %q, want nothing", summary)
		}
	})
}

var testBinary = sync.OnceValues(testbin.Path)

// withBinary makes the launcher run the ai-setup binary under test, so the
// steps work offline.
func (r actionRun) withBinary(t *testing.T) actionRun {
	t.Helper()
	bin, err := testBinary()
	if err != nil {
		t.Fatalf("building ai-setup: %v", err)
	}
	r.env = append(r.env, "AI_SETUP_BIN="+bin)
	return r
}

// instructedWorkspace gives the workspace a CLAUDE.md, so only the
// agent-context layer is covered and it scores 1.
func instructedWorkspace(t *testing.T, r actionRun) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.workspace, "CLAUDE.md"), []byte("# Instructions\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestActionAuditStepWritesReportsAndOutputs(t *testing.T) {
	r := newActionRun(t).withBinary(t)
	instructedWorkspace(t, r)

	got := r.step(t, stepWithID(t, readAction(t), "audit"))

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	for _, name := range []string{"ai-setup.json", "ai-setup.md"} {
		if _, err := os.Stat(filepath.Join(r.temp, name)); err != nil {
			t.Errorf("report %s in $RUNNER_TEMP: %v", name, err)
		}
	}
	outputs := r.outputs(t)
	if outputs["total"] != "10.00" {
		t.Errorf("total output = %q, want %q", outputs["total"], "10.00")
	}
	if outputs["coverage"] != "1/8" {
		t.Errorf("coverage output = %q, want %q", outputs["coverage"], "1/8")
	}
}

// withDownload makes the launcher download payload from a stub curl, as it
// would from the release on a runner.
func (r actionRun) withDownload(t *testing.T, payload string) (actionRun, string) {
	t.Helper()
	env, curlLog := downloadEnv(t, r.tree, payload)
	r.env = append(r.env, env...)
	return r, curlLog
}

func (r actionRun) ranInWorkspace() bool {
	_, err := os.Stat(filepath.Join(r.workspace, "ran.marker"))
	return err == nil
}

func TestActionAuditStepCachesBinaryInToolCache(t *testing.T) {
	r, curlLog := newActionRun(t).withDownload(t, fakeRelease)

	got := r.step(t, stepWithID(t, readAction(t), "audit"))

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	cached := cachedBinary(filepath.Join(r.contexts["runner.tool_cache"], "ai-setup"))
	if sum := sha256Of(t, cached); sum != sha256Of(t, fakeRelease) {
		t.Errorf("binary cached for actions/cache at %s has sha256 %s, want the release's", cached, sum)
	}
	if calls := curlCalls(t, curlLog); len(calls) != 1 {
		t.Errorf("curl calls = %q, want one download for the audit and cache hits after it", calls)
	}
}

func TestActionAuditStepFailsOnChecksumMismatch(t *testing.T) {
	r := newActionRun(t)
	r, _ = r.withDownload(t, tamperedRelease(t, r.tree))

	got := r.step(t, stepWithID(t, readAction(t), "audit"))

	if got.exit == 0 {
		t.Errorf("exit = 0, want the step to fail")
	}
	if !strings.Contains(got.stderr, "checksum mismatch") {
		t.Errorf("stderr = %q, want a checksum mismatch", got.stderr)
	}
	if r.ranInWorkspace() {
		t.Errorf("the unverified binary ran")
	}
	if outputs := r.outputs(t); len(outputs) != 0 {
		t.Errorf("outputs = %v, want none from a failed audit", outputs)
	}
}

// baselineNow records the workspace's current offline score at path (empty:
// the default .ai-setup/baseline.json).
func baselineNow(t *testing.T, r actionRun, path string) {
	t.Helper()
	bin, err := testBinary()
	if err != nil {
		t.Fatalf("building ai-setup: %v", err)
	}
	args := []string{"baseline", "--update", r.workspace}
	if path != "" {
		args = append(args, "--baseline", path)
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = r.workspace
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("baseline --update: %v\n%s", err, out)
	}
}

// auditThenRatchet runs the audit, summary and ratchet steps in order.
func auditThenRatchet(t *testing.T, r actionRun) result {
	t.Helper()
	a := readAction(t)
	if got := r.step(t, stepWithID(t, a, "audit")); got.exit != 0 {
		t.Fatalf("audit step exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	if got := r.step(t, summaryStep(t, a)); got.exit != 0 {
		t.Fatalf("summary step exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	return r.step(t, stepWithID(t, a, "ratchet"))
}

func TestActionRatchetPassesOnEqualBaseline(t *testing.T) {
	r := newActionRun(t).withBinary(t)
	instructedWorkspace(t, r)
	baselineNow(t, r, "")

	got := auditThenRatchet(t, r)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	if regression := r.outputs(t)["regression"]; regression != "false" {
		t.Errorf("regression output = %q, want false", regression)
	}
	summary := readSummary(t, r)
	for _, want := range []string{"# ai-setup report", "# ai-setup ratchet", "No check went down since the baseline."} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary = %q, want it to contain %q", summary, want)
		}
	}
}

func TestActionRatchetFailsOnRegression(t *testing.T) {
	r := newActionRun(t).withBinary(t)
	instructedWorkspace(t, r)
	baselineNow(t, r, "")
	if err := os.Remove(filepath.Join(r.workspace, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}

	got := auditThenRatchet(t, r)

	if got.exit != 1 {
		t.Errorf("exit = %d, want 1 so the job fails (stderr %q)", got.exit, got.stderr)
	}
	if regression := r.outputs(t)["regression"]; regression != "true" {
		t.Errorf("regression output = %q, want true", regression)
	}
	summary := readSummary(t, r)
	for _, want := range []string{"## Regressions", "| `core/agent-instructions-present` | 1.00 | 0.00 |"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary = %q, want it to contain %q", summary, want)
		}
	}
}

func TestActionRatchetUsesBaselineInput(t *testing.T) {
	r := newActionRun(t).withBinary(t)
	instructedWorkspace(t, r)
	baselineNow(t, r, "scores/baseline.json")
	r.contexts["inputs.baseline"] = "scores/baseline.json"

	got := auditThenRatchet(t, r)

	if got.exit != 0 {
		t.Errorf("exit = %d, want 0 against the baseline input (stderr %q)", got.exit, got.stderr)
	}
}

func TestActionRatchetWithoutBaselineFailsWithoutVerdict(t *testing.T) {
	r := newActionRun(t).withBinary(t)
	instructedWorkspace(t, r)

	got := auditThenRatchet(t, r)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2 (stderr %q)", got.exit, got.stderr)
	}
	if !strings.Contains(got.stderr, "baseline --update") {
		t.Errorf("stderr = %q, want the hint to run baseline --update", got.stderr)
	}
	if regression, set := r.outputs(t)["regression"]; set {
		t.Errorf("regression output = %q, want it unset when the ratchet could not compare", regression)
	}
}
