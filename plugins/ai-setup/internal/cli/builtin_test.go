package cli_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
)

const (
	qaDeployCheck   = "github-actions/qa-deploy-gated-on-ci"
	failFixtureRepo = "../../packs/github-actions/checks/qa-deploy-gated-on-ci/fixtures/fail/push-reusable-no-gate"
)

func copyFixture(t *testing.T, dir string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(dir)); err != nil {
		t.Fatalf("copying fixture %s: %v", dir, err)
	}
	return repo
}

// runIn runs the binary with cwd dir and extra environment entries.
func runIn(t *testing.T, dir string, env []string, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running %s: %v", bin, err)
	}
	return result{exit: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

func TestBuiltinPrintsJSON(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)

	got := runIn(t, repo, nil, "builtin", qaDeployCheck)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(got.stdout), &doc); err != nil {
		t.Errorf("stdout = %q, want a JSON object: %v", got.stdout, err)
	}
}

func TestBuiltinOutputValidatesCheckResult(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)
	emptyCwd := t.TempDir()

	got := runIn(t, emptyCwd, []string{"AI_SETUP_REPO=" + repo}, "builtin", qaDeployCheck)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	if err := contracts.Validate(contracts.CheckResultV1, []byte(got.stdout)); err != nil {
		t.Fatalf("stdout does not validate against check-result.v1: %v\n%s", err, got.stdout)
	}
	var doc struct {
		Status   string `json:"status"`
		Evidence []struct {
			Path string `json:"path"`
		} `json:"evidence"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &doc); err != nil {
		t.Fatalf("decoding stdout: %v", err)
	}
	if doc.Status != "fail" {
		t.Errorf("status = %q, want %q (AI_SETUP_REPO must win over cwd)", doc.Status, "fail")
	}
	if strings.Contains(got.stdout, repo) {
		t.Errorf("stdout = %s, want no absolute repo path", got.stdout)
	}
}

func TestBuiltinSkipValidatesCheckResult(t *testing.T) {
	got := runIn(t, t.TempDir(), []string{"AI_SETUP_REPO="}, "builtin", qaDeployCheck)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	if err := contracts.Validate(contracts.CheckResultV1, []byte(got.stdout)); err != nil {
		t.Fatalf("stdout does not validate against check-result.v1: %v\n%s", err, got.stdout)
	}
	if !strings.Contains(got.stdout, `"status":"skip"`) {
		t.Errorf("stdout = %s, want status skip for an empty cwd", got.stdout)
	}
}

func TestBuiltinUnknownIDExits2(t *testing.T) {
	got := runIn(t, t.TempDir(), nil, "builtin", "nope/x")

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if strings.Contains(got.stdout, "{") {
		t.Errorf("stdout = %q, want no check-result JSON", got.stdout)
	}
	if !strings.Contains(got.stderr, `unknown builtin check "nope/x"`) || strings.Contains(got.stderr, "panic") {
		t.Errorf("stderr = %q, want it to name the unknown check without a panic", got.stderr)
	}
}

func TestBuiltinWithoutIDExits2WithUsage(t *testing.T) {
	got := runIn(t, t.TempDir(), nil, "builtin")

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if !strings.Contains(got.stderr, "usage: ai-setup builtin <check-id>") || strings.Contains(got.stderr, "panic") {
		t.Errorf("stderr = %q, want builtin usage without a panic", got.stderr)
	}
}

// unclassifiedDeploy is a deploy on any push whose name says neither QA nor
// production, so qa-deploy-gated-on-ci skips it unless an option lists it.
const unclassifiedDeploy = `name: Ship
on: push
jobs:
  ship:
    runs-on: ubuntu-latest
    steps:
      - run: kubectl apply -f k8s/
`

// shipAsQADeploy is the merged options object that makes ship.yml a QA deploy.
const shipAsQADeploy = `{"qaDeployWorkflows": [".github/workflows/ship.yml"]}`

func repoWithUnclassifiedDeploy(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	writeRepoFile(t, repo, ".github/workflows/ship.yml", unclassifiedDeploy)
	return repo
}

func TestBuiltinReadsOptionsFromEnv(t *testing.T) {
	repo := repoWithUnclassifiedDeploy(t)

	without := runIn(t, repo, []string{"AI_SETUP_OPTIONS={}"}, "builtin", qaDeployCheck)
	with := runIn(t, repo, []string{"AI_SETUP_OPTIONS=" + shipAsQADeploy}, "builtin", qaDeployCheck)

	if !strings.Contains(without.stdout, `"status":"skip"`) {
		t.Errorf("without options stdout = %s, want status skip", without.stdout)
	}
	if !strings.Contains(with.stdout, `"status":"fail"`) {
		t.Errorf("with options stdout = %s, want status fail\nstderr: %s", with.stdout, with.stderr)
	}
}

func TestBuiltinInvalidOptionsExits2(t *testing.T) {
	got := runIn(t, repoWithUnclassifiedDeploy(t), []string{"AI_SETUP_OPTIONS=[1]"}, "builtin", qaDeployCheck)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want no check-result JSON", got.stdout)
	}
	if !strings.Contains(got.stderr, "AI_SETUP_OPTIONS") || strings.Contains(got.stderr, "panic") {
		t.Errorf("stderr = %q, want it to name AI_SETUP_OPTIONS without a panic", got.stderr)
	}
}
