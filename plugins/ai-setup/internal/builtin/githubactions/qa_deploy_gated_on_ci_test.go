package githubactions_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/githubactions"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const ciWorkflow = `name: CI

on:
  pull_request:

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: npm ci
      - run: npm test
`

const ungatedStagingDeploy = `name: Deploy staging

on:
  push:
    branches: [development]
  workflow_dispatch:

jobs:
  deploy:
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
    with:
      environment: staging
    secrets: inherit
`

func repo(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func TestQADeployGated_FailPushReusableNoGate(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": ungatedStagingDeploy,
	})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{})

	if got.Status != model.StatusFail {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusFail)
	}
	if got.Score == nil || *got.Score != 0 {
		t.Errorf("score = %v, want 0", got.Score)
	}
	if len(got.Evidence) != 1 {
		t.Fatalf("len(evidence) = %d, want 1", len(got.Evidence))
	}
	ev := got.Evidence[0]
	if ev.Path != ".github/workflows/deploy-staging.yml" || ev.Line != 3 {
		t.Errorf("evidence[0] = %s:%d, want .github/workflows/deploy-staging.yml:3", ev.Path, ev.Line)
	}
	if ev.Message == "" {
		t.Errorf("evidence[0].Message is empty, want an explanation")
	}
	if got.Recipe != "github-actions/gate-qa-deploy-on-ci" {
		t.Errorf("recipe = %q, want %q", got.Recipe, "github-actions/gate-qa-deploy-on-ci")
	}
}

func TestQADeployGated_ErrorOnUnparseableWorkflow(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/broken.yml": "on: [push\n"})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, ".github/workflows/broken.yml") {
		t.Errorf("summary = %q, want it to name the workflow", got.Summary)
	}
}

func TestQADeployGated_ErrorOnUnreadableWorkflow(t *testing.T) {
	fsys := fstest.MapFS{".github/workflows/dir.yaml/x": &fstest.MapFile{}}

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
}
