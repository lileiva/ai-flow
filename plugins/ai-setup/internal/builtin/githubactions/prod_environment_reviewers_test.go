package githubactions_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/githubactions"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// ghStubDir holds the gh stand-in that answers from .gh-stub.json in the
// current directory and logs every call to .gh-calls.log there.
const ghStubDir = "../../conformance/testdata/bin"

func ghAnswer(args string, exit int, stderr, stdout string) string {
	return fmt.Sprintf(`  %q: {"exit": %d, "stderr": %q, "stdout": %s}`, args, exit, stderr, stdout)
}

func ghStub(answers ...string) string {
	return "{\n" + strings.Join(answers, ",\n") + "\n}\n"
}

var (
	authOK   = ghAnswer("auth status", 0, "", "{}")
	repoView = ghAnswer("repo view --json nameWithOwner", 0, "", `{"nameWithOwner": "example-org/app"}`)
)

// reviewersCheck runs the check with the gh stub first on PATH, from a
// working directory holding stub, and returns its result and the gh calls.
func reviewersCheck(t *testing.T, workflows map[string]string, options model.Options, stub string) (model.Result, []string) {
	t.Helper()
	stubDir, err := filepath.Abs(ghStubDir)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".gh-stub.json"), []byte(stub), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stubDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Chdir(dir)

	got := githubactions.ProdEnvironmentReviewers(repo(workflows), options)

	log, err := os.ReadFile(filepath.Join(dir, ".gh-calls.log"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return got, strings.FieldsFunc(string(log), func(r rune) bool { return r == '\n' })
}

func TestReviewersInvokesGh(t *testing.T) {
	_, calls := reviewersCheck(t, map[string]string{
		".github/workflows/deploy.yml": prodDeployJob("    environment: production\n"),
	}, model.Options{}, ghStub(authOK))

	if !slices.Contains(calls, "auth status") {
		t.Errorf("gh calls = %q, want \"auth status\"", calls)
	}
}

func TestReviewers_UnavailableWhenAuthFails(t *testing.T) {
	got, calls := reviewersCheck(t, map[string]string{
		".github/workflows/deploy.yml": prodDeployJob("    environment: production\n"),
	}, model.Options{}, ghStub(ghAnswer("auth status", 1, "You are not logged into any GitHub hosts.", "{}")))

	if got.Status != model.StatusUnavailable {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusUnavailable)
	}
	if got.Score != nil || !strings.Contains(got.Summary, "gh auth login") {
		t.Errorf("score %v, summary %q, want nil score and a summary naming gh auth login", got.Score, got.Summary)
	}
	if !slices.Equal(calls, []string{"auth status"}) {
		t.Errorf("gh calls = %q, want only \"auth status\"", calls)
	}
}
