package runner

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/testbin"
)

const (
	qaDeployCheck   = "github-actions/qa-deploy-gated-on-ci"
	failFixtureRepo = "../../packs/github-actions/checks/qa-deploy-gated-on-ci/fixtures/fail/push-reusable-no-gate"
)

var bin string

func TestMain(m *testing.M) {
	path, err := testbin.Path()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin = path
	os.Exit(m.Run())
}

func copyFixture(t *testing.T, dir string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(dir)); err != nil {
		t.Fatalf("copying fixture %s: %v", dir, err)
	}
	return repo
}

func builtinSpec(repo string) Spec {
	return Spec{
		CheckID: qaDeployCheck,
		Argv:    []string{"ai-setup", "builtin", qaDeployCheck},
		Repo:    repo,
		Self:    bin,
		Offline: true,
	}
}

func TestRunOneExecutesSelf(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)

	stdout, err := execute(context.Background(), builtinSpec(repo))

	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(stdout) == 0 {
		t.Errorf("stdout empty, want output")
	}
}
