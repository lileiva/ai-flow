package cli_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"testing"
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
