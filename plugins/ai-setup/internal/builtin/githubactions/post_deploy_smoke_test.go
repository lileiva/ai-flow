package githubactions_test

import (
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/githubactions"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const prodDeployThenInspect = `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy:
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
    secrets: inherit
  inspect:
    needs: deploy
    runs-on: ubuntu-latest
    steps:
      - run: kubectl get ingress -n app
`

func smokeCheck(t *testing.T, workflows map[string]string) model.Result {
	t.Helper()
	return githubactions.PostDeploySmoke(repo(workflows), model.Options{})
}

func TestPostDeploySmoke_FailInspectOnly(t *testing.T) {
	got := smokeCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployThenInspect})

	assertFail(t, got)
	if got.Score == nil || *got.Score != 0 {
		t.Errorf("score = %v, want 0", got.Score)
	}
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	if ev := got.Evidence[0]; ev.Path != ".github/workflows/deploy.yml" || ev.Line != 3 || ev.Message == "" {
		t.Errorf("evidence[0] = %+v, want .github/workflows/deploy.yml:3 with a message", ev)
	}
}

const prodDeployThenSmokeJob = `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy:
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
    secrets: inherit
  smoke:
    needs: deploy
    runs-on: ubuntu-latest
    steps:
      - name: Smoke test
        run: npm run e2e -- --base-url https://app.example.com
`

func TestPostDeploySmoke_PassSmokeJob(t *testing.T) {
	got := smokeCheck(t, map[string]string{
		".github/workflows/ci.yml":     ciWorkflow,
		".github/workflows/deploy.yml": prodDeployThenSmokeJob,
	})

	assertPass(t, got)
	if len(got.Evidence) != 0 || got.Summary != "" {
		t.Errorf("summary %q, evidence %v, want neither", got.Summary, got.Evidence)
	}
}

func stagingDeployThen(run string) string {
	return `name: Deploy staging

on:
  push:
    branches: [development]

jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - run: kubectl apply -f k8s/
  probe:
    needs: deploy
    runs-on: ubuntu-latest
    steps:
      - run: ` + run + "\n"
}

func TestPostDeploySmoke_PassCurlFailHealth(t *testing.T) {
	for _, run := range []string{
		"curl -f https://staging.example.com/health",
		"curl --fail https://staging.example.com/api/version",
		"curl -sSf --retry 5 https://staging.example.com/ready",
	} {
		t.Run(run, func(t *testing.T) {
			assertPass(t, smokeCheck(t, map[string]string{".github/workflows/deploy-staging.yml": stagingDeployThen(run)}))
		})
	}
}

func TestPostDeploySmoke_FailCurlWithoutFail(t *testing.T) {
	for _, run := range []string{
		"curl https://staging.example.com/health",
		"curl -o status.json https://staging.example.com/health",
		"curl --form-string a=b https://staging.example.com/health",
		"curl -f https://staging.example.com/",
	} {
		t.Run(run, func(t *testing.T) {
			assertFail(t, smokeCheck(t, map[string]string{".github/workflows/deploy-staging.yml": stagingDeployThen(run)}))
		})
	}
}

const prodDeployAlone = `name: Deploy production

on:
  push:
    branches: [main]

jobs:
  deploy:
    uses: example-org/reusable-workflows/.github/workflows/deploy.yml@main
    secrets: inherit
`

func smokeAfter(workflow, types string) string {
	return `name: Smoke tests

on:
  workflow_run:
    workflows: [` + workflow + `]` + types + `

jobs:
  smoke:
    runs-on: ubuntu-latest
    steps:
      - run: curl -fsS https://app.example.com/health
`
}

func TestPostDeploySmoke_PassSeparateWorkflowRun(t *testing.T) {
	for name, types := range map[string]string{
		"types omitted":   "",
		"types completed": "\n    types: [completed]",
	} {
		t.Run(name, func(t *testing.T) {
			assertPass(t, smokeCheck(t, map[string]string{
				".github/workflows/deploy-prod.yml": prodDeployAlone,
				".github/workflows/smoke.yml":       smokeAfter("Deploy production", types),
			}))
		})
	}
}

func TestPostDeploySmoke_FailSeparateWorkflowNotAfterDeploy(t *testing.T) {
	for name, smoke := range map[string]string{
		"after another workflow": smokeAfter("CI", ""),
		"only when requested":    smokeAfter("Deploy production", "\n    types: [requested]"),
	} {
		t.Run(name, func(t *testing.T) {
			assertFail(t, smokeCheck(t, map[string]string{
				".github/workflows/deploy-prod.yml": prodDeployAlone,
				".github/workflows/smoke.yml":       smoke,
			}))
		})
	}
}

func TestPostDeploySmoke_WarnPartial(t *testing.T) {
	got := smokeCheck(t, map[string]string{
		".github/workflows/deploy-prod.yml":    prodDeployThenSmokeJob,
		".github/workflows/deploy-staging.yml": stagingDeployThen("kubectl get pods"),
	})

	assertWarn(t, got, 0.5)
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
	if len(got.Evidence) != 1 || got.Evidence[0].Path != ".github/workflows/deploy-staging.yml" {
		t.Errorf("evidence = %v, want one entry for .github/workflows/deploy-staging.yml", got.Evidence)
	}
}

const twoRegionDeploySmokingOne = `name: Deploy production

on:
  push:
    branches: [main]

jobs:
  deploy-us:
    runs-on: ubuntu-latest
    steps:
      - run: helm upgrade app ./chart --kube-context us
  deploy-eu:
    runs-on: ubuntu-latest
    steps:
      - run: helm upgrade app ./chart --kube-context eu
  smoke-us:
    needs: deploy-us
    runs-on: ubuntu-latest
    steps:
      - run: curl -f https://us.example.com/health
`

func TestPostDeploySmoke_GradedPartialWorkflow(t *testing.T) {
	got := smokeCheck(t, map[string]string{
		".github/workflows/deploy-prod.yml":    twoRegionDeploySmokingOne,
		".github/workflows/deploy-staging.yml": stagingDeployThen("curl -f https://staging.example.com/health"),
	})

	assertWarn(t, got, 0.75)
	if len(got.Evidence) != 1 || got.Evidence[0].Path != ".github/workflows/deploy-prod.yml" || !strings.Contains(got.Evidence[0].Message, `"deploy-eu"`) {
		t.Errorf("evidence = %v, want one entry for .github/workflows/deploy-prod.yml naming deploy-eu", got.Evidence)
	}
}

func TestPostDeploySmoke_SkipNoDeploys(t *testing.T) {
	assertSkip(t, smokeCheck(t, map[string]string{".github/workflows/ci.yml": ciWorkflow}))
}

func TestPostDeploySmoke_ErrorOnUnparseableWorkflow(t *testing.T) {
	got := smokeCheck(t, map[string]string{".github/workflows/broken.yml": "on: [push\n"})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, ".github/workflows/broken.yml") {
		t.Errorf("summary = %q, want it to name the workflow", got.Summary)
	}
}

func TestPostDeploySmoke_UnclassifiedNotScored(t *testing.T) {
	got := smokeCheck(t, map[string]string{
		".github/workflows/deploy.yml":      deployOnAnyPush,
		".github/workflows/deploy-prod.yml": prodDeployThenSmokeJob,
	})

	assertPass(t, got)
	assertUnclassifiedEvidence(t, got, ".github/workflows/deploy.yml")

	onlyUnclassified := smokeCheck(t, map[string]string{".github/workflows/deploy.yml": deployOnAnyPush})

	assertSkip(t, onlyUnclassified)
	assertUnclassifiedEvidence(t, onlyUnclassified, ".github/workflows/deploy.yml")
}

func TestPostDeploySmoke_OverrideDeployWorkflows(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/ship.yml": shipOnPush})
	options := model.Options{"prodDeployWorkflows": []any{".github/workflows/ship.yml"}}

	got := githubactions.PostDeploySmoke(fsys, options)

	assertFail(t, got)
	if len(got.Evidence) != 1 || got.Evidence[0].Path != ".github/workflows/ship.yml" {
		t.Errorf("evidence = %v, want one entry for .github/workflows/ship.yml", got.Evidence)
	}
}

func TestPostDeploySmoke_ErrorOnInvalidOverride(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/deploy-prod.yml": prodDeployThenSmokeJob})

	got := githubactions.PostDeploySmoke(fsys, model.Options{"qaDeployWorkflows": ".github/workflows/deploy-prod.yml"})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, "qaDeployWorkflows") {
		t.Errorf("summary = %q, want it to name the option", got.Summary)
	}
}

func prodDeployScriptThenSmoke(smokeRun string) string {
	return `name: Deploy production

on:
  push:
    branches: [main]

jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - run: ./scripts/deploy.sh
  smoke:
    needs: deploy
    runs-on: ubuntu-latest
    steps:
      - run: ` + smokeRun + "\n"
}

func TestPostDeploySmoke_SmokeJobIsNotADeployJob(t *testing.T) {
	for _, run := range []string{
		"curl -f https://app.example.com/health",
		"kubectl rollout status deploy/app && curl -f https://app.example.com/health",
	} {
		t.Run(run, func(t *testing.T) {
			assertPass(t, smokeCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployScriptThenSmoke(run)}))
		})
	}
}

// smokeAfterReusableDeploy is reusableDeployByBranch calling a reusable
// workflow whose name says nothing of a deploy, followed by a smoke job.
func smokeAfterReusableDeploy(input string) string {
	return reusableDeployByBranch("example-org/shared-workflows/.github/workflows/ship.yml@v2", input) + `  smoke:
    needs: deploy-app
    runs-on: ubuntu-latest
    steps:
      - run: npm run smoke
`
}

func TestPostDeploySmoke_SeesReusableProdDeploy(t *testing.T) {
	const shipWorkflow = "example-org/shared-workflows/.github/workflows/ship.yml@v2"
	for _, tc := range []struct {
		name    string
		src     string
		options model.Options
		want    model.Status
	}{
		{"environment input, no smoke", reusableDeployByBranch(shipWorkflow, "environment: ${{ needs.target.outputs.env }}"), model.Options{}, model.StatusFail},
		{"environment input, smoke job", smokeAfterReusableDeploy("environment: ${{ needs.target.outputs.env }}"), model.Options{}, model.StatusPass},
		{"configured cluster input, no smoke", reusableDeployByBranch(shipWorkflow, clusterInput), model.Options{"environmentInputs": []any{"cluster"}}, model.StatusFail},
		{"cluster input by default", reusableDeployByBranch(shipWorkflow, clusterInput), model.Options{}, model.StatusSkip},
	} {
		got := githubactions.PostDeploySmoke(repo(map[string]string{".github/workflows/app.yml": tc.src}), tc.options)

		if got.Status != tc.want {
			t.Errorf("%s: got %+v, want %q", tc.name, got, tc.want)
		}
	}
}

func TestPostDeploySmoke_ErrorOnInvalidEnvironmentInputs(t *testing.T) {
	got := githubactions.PostDeploySmoke(repo(map[string]string{".github/workflows/deploy.yml": prodDeployThenSmokeJob}), model.Options{"environmentInputs": "cluster"})

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "environmentInputs") {
		t.Errorf("got %+v, want an error naming environmentInputs", got)
	}
}
