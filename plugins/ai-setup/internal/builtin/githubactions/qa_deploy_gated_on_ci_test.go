package githubactions_test

import (
	"slices"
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

const ungatedDeployToDevelopment = `name: Deploy

on:
  push:
    branches: [development]

jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - run: helm upgrade --install api ./chart
`

func TestQADeployGated_FailUngatedPushToNonMainBranch(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":     ciWorkflow,
		".github/workflows/deploy.yml": ungatedDeployToDevelopment,
	})

	assertFail(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const prodDeployOnMain = `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - run: helm upgrade --install api ./chart
`

func TestQADeployGated_SkipProdDeployOnly(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":     ciWorkflow,
		".github/workflows/deploy.yml": prodDeployOnMain,
	})

	assertSkip(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const ciWorkflowCallable = `name: CI

on: [pull_request, workflow_call]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: npm ci
      - run: npm test
`

const stagingDeployNeedsCIWorkflow = `name: Deploy staging

on:
  push:
    branches: [development]
  workflow_dispatch:

jobs:
  ci:
    uses: ./.github/workflows/ci.yml

  deploy:
    needs: ci
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
    with:
      environment: staging
    secrets: inherit
`

func assertPass(t *testing.T, got model.Result) {
	t.Helper()
	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (evidence %v)", got.Status, model.StatusPass, got.Evidence)
	}
	if got.Score == nil || *got.Score != 1 {
		t.Errorf("score = %v, want 1", got.Score)
	}
}

func TestQADeployGated_PassNeedsCIWorkflowCall(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflowCallable,
		".github/workflows/deploy-staging.yml": stagingDeployNeedsCIWorkflow,
	})

	assertPass(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const stagingDeployScriptNoNeeds = `name: Deploy staging

on:
  push:
    branches: [development]

jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - run: ./scripts/release.sh staging
`

func TestQADeployGated_FailScriptDeployWithoutNeeds(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeployScriptNoNeeds,
	})

	assertFail(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const stagingDeployNeedsTestJob = `name: Deploy staging

on:
  push:
    branches: [development]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: npm ci
      - run: npm test

  deploy:
    needs: [test]
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
    secrets: inherit
`

func TestQADeployGated_PassNeedsTestJob(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/deploy-staging.yml": stagingDeployNeedsTestJob,
	})

	assertPass(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const stagingDeployNeedsTestTransitively = `name: Deploy staging

on:
  push:
    branches: [development]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - run: npm test

  build:
    needs: test
    runs-on: ubuntu-latest
    steps:
      - run: docker build .

  deploy:
    needs: build
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func TestQADeployGated_PassNeedsTestJobTransitively(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/deploy-staging.yml": stagingDeployNeedsTestTransitively,
	})

	assertPass(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const buildImageWorkflow = `name: Build image

on: workflow_call

jobs:
  image:
    runs-on: ubuntu-latest
    steps:
      - run: docker build -t app .
`

const stagingDeployNeedsBuildWorkflow = `name: Deploy staging

on:
  push:
    branches: [development]

jobs:
  build:
    uses: ./.github/workflows/build-image.yml

  deploy:
    needs: build
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func TestQADeployGated_FailNeedsLocalWorkflowWithoutTests(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/build-image.yml":    buildImageWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeployNeedsBuildWorkflow,
	})

	assertFail(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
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

const stagingDeployOnCISuccess = `name: Deploy staging

on:
  workflow_run:
    workflows: [CI]
    types: [completed]
    branches: [development]

jobs:
  deploy:
    if: github.event.workflow_run.conclusion == 'success'
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
    secrets: inherit
`

func TestQADeployGated_PassWorkflowRunSuccess(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeployOnCISuccess,
	})

	assertPass(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const stagingDeploySuccessIfOnAncestor = `name: Deploy staging

on:
  workflow_run:
    workflows: [CI]
    types: [completed]

jobs:
  gate:
    if: ${{ github.event.workflow_run.conclusion == 'success' }}
    runs-on: ubuntu-latest
    steps:
      - run: echo "CI passed"

  deploy:
    needs: gate
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func TestQADeployGated_PassWorkflowRunSuccessIfOnAncestor(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeploySuccessIfOnAncestor,
	})

	assertPass(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const stagingDeployAlsoOnPush = `name: Deploy staging

on:
  push:
    branches: [development]
  workflow_run:
    workflows: [CI]
    types: [completed]

jobs:
  deploy:
    if: github.event.workflow_run.conclusion == 'success'
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func assertFail(t *testing.T, got model.Result) {
	t.Helper()
	if got.Status != model.StatusFail {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusFail)
	}
}

func TestQADeployGated_FailWorkflowRunAlsoOnPush(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeployAlsoOnPush,
	})

	assertFail(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const buildImageOnPush = `name: Build image

on:
  push:
    branches: [development]

jobs:
  image:
    runs-on: ubuntu-latest
    steps:
      - run: docker build -t app .
`

const stagingDeployOnBuildSuccess = `name: Deploy staging

on:
  workflow_run:
    workflows: [Build image]
    types: [completed]

jobs:
  deploy:
    if: github.event.workflow_run.conclusion == 'success'
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func TestQADeployGated_FailWorkflowRunOnNonCIWorkflow(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/build-image.yml":    buildImageOnPush,
		".github/workflows/deploy-staging.yml": stagingDeployOnBuildSuccess,
	})

	assertFail(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const stagingDeployOnCIRequested = `name: Deploy staging

on:
  workflow_run:
    workflows: [CI]
    types: [requested]

jobs:
  deploy:
    if: github.event.workflow_run.conclusion == 'success'
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func TestQADeployGated_FailWorkflowRunNotOnCompleted(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeployOnCIRequested,
	})

	assertFail(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

// GitHub runs a workflow_run trigger without `types` on every activity type,
// completed included.
const stagingDeployOnCIAnyType = `name: Deploy staging

on:
  workflow_run:
    workflows: [CI]

jobs:
  deploy:
    if: github.event.workflow_run.conclusion == 'success'
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func TestQADeployGated_PassWorkflowRunWithoutTypes(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeployOnCIAnyType,
	})

	assertPass(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const stagingDeployOnAnyCIConclusion = `name: Deploy staging

on:
  workflow_run:
    workflows: [CI]
    types: [completed]

jobs:
  deploy:
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func TestQADeployGated_WarnWorkflowRunWithoutIf(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeployOnAnyCIConclusion,
	})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{})

	assertWarn(t, got, 0.5)
	if len(got.Evidence) != 1 || got.Evidence[0].Path != ".github/workflows/deploy-staging.yml" {
		t.Fatalf("evidence = %v, want one entry for .github/workflows/deploy-staging.yml", got.Evidence)
	}
	if !strings.Contains(got.Evidence[0].Message, "conclusion") {
		t.Errorf("evidence[0].Message = %q, want it to mention the run conclusion", got.Evidence[0].Message)
	}
	if got.Recipe != "github-actions/gate-qa-deploy-on-ci" {
		t.Errorf("recipe = %q, want %q", got.Recipe, "github-actions/gate-qa-deploy-on-ci")
	}
}

func assertWarn(t *testing.T, got model.Result, score float64) {
	t.Helper()
	if got.Status != model.StatusWarn {
		t.Fatalf("status = %q, want %q (evidence %v)", got.Status, model.StatusWarn, got.Evidence)
	}
	if got.Score == nil || *got.Score != score {
		t.Errorf("score = %v, want %v", got.Score, score)
	}
}

func assertSkip(t *testing.T, got model.Result) {
	t.Helper()
	if got.Status != model.StatusSkip {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusSkip)
	}
	if got.Score != nil {
		t.Errorf("score = %v, want nil", *got.Score)
	}
	if got.Summary == "" {
		t.Errorf("summary is empty, want the skip reason")
	}
}

func TestQADeployGated_SkipNoQADeploy(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/ci.yml": ciWorkflow})

	assertSkip(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

func TestQADeployGated_SkipNoWorkflows(t *testing.T) {
	assertSkip(t, githubactions.QADeployGatedOnCI(fstest.MapFS{}, model.Options{}))
}

const stagingDeployOnPushAndAnyCIConclusion = `name: Deploy staging

on:
  push:
    branches: [development]
  workflow_run:
    workflows: [CI]
    types: [completed]

jobs:
  deploy:
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func TestQADeployGated_FailPushPlusWorkflowRun(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeployOnPushAndAnyCIConclusion,
	})

	assertFail(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))
}

const qaDeployNeedsTestJob = `name: Deploy QA

on:
  push:
    branches: [qa]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - run: npm test

  deploy:
    needs: test
    runs-on: ubuntu-latest
    steps:
      - run: helm upgrade --install api ./chart
`

func TestQADeployGated_GradedAcrossWorkflows(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-qa.yml":      qaDeployNeedsTestJob,
		".github/workflows/deploy-staging.yml": ungatedStagingDeploy,
	})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{})

	assertWarn(t, got, 0.5)
	if len(got.Evidence) != 1 || got.Evidence[0].Path != ".github/workflows/deploy-staging.yml" {
		t.Errorf("evidence = %v, want only .github/workflows/deploy-staging.yml", got.Evidence)
	}
}

func TestQADeployGated_GradedPartialCountsHalf(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-qa.yml":      qaDeployNeedsTestJob,
		".github/workflows/deploy-staging.yml": stagingDeployOnAnyCIConclusion,
	})

	assertWarn(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}), 0.75)
}

func TestQADeployGated_TwoEvidencesForTwoWorkflows(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": ungatedStagingDeploy,
		".github/workflows/deploy-qa.yml":      stagingDeployOnAnyCIConclusion,
	})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{})

	assertWarn(t, got, 0.25)
	var paths []string
	for _, ev := range got.Evidence {
		paths = append(paths, ev.Path)
	}
	want := []string{".github/workflows/deploy-qa.yml", ".github/workflows/deploy-staging.yml"}
	if !slices.Equal(paths, want) {
		t.Errorf("evidence paths = %v, want %v", paths, want)
	}
	if !strings.HasPrefix(got.Summary, "2 of 2") {
		t.Errorf("summary = %q, want it to count 2 of 2 workflows", got.Summary)
	}
}

// shipOnPush deploys through a script the heuristics do not recognize, on a
// push without a branch filter, so only an override makes it a QA deploy.
const shipOnPush = `name: Ship

on: push

jobs:
  ship:
    runs-on: ubuntu-latest
    steps:
      - run: ./scripts/ship.sh
`

func TestQADeployGated_OverrideQADeployWorkflows(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":   ciWorkflow,
		".github/workflows/ship.yml": shipOnPush,
	})
	assertSkip(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{"qaDeployWorkflows": []any{".github/workflows/ship.yml"}})

	assertFail(t, got)
	if len(got.Evidence) != 1 || got.Evidence[0].Path != ".github/workflows/ship.yml" {
		t.Errorf("evidence = %v, want one entry for .github/workflows/ship.yml", got.Evidence)
	}
}

func TestQADeployGated_OverrideProdDeployWorkflows(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": ungatedStagingDeploy,
	})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{"prodDeployWorkflows": []any{".github/workflows/deploy-staging.yml"}})

	assertSkip(t, got)
}

func TestQADeployGated_OverrideEmptyQAListLeavesItUnclassified(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": ungatedStagingDeploy,
	})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{"qaDeployWorkflows": []any{}})

	assertSkip(t, got)
	assertUnclassifiedEvidence(t, got, ".github/workflows/deploy-staging.yml")
}

const checksBuildOnly = `name: Checks

on: pull_request

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - run: npm run build
`

const stagingDeployOnChecksSuccess = `name: Deploy staging

on:
  workflow_run:
    workflows: [Checks]
    types: [completed]

jobs:
  deploy:
    if: github.event.workflow_run.conclusion == 'success'
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`

func TestQADeployGated_OverrideCIWorkflows(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/checks.yml":         checksBuildOnly,
		".github/workflows/deploy-staging.yml": stagingDeployOnChecksSuccess,
	})
	assertFail(t, githubactions.QADeployGatedOnCI(fsys, model.Options{}))

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{"ciWorkflows": []any{".github/workflows/checks.yml"}})

	assertPass(t, got)
}

func TestQADeployGated_OverrideCIWorkflowsReplacesDetection(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": stagingDeployOnCISuccess,
	})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{"ciWorkflows": []any{}})

	assertFail(t, got)
}

func TestQADeployGated_ErrorOnMalformedOverride(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/ci.yml": ciWorkflow})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{"qaDeployWorkflows": ".github/workflows/ship.yml"})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, "qaDeployWorkflows") {
		t.Errorf("summary = %q, want it to name the option", got.Summary)
	}
}

// deployOnAnyPush deploys on every push, with nothing naming its target.
const deployOnAnyPush = `name: Deploy

on: push

jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - run: helm upgrade --install api ./chart
`

func assertUnclassifiedEvidence(t *testing.T, got model.Result, path string) {
	t.Helper()
	for _, ev := range got.Evidence {
		if ev.Path == path && strings.Contains(ev.Message, "unclassified deploy workflow") {
			return
		}
	}
	t.Errorf("evidence = %v, want an unclassified deploy workflow entry for %s", got.Evidence, path)
}

func TestQADeployGated_UnclassifiedNotScored(t *testing.T) {
	fsys := repo(map[string]string{
		".github/workflows/deploy.yml":    deployOnAnyPush,
		".github/workflows/deploy-qa.yml": qaDeployNeedsTestJob,
	})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{})

	assertPass(t, got)
	assertUnclassifiedEvidence(t, got, ".github/workflows/deploy.yml")
}

func TestQADeployGated_SkipOnlyUnclassifiedDeploys(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/deploy.yml": deployOnAnyPush})

	got := githubactions.QADeployGatedOnCI(fsys, model.Options{})

	assertSkip(t, got)
	assertUnclassifiedEvidence(t, got, ".github/workflows/deploy.yml")
}
