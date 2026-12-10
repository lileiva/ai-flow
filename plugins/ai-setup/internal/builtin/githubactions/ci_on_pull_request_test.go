package githubactions_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/githubactions"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const testsOnPushOnly = `name: CI

on:
  push:
    branches: [main]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: npm ci
      - run: npm test
`

func TestCIOnPullRequest_FailPushOnly(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/ci.yml": testsOnPushOnly})

	got := githubactions.CIOnPullRequest(fsys, model.Options{})

	assertFail(t, got)
	if got.Score == nil || *got.Score != 0 {
		t.Errorf("score = %v, want 0", got.Score)
	}
	if len(got.Evidence) != 1 {
		t.Fatalf("len(evidence) = %d, want 1", len(got.Evidence))
	}
	if ev := got.Evidence[0]; ev.Path != ".github/workflows/ci.yml" || ev.Line != 3 {
		t.Errorf("evidence[0] = %s:%d, want .github/workflows/ci.yml:3", ev.Path, ev.Line)
	}
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
}

func TestCIOnPullRequest_PassPullRequestWithTests(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":      ciWorkflow,
		".github/workflows/nightly.yml": testsOnPushOnly,
	})

	got := githubactions.CIOnPullRequest(fsys, model.Options{})

	assertPass(t, got)
	if len(got.Evidence) != 0 {
		t.Errorf("evidence = %v, want none", got.Evidence)
	}
	if got.Summary != "" {
		t.Errorf("summary = %q, want empty", got.Summary)
	}
}

const buildOnPullRequest = `name: Build

on: [pull_request]

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: npm ci
      - run: npm run build
`

func TestCIOnPullRequest_PassBuildStep(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/build.yml": buildOnPullRequest})

	assertPass(t, githubactions.CIOnPullRequest(fsys, model.Options{}))
}

const testsOnPullRequestTarget = `name: CI

on:
  pull_request_target:

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: npm test
`

func TestCIOnPullRequest_FailPullRequestTargetOnly(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/ci.yml": testsOnPullRequestTarget})

	assertFail(t, githubactions.CIOnPullRequest(fsys, model.Options{}))
}

func TestCIOnPullRequest_SkipNoWorkflows(t *testing.T) {
	assertSkip(t, githubactions.CIOnPullRequest(fstest.MapFS{}, model.Options{}))
}

func TestCIOnPullRequest_ErrorOnUnparseableWorkflow(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/broken.yml": "on: [pull_request\n"})

	got := githubactions.CIOnPullRequest(fsys, model.Options{})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, ".github/workflows/broken.yml") {
		t.Errorf("summary = %q, want it to name the workflow", got.Summary)
	}
}
