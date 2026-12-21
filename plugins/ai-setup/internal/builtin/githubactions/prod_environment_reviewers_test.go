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

const environmentsEndpoint = "api repos/example-org/app/environments/"

func environmentAnswer(name, protectionRules string) string {
	return ghAnswer(environmentsEndpoint+name, 0, "", fmt.Sprintf(`{"name": %q, "protection_rules": %s}`, name, protectionRules))
}

func withReviewers(name string) string {
	return environmentAnswer(name, `[{"id": 1, "type": "required_reviewers", "reviewers": [{"type": "Team", "reviewer": {"slug": "ops"}}]}]`)
}

func withoutReviewers(name string) string {
	return environmentAnswer(name, `[{"id": 2, "type": "wait_timer", "wait_timer": 5}]`)
}

func environmentNotFound(name string) string {
	return ghAnswer(environmentsEndpoint+name, 1, "gh: Not Found (HTTP 404)", `{"message": "Not Found", "status": "404"}`)
}

func productionDeploy() map[string]string {
	return map[string]string{".github/workflows/deploy.yml": prodDeployJob("    environment: production\n")}
}

func TestReviewers_FailNoReviewers(t *testing.T) {
	got, _ := reviewersCheck(t, productionDeploy(), model.Options{}, ghStub(authOK, repoView, withoutReviewers("production")))

	assertFail(t, got)
	assertReviewersEvidence(t, got, ".github/workflows/deploy.yml", 8, `environment "production" requires no reviewers`)
	if got.Recipe != "github-actions/prod-environment-reviewers" {
		t.Errorf("recipe = %q, want github-actions/prod-environment-reviewers", got.Recipe)
	}
}

func assertReviewersEvidence(t *testing.T, got model.Result, path string, line int, message string) {
	t.Helper()
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	if ev := got.Evidence[0]; ev.Path != path || ev.Line != line || !strings.Contains(ev.Message, message) {
		t.Errorf("evidence = %s:%d %q, want %s:%d containing %q", ev.Path, ev.Line, ev.Message, path, line, message)
	}
}

func TestReviewers_PassRequiredReviewers(t *testing.T) {
	got, _ := reviewersCheck(t, productionDeploy(), model.Options{}, ghStub(authOK, repoView, withReviewers("production")))

	assertPass(t, got)
	if len(got.Evidence) != 0 || got.Summary != "" || got.Recipe != "" {
		t.Errorf("summary %q, recipe %q, evidence %v, want none", got.Summary, got.Recipe, got.Evidence)
	}
}

func TestReviewers_FailRequiredReviewersRuleWithoutReviewers(t *testing.T) {
	stub := ghStub(authOK, repoView, environmentAnswer("production", `[{"id": 1, "type": "required_reviewers", "reviewers": []}]`))

	got, _ := reviewersCheck(t, productionDeploy(), model.Options{}, stub)

	assertFail(t, got)
}

func TestReviewers_WarnSomeEnvironments(t *testing.T) {
	workflows := map[string]string{
		".github/workflows/deploy-eu.yml": prodDeployJob("    environment: production-eu\n"),
		".github/workflows/deploy-us.yml": prodDeployJob("    environment: production-us\n"),
	}
	stub := ghStub(authOK, repoView, withReviewers("production-eu"), withoutReviewers("production-us"))

	got, _ := reviewersCheck(t, workflows, model.Options{}, stub)

	assertWarn(t, got, 0.5)
	assertReviewersEvidence(t, got, ".github/workflows/deploy-us.yml", 8, `environment "production-us" requires no reviewers`)
}

func TestReviewers_Fail404(t *testing.T) {
	got, _ := reviewersCheck(t, productionDeploy(), model.Options{}, ghStub(authOK, repoView, environmentNotFound("production")))

	assertFail(t, got)
	assertReviewersEvidence(t, got, ".github/workflows/deploy.yml", 8, `environment "production" does not exist`)
}

func assertGhError(t *testing.T, got model.Result, call, said string) {
	t.Helper()
	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q (evidence %v)", got.Status, model.StatusError, got.Evidence)
	}
	if got.Score != nil || !strings.Contains(got.Summary, call) {
		t.Errorf("score %v, summary %q, want nil score and a summary naming %q", got.Score, got.Summary, call)
	}
	if len(got.Evidence) != 1 || got.Evidence[0].Path != "." || !strings.Contains(got.Evidence[0].Message, said) {
		t.Errorf("evidence = %v, want one entry at . containing %q", got.Evidence, said)
	}
}

func TestReviewers_ErrorOnAPI500(t *testing.T) {
	stub := ghStub(authOK, repoView, ghAnswer(environmentsEndpoint+"production", 1, "gh: Server Error (HTTP 500)", "{}"))

	got, _ := reviewersCheck(t, productionDeploy(), model.Options{}, stub)

	assertGhError(t, got, "repos/example-org/app/environments/production", "HTTP 500")
}

func TestReviewers_ErrorWhenRepoViewFails(t *testing.T) {
	stub := ghStub(authOK, ghAnswer("repo view --json nameWithOwner", 1, "none of the git remotes point to a known GitHub host", "{}"))

	got, calls := reviewersCheck(t, productionDeploy(), model.Options{}, stub)

	assertGhError(t, got, "repo view", "none of the git remotes")
	if len(calls) != 2 {
		t.Errorf("gh calls = %q, want auth status and repo view only", calls)
	}
}

func TestReviewers_ErrorWithoutStderrNamesExitStatus(t *testing.T) {
	stub := ghStub(authOK, repoView, ghAnswer(environmentsEndpoint+"production", 4, "", "{}"))

	got, _ := reviewersCheck(t, productionDeploy(), model.Options{}, stub)

	assertGhError(t, got, "environments/production", "exit status 4")
}

func TestReviewers_ErrorOnUnparseableRepoView(t *testing.T) {
	stub := ghStub(authOK, ghAnswer("repo view --json nameWithOwner", 0, "", `"not an object"`))

	got, _ := reviewersCheck(t, productionDeploy(), model.Options{}, stub)

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "repo view") {
		t.Errorf("status %q, summary %q, want error naming gh repo view", got.Status, got.Summary)
	}
}

func TestReviewers_ErrorOnRepoViewWithoutName(t *testing.T) {
	stub := ghStub(authOK, ghAnswer("repo view --json nameWithOwner", 0, "", "{}"))

	got, _ := reviewersCheck(t, productionDeploy(), model.Options{}, stub)

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "nameWithOwner") {
		t.Errorf("status %q, summary %q, want error naming nameWithOwner", got.Status, got.Summary)
	}
}

func TestReviewers_ErrorOnUnparseableEnvironment(t *testing.T) {
	stub := ghStub(authOK, repoView, ghAnswer(environmentsEndpoint+"production", 0, "", `["not", "an", "environment"]`))

	got, _ := reviewersCheck(t, productionDeploy(), model.Options{}, stub)

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "environments/production") {
		t.Errorf("status %q, summary %q, want error naming the environment call", got.Status, got.Summary)
	}
}

func TestReviewers_ErrorOnUnreadableWorkflow(t *testing.T) {
	got, calls := reviewersCheck(t, map[string]string{".github/workflows/deploy.yml": "jobs: ["}, model.Options{}, ghStub(authOK, repoView))

	if got.Status != model.StatusError || !strings.Contains(got.Summary, ".github/workflows/deploy.yml") {
		t.Errorf("status %q, summary %q, want error naming the workflow", got.Status, got.Summary)
	}
	if len(calls) != 0 {
		t.Errorf("gh calls = %q, want none before the workflows are read", calls)
	}
}

func environmentCalls(calls []string) []string {
	var queried []string
	for _, call := range calls {
		if name, ok := strings.CutPrefix(call, environmentsEndpoint); ok {
			queried = append(queried, name)
		}
	}
	return queried
}

func TestReviewers_EnvironmentsFromWorkflowsPlusOptions(t *testing.T) {
	options := model.Options{"prodEnvironments": []any{"production", "production-eu"}}
	stub := ghStub(authOK, repoView, withReviewers("production"), withoutReviewers("production-eu"))

	got, calls := reviewersCheck(t, productionDeploy(), options, stub)

	if queried := environmentCalls(calls); !slices.Equal(queried, []string{"production", "production-eu"}) {
		t.Errorf("queried environments = %q, want production then production-eu, once each", queried)
	}
	assertWarn(t, got, 0.5)
	assertReviewersEvidence(t, got, ".", 0, `environment "production-eu" requires no reviewers`)
}

func TestReviewers_ErrorOnInvalidProdEnvironmentsOption(t *testing.T) {
	for _, value := range []any{"production", []any{"production", 3}} {
		got, calls := reviewersCheck(t, productionDeploy(), model.Options{"prodEnvironments": value}, ghStub(authOK, repoView))

		if got.Status != model.StatusError || !strings.Contains(got.Summary, "prodEnvironments") {
			t.Errorf("prodEnvironments %v: status %q, summary %q, want error naming the option", value, got.Status, got.Summary)
		}
		if len(calls) != 0 {
			t.Errorf("prodEnvironments %v: gh calls = %q, want none", value, calls)
		}
	}
}

func TestReviewers_ErrorOnInvalidOverride(t *testing.T) {
	got, _ := reviewersCheck(t, productionDeploy(), model.Options{"prodDeployWorkflows": "deploy.yml"}, ghStub(authOK, repoView))

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "prodDeployWorkflows") {
		t.Errorf("status %q, summary %q, want error naming the option", got.Status, got.Summary)
	}
}

func TestReviewers_OverrideProdDeployWorkflows(t *testing.T) {
	ship := `name: Ship

on: push

jobs:
  ship:
    runs-on: ubuntu-latest
    environment: live-eu
    steps:
      - run: ./ship.sh
`
	options := model.Options{"prodDeployWorkflows": []any{".github/workflows/ship.yml"}}

	_, calls := reviewersCheck(t, map[string]string{".github/workflows/ship.yml": ship}, options, ghStub(authOK, repoView, withReviewers("live-eu")))

	if queried := environmentCalls(calls); !slices.Equal(queried, []string{"live-eu"}) {
		t.Errorf("queried environments = %q, want live-eu from the overridden workflow", queried)
	}
}

func TestReviewers_LocalCalleeEnvironment(t *testing.T) {
	workflows := map[string]string{
		".github/workflows/deploy.yml":  prodDeployCallsLocalWorkflow,
		".github/workflows/_deploy.yml": reusableDeploy("    environment: production\n"),
	}

	got, _ := reviewersCheck(t, workflows, model.Options{}, ghStub(authOK, repoView, withoutReviewers("production")))

	assertFail(t, got)
	assertReviewersEvidence(t, got, ".github/workflows/_deploy.yml", 6, `environment "production" requires no reviewers`)
}

func TestReviewers_LocalCalleeCycleTerminates(t *testing.T) {
	loop := `name: Deploy

on:
  push:
    branches: [main]

jobs:
  deploy:
    uses: ./.github/workflows/deploy.yml
`
	got, calls := reviewersCheck(t, map[string]string{".github/workflows/deploy.yml": loop}, model.Options{}, ghStub(authOK, repoView, withReviewers("production"), environmentNotFound("prod")))

	assertPass(t, got)
	if queried := environmentCalls(calls); !slices.Equal(queried, []string{"production", "prod"}) {
		t.Errorf("queried environments = %q, want the defaults", queried)
	}
}

func TestReviewers_DefaultEnvironmentsWhenNoneDeclared(t *testing.T) {
	stub := ghStub(authOK, repoView, withReviewers("production"), environmentNotFound("prod"))

	got, calls := reviewersCheck(t, map[string]string{".github/workflows/ci.yml": ciWorkflow}, model.Options{}, stub)

	if queried := environmentCalls(calls); !slices.Equal(queried, []string{"production", "prod"}) {
		t.Errorf("queried environments = %q, want production and prod", queried)
	}
	assertPass(t, got)
}

func TestReviewers_FailWhenNoDefaultEnvironmentExists(t *testing.T) {
	stub := ghStub(authOK, repoView, environmentNotFound("production"), environmentNotFound("prod"))

	got, _ := reviewersCheck(t, map[string]string{".github/workflows/deploy.yml": prodDeployJob("")}, model.Options{}, stub)

	assertFail(t, got)
	assertReviewersEvidence(t, got, ".", 0, `no environment named "production" or "prod"`)
}

func TestReviewers_ExpressionEnvironmentNotQueried(t *testing.T) {
	workflows := map[string]string{".github/workflows/deploy.yml": prodDeployJob("    environment: ${{ inputs.target }}\n")}
	stub := ghStub(authOK, repoView, withReviewers("production"), withReviewers("prod"))

	_, calls := reviewersCheck(t, workflows, model.Options{}, stub)

	if queried := environmentCalls(calls); !slices.Equal(queried, []string{"production", "prod"}) {
		t.Errorf("queried environments = %q, want the defaults instead of the expression", queried)
	}
}

func TestReviewers_OnlyGETRequests(t *testing.T) {
	workflows := map[string]string{
		".github/workflows/deploy-eu.yml": prodDeployJob("    environment: production-eu\n"),
		".github/workflows/deploy-us.yml": prodDeployJob("    environment: production-us\n"),
	}
	stub := ghStub(authOK, repoView, withReviewers("production-eu"), environmentNotFound("production-us"))

	_, calls := reviewersCheck(t, workflows, model.Options{}, stub)

	if len(calls) != 4 {
		t.Fatalf("gh calls = %q, want auth status, repo view and two environment reads", calls)
	}
	for _, call := range calls {
		for _, write := range []string{"-X", "--method", "-f", "-F", "--field", "--raw-field", "--input"} {
			if slices.Contains(strings.Fields(call), write) {
				t.Errorf("gh call %q has %s, want only GET requests", call, write)
			}
		}
	}
}

func TestReviewers_QADeployEnvironmentNotQueried(t *testing.T) {
	workflows := map[string]string{
		".github/workflows/deploy.yml":         prodDeployJob("    environment: production\n"),
		".github/workflows/deploy-staging.yml": strings.Replace(prodDeployJob("    environment: staging\n"), "[main]", "[development]", 1),
	}

	_, calls := reviewersCheck(t, workflows, model.Options{}, ghStub(authOK, repoView, withReviewers("production")))

	if queried := environmentCalls(calls); !slices.Equal(queried, []string{"production"}) {
		t.Errorf("queried environments = %q, want only the production deploy's", queried)
	}
}

// reusableProdDeployToLive calls a repository workflow, picking the
// environment at run time through input, whose deploy job declares the
// environment live.
func reusableProdDeployToLive(input string) map[string]string {
	return map[string]string{
		".github/workflows/app.yml":   reusableDeployByBranch("./.github/workflows/_ship.yml", input),
		".github/workflows/_ship.yml": reusableDeploy("    environment: live\n"),
	}
}

func TestReviewers_SeeReusableProdDeploy(t *testing.T) {
	for _, tc := range []struct {
		input   string
		options model.Options
	}{
		{"environment: ${{ needs.target.outputs.env }}", model.Options{}},
		{clusterInput, model.Options{"environmentInputs": []any{"environment", "cluster"}}},
	} {
		got, calls := reviewersCheck(t, reusableProdDeployToLive(tc.input), tc.options, ghStub(authOK, repoView, withReviewers("live")))

		if queried := environmentCalls(calls); !slices.Equal(queried, []string{"live"}) {
			t.Errorf("input %q: queried environments = %q, want live, which the called workflow declares", tc.input, queried)
		}
		assertPass(t, got)
	}
}

func TestReviewers_ErrorOnInvalidEnvironmentInputsOption(t *testing.T) {
	got, calls := reviewersCheck(t, productionDeploy(), model.Options{"environmentInputs": []any{""}}, ghStub(authOK, repoView))

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "environmentInputs") {
		t.Errorf("status %q, summary %q, want error naming the option", got.Status, got.Summary)
	}
	if len(calls) != 0 {
		t.Errorf("gh calls = %q, want none", calls)
	}
}

func TestReviewers_LiteralEnvironmentInputOfExternalCallIsQueried(t *testing.T) {
	for _, tc := range []struct {
		input   string
		options model.Options
		name    string
	}{
		{"environment: production", model.Options{}, "production"},
		{"cluster: blue", model.Options{"environmentInputs": []any{"environment", "cluster"}, "prodEnvironments": []any{"blue"}}, "blue"},
	} {
		workflows := map[string]string{".github/workflows/app.yml": reusableDeployByBranch(sharedDeployWorkflow, tc.input)}

		got, calls := reviewersCheck(t, workflows, tc.options, ghStub(authOK, repoView, withoutReviewers(tc.name)))

		if queried := environmentCalls(calls); !slices.Equal(queried, []string{tc.name}) {
			t.Errorf("input %q: queried environments = %q, want only %s, which the call passes", tc.input, queried, tc.name)
		}
		assertFail(t, got)
		assertReviewersEvidence(t, got, ".github/workflows/app.yml", 13, fmt.Sprintf("environment %q requires no reviewers", tc.name))
	}
}

func TestReviewers_ExpressionEnvironmentInputOfExternalCallNotQueried(t *testing.T) {
	workflows := map[string]string{".github/workflows/app.yml": reusableDeployByBranch(sharedDeployWorkflow, "environment: ${{ needs.target.outputs.env }}")}
	stub := ghStub(authOK, repoView, withReviewers("production"), withReviewers("prod"))

	_, calls := reviewersCheck(t, workflows, model.Options{}, stub)

	if queried := environmentCalls(calls); !slices.Equal(queried, []string{"production", "prod"}) {
		t.Errorf("queried environments = %q, want the defaults instead of the expression", queried)
	}
}
