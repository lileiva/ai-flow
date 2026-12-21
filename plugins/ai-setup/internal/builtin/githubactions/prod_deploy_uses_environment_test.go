package githubactions_test

import (
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/githubactions"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

func prodDeployJob(environment string) string {
	return `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy:
    runs-on: ubuntu-latest
` + environment + `    steps:
      - run: kubectl apply -f k8s/
`
}

func environmentCheck(t *testing.T, workflows map[string]string) model.Result {
	t.Helper()
	return githubactions.ProdDeployUsesEnvironment(repo(workflows), model.Options{})
}

func TestProdDeployUsesEnvironment_FailNoEnvironment(t *testing.T) {
	got := environmentCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployJob("")})

	assertFail(t, got)
	if got.Score == nil || *got.Score != 0 {
		t.Errorf("score = %v, want 0", got.Score)
	}
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
	if got.Recipe != "github-actions/prod-environment-reviewers" {
		t.Errorf("recipe = %q, want %q", got.Recipe, "github-actions/prod-environment-reviewers")
	}
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	if ev := got.Evidence[0]; ev.Path != ".github/workflows/deploy.yml" || ev.Line != 8 || ev.Message == "" {
		t.Errorf("evidence[0] = %+v, want .github/workflows/deploy.yml:8 (the deploy job) with a message", ev)
	}
}

func TestProdDeployUsesEnvironment_PassEnvironmentString(t *testing.T) {
	got := environmentCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployJob("    environment: production\n")})

	assertPass(t, got)
	if len(got.Evidence) != 0 || got.Summary != "" || got.Recipe != "" {
		t.Errorf("summary %q, recipe %q, evidence %v, want none", got.Summary, got.Recipe, got.Evidence)
	}
}

func TestProdDeployUsesEnvironment_PassEnvironmentMap(t *testing.T) {
	environment := "    environment:\n      name: production\n      url: https://app.example.com\n"

	assertPass(t, environmentCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployJob(environment)}))
}

func TestProdDeployUsesEnvironment_SkipNoProdDeploy(t *testing.T) {
	got := environmentCheck(t, map[string]string{
		".github/workflows/ci.yml":             ciWorkflow,
		".github/workflows/deploy-staging.yml": ungatedStagingDeploy,
	})

	assertSkip(t, got)
	if len(got.Evidence) != 0 {
		t.Errorf("evidence = %v, want none", got.Evidence)
	}
}

func TestProdDeployUsesEnvironment_UnclassifiedNotScored(t *testing.T) {
	got := environmentCheck(t, map[string]string{
		".github/workflows/deploy.yml":      deployOnAnyPush,
		".github/workflows/deploy-prod.yml": prodDeployJob("    environment: production\n"),
	})

	assertPass(t, got)
	assertUnclassifiedEvidence(t, got, ".github/workflows/deploy.yml")
}

func TestProdDeployUsesEnvironment_SkipOnlyUnclassifiedDeploys(t *testing.T) {
	got := environmentCheck(t, map[string]string{".github/workflows/deploy.yml": deployOnAnyPush})

	assertSkip(t, got)
	assertUnclassifiedEvidence(t, got, ".github/workflows/deploy.yml")
}

func TestProdDeployUsesEnvironment_ErrorOnUnparseableWorkflow(t *testing.T) {
	got := environmentCheck(t, map[string]string{".github/workflows/broken.yml": "on: [push\n"})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, ".github/workflows/broken.yml") {
		t.Errorf("summary = %q, want it to name the workflow", got.Summary)
	}
}

func TestProdDeployUsesEnvironment_ErrorOnMalformedOverride(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/deploy.yml": prodDeployJob("")})

	got := githubactions.ProdDeployUsesEnvironment(fsys, model.Options{"prodDeployWorkflows": ".github/workflows/deploy.yml"})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, "prodDeployWorkflows") {
		t.Errorf("summary = %q, want it to name the option", got.Summary)
	}
}

func TestProdDeployUsesEnvironment_OverrideProdDeployWorkflows(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/deploy-staging.yml": ungatedStagingDeploy})
	assertSkip(t, githubactions.ProdDeployUsesEnvironment(fsys, model.Options{}))

	got := githubactions.ProdDeployUsesEnvironment(fsys, model.Options{"prodDeployWorkflows": []any{".github/workflows/deploy-staging.yml"}})

	assertWarn(t, got, 0.5)
}

const prodDeployCallsLocalWorkflow = `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy:
    uses: ./.github/workflows/_deploy.yml
    secrets: inherit
`

func reusableDeploy(environment string) string {
	return `name: Reusable deploy

on: workflow_call

jobs:
  rollout:
    runs-on: ubuntu-latest
` + environment + `    steps:
      - run: helm upgrade --install api ./chart
`
}

func TestProdDeployUsesEnvironment_PassLocalCallee(t *testing.T) {
	got := environmentCheck(t, map[string]string{
		".github/workflows/deploy.yml":  prodDeployCallsLocalWorkflow,
		".github/workflows/_deploy.yml": reusableDeploy("    environment: production\n"),
	})

	assertPass(t, got)
}

func TestProdDeployUsesEnvironment_FailLocalCalleeWithoutEnv(t *testing.T) {
	got := environmentCheck(t, map[string]string{
		".github/workflows/deploy.yml":  prodDeployCallsLocalWorkflow,
		".github/workflows/_deploy.yml": reusableDeploy(""),
	})

	assertFail(t, got)
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	ev := got.Evidence[0]
	if ev.Path != ".github/workflows/deploy.yml" || ev.Line != 8 || !strings.Contains(ev.Message, ".github/workflows/_deploy.yml") {
		t.Errorf("evidence[0] = %+v, want .github/workflows/deploy.yml:8 naming the callee", ev)
	}
}

func TestProdDeployUsesEnvironment_FailLocalCalleeMissing(t *testing.T) {
	assertFail(t, environmentCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployCallsLocalWorkflow}))
}

func TestProdDeployUsesEnvironment_LocalCalleeChain(t *testing.T) {
	middle := `name: Middle

on: workflow_call

jobs:
  deploy:
    uses: ./.github/workflows/_rollout.yml
`
	for _, tc := range []struct {
		environment string
		want        model.Status
	}{
		{"    environment: production\n", model.StatusPass},
		{"", model.StatusFail},
	} {
		got := environmentCheck(t, map[string]string{
			".github/workflows/deploy.yml":   prodDeployCallsLocalWorkflow,
			".github/workflows/_deploy.yml":  middle,
			".github/workflows/_rollout.yml": reusableDeploy(tc.environment),
		})
		if got.Status != tc.want {
			t.Errorf("environment %q: status = %q, want %q", tc.environment, got.Status, tc.want)
		}
	}
}

func TestProdDeployUsesEnvironment_LocalCalleeCycleTerminates(t *testing.T) {
	loop := `name: Loop

on: workflow_call

jobs:
  deploy:
    uses: ./.github/workflows/_deploy.yml
`
	got := environmentCheck(t, map[string]string{
		".github/workflows/deploy.yml":  prodDeployCallsLocalWorkflow,
		".github/workflows/_deploy.yml": loop,
	})

	assertFail(t, got)
}

func TestProdDeployUsesEnvironment_GradedAcrossWorkflows(t *testing.T) {
	got := environmentCheck(t, map[string]string{
		".github/workflows/deploy-api.yml": prodDeployJob("    environment: production\n"),
		".github/workflows/deploy-web.yml": prodDeployJob(""),
	})

	assertWarn(t, got, 0.5)
	if len(got.Evidence) != 1 || got.Evidence[0].Path != ".github/workflows/deploy-web.yml" {
		t.Errorf("evidence = %v, want one entry for .github/workflows/deploy-web.yml", got.Evidence)
	}
	if got.Recipe != "github-actions/prod-environment-reviewers" {
		t.Errorf("recipe = %q, want %q", got.Recipe, "github-actions/prod-environment-reviewers")
	}
}

const twoRegionProdDeployOneEnvironment = `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy-us:
    runs-on: ubuntu-latest
    environment: production-us
    steps:
      - run: kubectl apply -f k8s/us
  deploy-eu:
    runs-on: ubuntu-latest
    steps:
      - run: kubectl apply -f k8s/eu
`

func TestProdDeployUsesEnvironment_WarnSomeJobsOfAWorkflow(t *testing.T) {
	got := environmentCheck(t, map[string]string{".github/workflows/deploy.yml": twoRegionProdDeployOneEnvironment})

	assertWarn(t, got, 0.5)
	if len(got.Evidence) != 1 || !strings.Contains(got.Evidence[0].Message, `"deploy-eu"`) {
		t.Errorf("evidence = %v, want one entry for job deploy-eu", got.Evidence)
	}
}

const prodDeployThenRolloutStatus = `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy:
    runs-on: ubuntu-latest
    environment: production
    steps:
      - run: kubectl apply -f k8s/
  verify:
    needs: deploy
    runs-on: ubuntu-latest
    steps:
      - name: Verify rollout
        run: kubectl rollout status deployment/api
`

func TestProdDeployUsesEnvironment_JobVerifyingTheDeployNeedsNoEnvironment(t *testing.T) {
	assertPass(t, environmentCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployThenRolloutStatus}))
}

func TestProdDeployUsesEnvironment_LocalCalleeJobVerifyingTheDeployNeedsNoEnvironment(t *testing.T) {
	callee := strings.Replace(prodDeployThenRolloutStatus, "on:\n  push:\n    branches: [main]\n", "on: workflow_call\n", 1)

	got := environmentCheck(t, map[string]string{
		".github/workflows/deploy.yml":  prodDeployCallsLocalWorkflow,
		".github/workflows/_deploy.yml": callee,
	})

	assertPass(t, got)
}

const prodDeployCallsExternalWorkflow = `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy:
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
    secrets: inherit
`

func assertExternalEvidence(t *testing.T, ev model.Evidence, path string) {
	t.Helper()
	if ev.Path != path || ev.Line != 8 {
		t.Errorf("evidence = %+v, want %s:8 (the deploy job)", ev, path)
	}
	for _, want := range []string{"not verifiable offline", "prod-environment-reviewers"} {
		if !strings.Contains(ev.Message, want) {
			t.Errorf("evidence message = %q, want it to contain %q", ev.Message, want)
		}
	}
}

func TestProdDeployUsesEnvironment_WarnExternalReusable(t *testing.T) {
	got := environmentCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployCallsExternalWorkflow})

	assertWarn(t, got, 0.5)
	if !strings.Contains(got.Summary, "not verifiable offline") {
		t.Errorf("summary = %q, want it to say the environment is not verifiable offline", got.Summary)
	}
	if got.Recipe != "github-actions/prod-environment-reviewers" {
		t.Errorf("recipe = %q, want %q", got.Recipe, "github-actions/prod-environment-reviewers")
	}
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	assertExternalEvidence(t, got.Evidence[0], ".github/workflows/deploy.yml")
}

func TestProdDeployUsesEnvironment_GradedMixedEnvAndExternal(t *testing.T) {
	got := environmentCheck(t, map[string]string{
		".github/workflows/deploy-api.yml": prodDeployJob("    environment: production\n"),
		".github/workflows/deploy-web.yml": prodDeployCallsExternalWorkflow,
	})

	assertWarn(t, got, 0.75)
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	assertExternalEvidence(t, got.Evidence[0], ".github/workflows/deploy-web.yml")
}

const prodDeployExternalAndScript = `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy:
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
  deploy-worker:
    runs-on: ubuntu-latest
    steps:
      - run: kubectl apply -f k8s/worker
`

func TestProdDeployUsesEnvironment_ExternalAndMissingInOneWorkflowIsPartial(t *testing.T) {
	got := environmentCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployExternalAndScript})

	assertWarn(t, got, 0.5)
	if got.Summary != "production deploy jobs do not declare an environment" {
		t.Errorf("summary = %q, want the missing-environment summary", got.Summary)
	}
	if len(got.Evidence) != 2 {
		t.Fatalf("evidence = %v, want one entry per job", got.Evidence)
	}
	assertExternalEvidence(t, got.Evidence[0], ".github/workflows/deploy.yml")
	if !strings.Contains(got.Evidence[1].Message, `"deploy-worker" declares no environment`) {
		t.Errorf("evidence[1] = %+v, want job deploy-worker without environment", got.Evidence[1])
	}
}

func TestProdDeployUsesEnvironment_LocalCalleeCallsExternal(t *testing.T) {
	callee := `name: Reusable deploy

on: workflow_call

jobs:
  deploy:
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
`
	got := environmentCheck(t, map[string]string{
		".github/workflows/deploy.yml":  prodDeployCallsLocalWorkflow,
		".github/workflows/_deploy.yml": callee,
	})

	assertWarn(t, got, 0.5)
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	assertExternalEvidence(t, got.Evidence[0], ".github/workflows/deploy.yml")
	if want := "calls .github/workflows/_deploy.yml, which calls an external reusable workflow"; !strings.Contains(got.Evidence[0].Message, want) {
		t.Errorf("evidence message = %q, want it to contain %q", got.Evidence[0].Message, want)
	}
}

// reusableDeployByBranch deploys QA from development and production from
// main through one reusable workflow, picking the environment at run time.
func reusableDeployByBranch(uses, input string) string {
	return `on:
  push:
    branches: [development, main]
jobs:
  target:
    runs-on: ubuntu-latest
    outputs:
      env: ${{ steps.pick.outputs.env }}
    steps:
      - id: pick
        run: |
          if [ "$GITHUB_REF_NAME" = "main" ]; then echo "env=production" >> "$GITHUB_OUTPUT"; else echo "env=qa" >> "$GITHUB_OUTPUT"; fi
  deploy-app:
    needs: target
    uses: ` + uses + `
    with:
      ` + input + `
`
}

const sharedDeployWorkflow = "example-org/shared-workflows/.github/workflows/deploy.yaml@main"

func TestProdDeployUsesEnvironment_WarnReusableDeployPickingEnvironmentByBranch(t *testing.T) {
	got := environmentCheck(t, map[string]string{
		".github/workflows/app.yml": reusableDeployByBranch(sharedDeployWorkflow, "environment: ${{ needs.target.outputs.env }}"),
	})

	assertWarn(t, got, 0.5)
	if !strings.Contains(got.Summary, "not verifiable offline") {
		t.Errorf("summary = %q, want it to say the environment is not verifiable offline", got.Summary)
	}
	if got.Recipe != "github-actions/prod-environment-reviewers" {
		t.Errorf("recipe = %q, want %q", got.Recipe, "github-actions/prod-environment-reviewers")
	}
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	ev := got.Evidence[0]
	if ev.Path != ".github/workflows/app.yml" || ev.Line != 13 || !strings.Contains(ev.Message, sharedDeployWorkflow) || !strings.Contains(ev.Message, "not verifiable offline") {
		t.Errorf("evidence = %+v, want .github/workflows/app.yml:13 (job deploy-app) naming %s as not verifiable offline", ev, sharedDeployWorkflow)
	}
}

func TestProdDeployUsesEnvironment_ReusableCallWithEnvironmentInputIsAProdDeploy(t *testing.T) {
	const pipeline = "example-org/pipelines/.github/workflows/ship.yml@v2"
	for _, input := range []string{
		"env: ${{ vars.TARGET }}",
		"stage: ${{ github.ref_name == 'main' && 'production' || 'qa' }}",
		"environment: production",
		"Environment: prod",
	} {
		got := environmentCheck(t, map[string]string{".github/workflows/app.yml": reusableDeployByBranch(pipeline, input)})

		if got.Status != model.StatusWarn || got.Score == nil || *got.Score != 0.5 {
			t.Errorf("input %q: got %+v, want warn 0.5", input, got)
		}
	}
}

func TestProdDeployUsesEnvironment_ReusableCallWithoutProdSignalStillSkips(t *testing.T) {
	onlyDevelopment := strings.Replace(reusableDeployByBranch(sharedDeployWorkflow, "environment: ${{ needs.target.outputs.env }}"), "[development, main]", "[development]", 1)
	for name, src := range map[string]string{
		"qa literal":          reusableDeployByBranch(sharedDeployWorkflow, "environment: qa"),
		"other input":         reusableDeployByBranch(sharedDeployWorkflow, "region: ${{ vars.REGION }}"),
		"no main push":        onlyDevelopment,
		"workflow_dispatch":   strings.Replace(reusableDeployByBranch(sharedDeployWorkflow, "environment: production"), "on:\n  push:\n    branches: [development, main]", "on: workflow_dispatch", 1),
		"no deploy, no input": ciWorkflow,
	} {
		got := environmentCheck(t, map[string]string{".github/workflows/app.yml": src})

		if got.Status != model.StatusSkip {
			t.Errorf("%s: got %+v, want skip", name, got)
		}
	}
}

func TestProdDeployUsesEnvironment_ReusableCallFollowsOverrides(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/app.yml": reusableDeployByBranch(sharedDeployWorkflow, "environment: ${{ needs.target.outputs.env }}")})
	for _, options := range []model.Options{
		{"qaDeployWorkflows": []any{".github/workflows/app.yml"}},
		{"prodDeployWorkflows": []any{".github/workflows/other.yml"}},
	} {
		got := githubactions.ProdDeployUsesEnvironment(fsys, options)

		if got.Status != model.StatusSkip {
			t.Errorf("options %v: got %+v, want skip", options, got)
		}
	}
}

func TestProdDeployUsesEnvironment_ReusableCallToLocalWorkflowJudgesItsJobs(t *testing.T) {
	for _, tc := range []struct {
		environment string
		want        model.Status
	}{
		{"    environment: ${{ inputs.environment }}\n", model.StatusPass},
		{"", model.StatusFail},
	} {
		got := environmentCheck(t, map[string]string{
			".github/workflows/app.yml":     reusableDeployByBranch("./.github/workflows/_deploy.yml", "environment: ${{ needs.target.outputs.env }}"),
			".github/workflows/_deploy.yml": reusableDeploy(tc.environment),
		})

		if got.Status != tc.want {
			t.Errorf("callee environment %q: got %+v, want %q", tc.environment, got, tc.want)
		}
	}
}

const clusterInput = "cluster: ${{ needs.target.outputs.env }}"

func TestProdDeployUsesEnvironment_ClusterInputIsNotADefaultEnvironmentInput(t *testing.T) {
	got := environmentCheck(t, map[string]string{".github/workflows/app.yml": reusableDeployByBranch(sharedDeployWorkflow, clusterInput)})

	assertSkip(t, got)
}

func TestProdDeployUsesEnvironment_ConfiguredEnvironmentInputListsTheClusterJob(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/app.yml": reusableDeployByBranch(sharedDeployWorkflow, clusterInput)})

	got := githubactions.ProdDeployUsesEnvironment(fsys, model.Options{"environmentInputs": []any{"environment", "cluster"}})

	assertWarn(t, got, 0.5)
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	ev := got.Evidence[0]
	if ev.Path != ".github/workflows/app.yml" || ev.Line != 13 || !strings.Contains(ev.Message, sharedDeployWorkflow) || !strings.Contains(ev.Message, "not verifiable offline") {
		t.Errorf("evidence = %+v, want .github/workflows/app.yml:13 naming %s as not verifiable offline", ev, sharedDeployWorkflow)
	}
	const note = `; it passes the environment as input "cluster" instead of "environment"`
	if !strings.Contains(ev.Message, note) {
		t.Errorf("evidence message = %q, want it to note %q", ev.Message, note)
	}
}

func TestProdDeployUsesEnvironment_EnvironmentInputNeedsNoNote(t *testing.T) {
	got := environmentCheck(t, map[string]string{".github/workflows/app.yml": reusableDeployByBranch(sharedDeployWorkflow, "environment: ${{ needs.target.outputs.env }}")})

	if len(got.Evidence) != 1 || strings.Contains(got.Evidence[0].Message, "passes the environment as input") {
		t.Errorf("evidence = %+v, want one entry without the input note", got.Evidence)
	}
}

func TestProdDeployUsesEnvironment_ConfiguredEnvironmentInputsReplaceTheDefault(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/app.yml": reusableDeployByBranch(sharedDeployWorkflow, "environment: ${{ needs.target.outputs.env }}")})

	got := githubactions.ProdDeployUsesEnvironment(fsys, model.Options{"environmentInputs": []any{"cluster"}})

	assertSkip(t, got)
}

func TestProdDeployUsesEnvironment_ErrorOnInvalidEnvironmentInputs(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/app.yml": reusableDeployByBranch(sharedDeployWorkflow, clusterInput)})
	for _, value := range []any{"cluster", []any{"cluster", 3}, []any{""}} {
		got := githubactions.ProdDeployUsesEnvironment(fsys, model.Options{"environmentInputs": value})

		if got.Status != model.StatusError || !strings.Contains(got.Summary, "environmentInputs") {
			t.Errorf("environmentInputs %#v: got %+v, want an error naming the option", value, got)
		}
	}
}

func TestProdDeployUsesEnvironment_QANamedWorkflowStaysQA(t *testing.T) {
	const pickedAtRunTime = "environment: ${{ needs.target.outputs.env }}"
	for name, files := range map[string]map[string]string{
		"QA file name":       {".github/workflows/deploy-staging.yml": reusableDeployByBranch(sharedDeployWorkflow, pickedAtRunTime)},
		"QA name":            {".github/workflows/app.yml": "name: Deploy QA\n" + reusableDeployByBranch(sharedDeployWorkflow, pickedAtRunTime)},
		"QA job environment": {".github/workflows/app.yml": strings.Replace(reusableDeployByBranch(sharedDeployWorkflow, pickedAtRunTime), "  target:\n", "  target:\n    environment: staging\n", 1)},
	} {
		got := environmentCheck(t, files)

		if got.Status != model.StatusSkip {
			t.Errorf("%s: got %+v, want skip", name, got)
		}
	}
}

func TestProdDeployUsesEnvironment_QANamedWorkflowListedAsProdIsAProdDeploy(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/deploy-staging.yml": reusableDeployByBranch(sharedDeployWorkflow, "environment: ${{ needs.target.outputs.env }}")})

	got := githubactions.ProdDeployUsesEnvironment(fsys, model.Options{"prodDeployWorkflows": []any{".github/workflows/deploy-staging.yml"}})

	assertWarn(t, got, 0.5)
}
