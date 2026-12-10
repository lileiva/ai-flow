package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/testbin"
)

const (
	qaDeployCheck   = "github-actions/qa-deploy-gated-on-ci"
	failFixtureRepo = "../../packs/github-actions/checks/qa-deploy-gated-on-ci/fixtures/fail/push-reusable-no-gate"
)

var bin string

// envDumpCheck is the check id under which this test binary, run as a
// check, writes the environment it received to env.txt instead of testing:
// a shell would add variables of its own to the dump.
const envDumpCheck = "runner-test/env-dump"

func TestMain(m *testing.M) {
	if os.Getenv("AI_SETUP_CHECK_ID") == envDumpCheck {
		dumpEnv()
		return
	}
	path, err := testbin.Path()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin = path
	os.Exit(m.Run())
}

func dumpEnv() {
	env := strings.Join(os.Environ(), "\n")
	if err := os.WriteFile("env.txt", []byte(env), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(`{"schemaVersion":1,"status":"pass","score":1,"summary":"","evidence":[]}`)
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

func TestRunOneDecodesFail(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)

	got := RunOne(context.Background(), builtinSpec(repo))

	if got.Status != model.StatusFail {
		t.Fatalf("status = %q, want %q (summary: %s)", got.Status, model.StatusFail, got.Summary)
	}
	if got.Score == nil || *got.Score != 0 {
		t.Errorf("score = %v, want 0", got.Score)
	}
	if got.Recipe != "github-actions/gate-qa-deploy-on-ci" {
		t.Errorf("recipe = %q, want %q", got.Recipe, "github-actions/gate-qa-deploy-on-ci")
	}
	if len(got.Evidence) == 0 {
		t.Fatalf("evidence = [], want the ungated deploy workflow")
	}
	ev := got.Evidence[0]
	if ev.Path != ".github/workflows/deploy-staging.yml" || filepath.IsAbs(ev.Path) {
		t.Errorf("evidence[0].path = %q, want %q", ev.Path, ".github/workflows/deploy-staging.yml")
	}
	if ev.Line < 1 || ev.Message == "" {
		t.Errorf("evidence[0] = %+v, want a line and a message", ev)
	}
}

func TestRunOneStartFailureIsError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-check")
	spec := Spec{CheckID: "demo/c", Argv: []string{missing}, Repo: t.TempDir(), Self: bin}

	got := RunOne(context.Background(), spec)

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if got.Score != nil {
		t.Errorf("score = %v, want nil", *got.Score)
	}
	if !strings.Contains(got.Summary, "no-such-check") {
		t.Errorf("summary = %q, want it to name the check command", got.Summary)
	}
}

func scriptSpec(t *testing.T, script string) Spec {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata", script))
	if err != nil {
		t.Fatal(err)
	}
	return Spec{CheckID: "demo/c", Argv: []string{"sh", path}, Repo: t.TempDir(), Self: bin}
}

func TestRunOneInvalidOutputIsContractViolation(t *testing.T) {
	got := RunOne(context.Background(), scriptSpec(t, "garbage.sh"))

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.HasPrefix(got.Summary, "contract violation: ") {
		t.Errorf("summary = %q, want prefix %q", got.Summary, "contract violation: ")
	}
}

func TestRunOneSetsCheckEnvironment(t *testing.T) {
	cases := []struct {
		name        string
		offline     bool
		options     json.RawMessage
		wantOffline string
		wantOptions string
	}{
		{name: "offline with options", offline: true, options: json.RawMessage(`{"min":80}`), wantOffline: "1", wantOptions: `{"min":80}`},
		{name: "online without options", offline: false, options: nil, wantOffline: "0", wantOptions: "{}"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			spec := scriptSpec(t, "env.sh")
			spec.Offline = c.offline
			spec.Options = c.options

			got := RunOne(context.Background(), spec)

			if got.Status != model.StatusPass {
				t.Fatalf("status = %q, want %q (summary: %s)", got.Status, model.StatusPass, got.Summary)
			}
			env := readEnv(t, filepath.Join(spec.Repo, "env.txt"))
			want := map[string]string{
				"PATH":              os.Getenv("PATH"),
				"HOME":              os.Getenv("HOME"),
				"AI_SETUP_REPO":     spec.Repo,
				"AI_SETUP_CHECK_ID": "demo/c",
				"AI_SETUP_OFFLINE":  c.wantOffline,
				"AI_SETUP_BIN":      bin,
				"AI_SETUP_OPTIONS":  c.wantOptions,
			}
			for k, v := range want {
				if env[k] != v {
					t.Errorf("%s = %q, want %q", k, env[k], v)
				}
			}
		})
	}
}

func readEnv(t *testing.T, path string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading env dump: %v", err)
	}
	env := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			env[k] = v
		}
	}
	return env
}
