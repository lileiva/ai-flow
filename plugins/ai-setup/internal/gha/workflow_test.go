package gha_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
)

const wfPath = ".github/workflows/ci.yml"

func parse(t *testing.T, src string) gha.Workflow {
	t.Helper()
	wf, err := gha.Parse(wfPath, []byte(src))
	if err != nil {
		t.Fatalf("Parse error = %v, want nil", err)
	}
	return wf
}

func assertStrings(t *testing.T, field string, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %q, want %q", field, got, want)
	}
}

func TestParseOnString(t *testing.T) {
	wf := parse(t, "name: CI\non: push\njobs: {}\n")
	assertStrings(t, "Events", wf.On.Events, []string{"push"})
	if wf.OnLine != 2 {
		t.Errorf("OnLine = %d, want 2", wf.OnLine)
	}
	if wf.Name != "CI" || wf.Path != wfPath {
		t.Errorf("Name, Path = %q, %q, want %q, %q", wf.Name, wf.Path, "CI", wfPath)
	}
}

func TestParseOnList(t *testing.T) {
	wf := parse(t, "on: [pull_request, workflow_call]\n")
	assertStrings(t, "Events", wf.On.Events, []string{"pull_request", "workflow_call"})
}

func TestParseOnMapPushBranches(t *testing.T) {
	wf := parse(t, `on:
  push:
    branches: [development]
  workflow_dispatch:
`)
	assertStrings(t, "Events", wf.On.Events, []string{"push", "workflow_dispatch"})
	assertStrings(t, "PushBranches", wf.On.PushBranches, []string{"development"})
	if wf.OnLine != 1 {
		t.Errorf("OnLine = %d, want 1", wf.OnLine)
	}
}

func TestParseWorkflowRun(t *testing.T) {
	wf := parse(t, `on:
  workflow_run:
    workflows: [CI]
    types: completed
`)
	assertStrings(t, "Events", wf.On.Events, []string{"workflow_run"})
	assertStrings(t, "WorkflowRun.Workflows", wf.On.WorkflowRun.Workflows, []string{"CI"})
	assertStrings(t, "WorkflowRun.Types", wf.On.WorkflowRun.Types, []string{"completed"})
}

func TestParseJobUsesAndLine(t *testing.T) {
	wf := parse(t, `on: push
jobs:
  ci:
    uses: ./.github/workflows/ci.yml
  deploy:
    name: Deploy staging
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`)
	want := []gha.Job{
		{ID: "ci", Uses: "./.github/workflows/ci.yml", Line: 3},
		{ID: "deploy", Name: "Deploy staging", Uses: "example-org/reusable-workflows/.github/workflows/deploy.yml@main", Line: 5},
	}
	if !reflect.DeepEqual(wf.Jobs, want) {
		t.Errorf("Jobs = %+v, want %+v", wf.Jobs, want)
	}
}

func TestParseNeedsStringAndList(t *testing.T) {
	wf := parse(t, `on: push
jobs:
  deploy:
    needs: ci
  smoke:
    needs: [deploy, ci]
`)
	assertStrings(t, "deploy.Needs", wf.Jobs[0].Needs, []string{"ci"})
	assertStrings(t, "smoke.Needs", wf.Jobs[1].Needs, []string{"deploy", "ci"})
}

func TestParseJobIfEnvironmentAndContinueOnError(t *testing.T) {
	wf := parse(t, `on: workflow_run
jobs:
  deploy:
    if: github.event.workflow_run.conclusion == 'success'
    environment: staging
    continue-on-error: true
  release:
    environment:
      name: production
      url: https://example.com
`)
	deploy, release := wf.Jobs[0], wf.Jobs[1]
	if deploy.If != "github.event.workflow_run.conclusion == 'success'" {
		t.Errorf("deploy.If = %q, want the workflow_run condition", deploy.If)
	}
	if deploy.Environment != "staging" || deploy.ContinueOnError != "true" {
		t.Errorf("deploy.Environment, ContinueOnError = %q, %q, want %q, %q", deploy.Environment, deploy.ContinueOnError, "staging", "true")
	}
	if release.Environment != "production" {
		t.Errorf("release.Environment = %q, want %q", release.Environment, "production")
	}
}

func TestParseSteps(t *testing.T) {
	wf := parse(t, `on: pull_request
jobs:
  test:
    steps:
      - uses: actions/checkout@v4
      - name: Unit tests
        run: npm test
      - name: Scan
        run: gitleaks detect || true
        continue-on-error: true
`)
	want := []gha.Step{
		{Uses: "actions/checkout@v4"},
		{Name: "Unit tests", Run: "npm test"},
		{Name: "Scan", Run: "gitleaks detect || true", ContinueOnError: "true"},
	}
	if !reflect.DeepEqual(wf.Jobs[0].Steps, want) {
		t.Errorf("Steps = %+v, want %+v", wf.Jobs[0].Steps, want)
	}
}

func TestParseInvalidYAML(t *testing.T) {
	_, err := gha.Parse(wfPath, []byte("on: push\njobs: [\n"))
	want := wfPath + ": yaml: line 2:"
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("error = %v, want prefix %q", err, want)
	}
}

func TestParseRootNotMapping(t *testing.T) {
	_, err := gha.Parse(wfPath, []byte("- on\n- push\n"))
	want := wfPath + ": yaml: line 1: workflow must be a mapping"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestParseIgnoresMalformedShapes(t *testing.T) {
	wf := parse(t, `on:
  push: [main]
jobs:
  deploy:
    steps:
      name: not a list
      run: echo
  lint:
    steps:
      - just a string
      - run: npm run lint
`)
	assertStrings(t, "PushBranches", wf.On.PushBranches, nil)
	if got := wf.Jobs[0].Steps; got != nil {
		t.Errorf("deploy.Steps = %+v, want none", got)
	}
	if want := []gha.Step{{Run: "npm run lint"}}; !reflect.DeepEqual(wf.Jobs[1].Steps, want) {
		t.Errorf("lint.Steps = %+v, want %+v", wf.Jobs[1].Steps, want)
	}

	wf = parse(t, "on: push\njobs: [deploy, ci]\n")
	if wf.Jobs != nil {
		t.Errorf("Jobs = %+v, want none", wf.Jobs)
	}
}

func TestParseStringListsKeepOnlyScalars(t *testing.T) {
	wf := parse(t, `on: push
jobs:
  deploy:
    needs: {ci: true}
  smoke:
    needs: [deploy, {nested: x}]
`)
	assertStrings(t, "deploy.Needs", wf.Jobs[0].Needs, nil)
	assertStrings(t, "smoke.Needs", wf.Jobs[1].Needs, []string{"deploy"})
}

func TestParseResolvesAliases(t *testing.T) {
	wf := parse(t, `on: push
x-ci: &gate ci
x-env: &env {name: staging}
jobs:
  deploy:
    needs: *gate
    environment: *env
    steps: &steps
      - run: ./deploy.sh
  again:
    needs: [*gate]
    steps: *steps
`)
	assertStrings(t, "deploy.Needs", wf.Jobs[0].Needs, []string{"ci"})
	assertStrings(t, "again.Needs", wf.Jobs[1].Needs, []string{"ci"})
	if wf.Jobs[0].Environment != "staging" {
		t.Errorf("deploy.Environment = %q, want %q", wf.Jobs[0].Environment, "staging")
	}
	if want := []gha.Step{{Run: "./deploy.sh"}}; !reflect.DeepEqual(wf.Jobs[1].Steps, want) {
		t.Errorf("again.Steps = %+v, want %+v", wf.Jobs[1].Steps, want)
	}
}

func TestParseJobWithInputs(t *testing.T) {
	wf := parse(t, `on: push
jobs:
  deploy:
    uses: example-org/pipelines/.github/workflows/ship.yml@v2
    with:
      environment: ${{ needs.target.outputs.env }}
      replicas: 2
      tags: [a, b]
  build:
    runs-on: ubuntu-latest
`)
	want := map[string]string{"environment": "${{ needs.target.outputs.env }}", "replicas": "2"}
	if got := wf.Jobs[0].With; !reflect.DeepEqual(got, want) {
		t.Errorf("Jobs[0].With = %q, want %q", got, want)
	}
	if got := wf.Jobs[1].With; got != nil {
		t.Errorf("Jobs[1].With = %q, want nil", got)
	}
}
