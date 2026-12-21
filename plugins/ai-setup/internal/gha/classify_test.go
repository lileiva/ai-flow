package gha_test

import (
	"slices"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
)

func triggered(wf gha.Workflow, events ...string) gha.Workflow {
	wf.On.Events = events
	return wf
}

func running(file, run string) gha.Workflow {
	wf := workflowAt(file)
	wf.Jobs = []gha.Job{{ID: "build", Steps: []gha.Step{{Run: "npm ci"}}}, {ID: "ship", Steps: []gha.Step{{Run: run}}}}
	return wf
}

func TestIsDeploy(t *testing.T) {
	callsDeploy := workflowAt("staging.yml")
	callsDeploy.Jobs = []gha.Job{
		{ID: "lint"},
		{ID: "ship", Uses: "example-org/reusable-workflows/.github/workflows/deploy.yml@main"},
	}
	tests := []struct {
		name string
		wf   gha.Workflow
		want bool
	}{
		{"file name deploy", triggered(workflowAt("deploy-api.yml"), "push"), true},
		{"file name release", triggered(workflowAt("release.yml"), "release"), true},
		{"workflow name rollout", triggered(named("cd.yml", "Rollout API"), "push"), true},
		{"workflow name publish", triggered(named("cd.yml", "Publish package"), "push"), true},
		{"job uses a deploy workflow", triggered(callsDeploy, "push"), true},
		{"kubectl apply", triggered(running("cd.yml", "kubectl apply -f k8s/"), "push"), true},
		{"kubectl set image", triggered(running("cd.yml", "kubectl set image deployment/api api=img:1"), "push"), true},
		{"kubectl rollout", triggered(running("cd.yml", "kubectl rollout restart deployment/api"), "push"), true},
		{"helm upgrade", triggered(running("cd.yml", "helm upgrade --install api ./chart"), "push"), true},
		{"helm install", triggered(running("cd.yml", "helm install api ./chart"), "push"), true},
		{"terraform apply", triggered(running("cd.yml", "terraform apply -auto-approve"), "push"), true},
		{"serverless deploy", triggered(running("cd.yml", "npx serverless deploy --stage dev"), "push"), true},
		{"sam deploy", triggered(running("cd.yml", "sam deploy --no-confirm-changeset"), "push"), true},
		{"cdk deploy", triggered(running("cd.yml", "npx cdk deploy --all"), "push"), true},
		{"fly deploy", triggered(running("cd.yml", "fly deploy --remote-only"), "push"), true},
		{"vercel prod", triggered(running("cd.yml", "vercel deploy --prod"), "push"), true},
		{"gcloud deploy", triggered(running("cd.yml", "gcloud run deploy api --image img"), "push"), true},
		{"aws ecs update-service", triggered(running("cd.yml", "aws ecs update-service --cluster c --service s"), "push"), true},
		{"docker push", triggered(running("cd.yml", "docker push example/api:1"), "push"), true},
		{"workflow_run counts", triggered(workflowAt("deploy.yml"), "workflow_run"), true},
		{"schedule counts", triggered(workflowAt("deploy.yml"), "schedule"), true},
		{"dispatch next to push counts", triggered(workflowAt("deploy.yml"), "workflow_dispatch", "push"), true},
		{"only workflow_dispatch is ignored", triggered(workflowAt("deploy.yml"), "workflow_dispatch"), false},
		{"only workflow_call is ignored", triggered(workflowAt("deploy.yml"), "workflow_call"), false},
		{"pull_request is not automatic", triggered(workflowAt("deploy.yml"), "pull_request"), false},
		{"no deploy signal", triggered(named("ci.yml", "CI"), "push"), false},
		{"docker build is not a deploy", triggered(running("ci.yml", "docker build -t api ."), "push"), false},
		{"vercel without prod is not a deploy", triggered(running("ci.yml", "vercel build"), "push"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gha.IsDeploy(tt.wf); got != tt.want {
				t.Errorf("IsDeploy(%s) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func workflowAt(name string) gha.Workflow {
	return gha.Workflow{Path: ".github/workflows/" + name}
}

func pushTo(name string, branches ...string) gha.Workflow {
	wf := workflowAt(name)
	wf.On = gha.On{Events: []string{"push"}, PushBranches: branches}
	return wf
}

func named(file, name string) gha.Workflow {
	wf := workflowAt(file)
	wf.Name = name
	return wf
}

func withEnvironment(file, environment string) gha.Workflow {
	wf := workflowAt(file)
	wf.Jobs = []gha.Job{{ID: "build"}, {ID: "ship", Environment: environment}}
	return wf
}

func TestClassify(t *testing.T) {
	const listed = ".github/workflows/deploy.yml"
	tests := []struct {
		name      string
		wf        gha.Workflow
		overrides gha.Overrides
		want      gha.Class
	}{
		{"prod by file name", workflowAt("deploy-prod.yml"), gha.Overrides{}, gha.ClassProd},
		{"prod by workflow name", named("deploy.yml", "Deploy production"), gha.Overrides{}, gha.ClassProd},
		{"prod by environment prd", withEnvironment("deploy.yml", "prd"), gha.Overrides{}, gha.ClassProd},
		{"prod by environment live", withEnvironment("deploy.yml", "live"), gha.Overrides{}, gha.ClassProd},
		{"prod word needs boundaries", workflowAt("deploy-products.yml"), gha.Overrides{}, gha.ClassUnclassified},
		{"qa by file name", workflowAt("deploy-staging.yml"), gha.Overrides{}, gha.ClassQA},
		{"qa by workflow name", named("deploy.yml", "Deploy QA"), gha.Overrides{}, gha.ClassQA},
		{"qa by environment", withEnvironment("deploy.yml", "uat"), gha.Overrides{}, gha.ClassQA},
		{"qa word needs boundaries", named("deploy.yml", "Deploy aqua"), gha.Overrides{}, gha.ClassUnclassified},
		{"dev word needs boundaries", named("deploy.yml", "Deploy devices"), gha.Overrides{}, gha.ClassUnclassified},
		{"prod wins over qa", withEnvironment("deploy-staging.yml", "production"), gha.Overrides{}, gha.ClassProd},
		{"push only to main", pushTo("deploy.yml", "main"), gha.Overrides{}, gha.ClassProd},
		{"push only to main and master", pushTo("deploy.yml", "main", "master"), gha.Overrides{}, gha.ClassProd},
		{"push to another branch", pushTo("deploy.yml", "development"), gha.Overrides{}, gha.ClassQA},
		{"push to main and another branch", pushTo("deploy.yml", "main", "development"), gha.Overrides{}, gha.ClassQA},
		{"push without branch filter", pushTo("deploy.yml"), gha.Overrides{}, gha.ClassUnclassified},
		{"no class signal", workflowAt("deploy.yml"), gha.Overrides{}, gha.ClassUnclassified},
		{"qa override wins", workflowAt("deploy.yml"), gha.Overrides{QADeployWorkflows: []string{listed}}, gha.ClassQA},
		{"prod override wins", named("deploy.yml", "Deploy staging"), gha.Overrides{ProdDeployWorkflows: []string{listed}}, gha.ClassProd},
		{"qa override replaces automatic qa", workflowAt("deploy-staging.yml"), gha.Overrides{QADeployWorkflows: []string{listed}}, gha.ClassUnclassified},
		{"empty prod override replaces automatic prod", pushTo("release.yml", "main"), gha.Overrides{ProdDeployWorkflows: []string{}}, gha.ClassUnclassified},
		{"override of another class keeps automatic", workflowAt("deploy-staging.yml"), gha.Overrides{ProdDeployWorkflows: []string{".github/workflows/other.yml"}}, gha.ClassQA},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gha.Classify(tt.wf, tt.overrides); got != tt.want {
				t.Errorf("Classify(%q) = %q, want %q", tt.wf.Path, got, tt.want)
			}
		})
	}
}

func TestIsCIWorkflow(t *testing.T) {
	const callee = ".github/workflows/checks.yml"
	callsChecks := workflowAt("pr.yml")
	callsChecks.Jobs = []gha.Job{{ID: "checks", Uses: "./" + callee}}
	callsBuild := workflowAt("pr.yml")
	callsBuild.Jobs = []gha.Job{{ID: "build", Uses: "./.github/workflows/build.yml"}}
	testWorkflows := map[string]bool{callee: true}
	tests := []struct {
		name      string
		wf        gha.Workflow
		overrides gha.Overrides
		want      bool
	}{
		{"pull_request running tests", triggered(running("ci.yml", "npm test"), "pull_request"), gha.Overrides{}, true},
		{"push running lint", triggered(running("ci.yml", "npm run lint"), "push"), gha.Overrides{}, true},
		{"pull_request calling a local test workflow", triggered(callsChecks, "pull_request"), gha.Overrides{}, true},
		{"pull_request calling a local workflow without tests", triggered(callsBuild, "pull_request"), gha.Overrides{}, false},
		{"pull_request without tests", triggered(running("ci.yml", "npm run build"), "pull_request"), gha.Overrides{}, false},
		{"schedule running tests", triggered(running("ci.yml", "npm test"), "schedule"), gha.Overrides{}, false},
		{"pull_request_target running tests", triggered(running("ci.yml", "npm test"), "pull_request_target"), gha.Overrides{}, false},
		{"deploy running tests", triggered(running("deploy.yml", "npm test"), "push"), gha.Overrides{}, false},
		{"override lists it", triggered(running("ci.yml", "npm run build"), "pull_request"), gha.Overrides{CIWorkflows: []string{".github/workflows/ci.yml"}}, true},
		{"override replaces automatic", triggered(running("ci.yml", "npm test"), "pull_request"), gha.Overrides{CIWorkflows: []string{callee}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gha.IsCIWorkflow(tt.wf, testWorkflows, tt.overrides); got != tt.want {
				t.Errorf("IsCIWorkflow(%s) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestReusableProdDeployCalls(t *testing.T) {
	call := func(uses string, with map[string]string) gha.Job {
		return gha.Job{ID: "deploy", Uses: uses, With: with}
	}
	const shared = "example-org/pipelines/.github/workflows/ship.yml@v2"
	pushed := func(branches []string, jobs ...gha.Job) gha.Workflow {
		wf := triggered(workflowAt("app.yml"), "push")
		wf.On.PushBranches = branches
		wf.Jobs = append([]gha.Job{{ID: "build"}}, jobs...)
		return wf
	}
	defaultRule := gha.ReusableCallRule{EnvironmentInputs: gha.DefaultEnvironmentInputs}
	clusterRule := gha.ReusableCallRule{EnvironmentInputs: []string{"environment", "cluster"}}
	onlyCluster := gha.ReusableCallRule{EnvironmentInputs: []string{"cluster"}}
	blueIsProd := gha.ReusableCallRule{EnvironmentInputs: gha.DefaultEnvironmentInputs, ProdEnvironments: []string{"blue"}}
	tests := []struct {
		name string
		wf   gha.Workflow
		rule gha.ReusableCallRule
		want []string
	}{
		{"expression environment on main", pushed([]string{"development", "main"}, call(shared, map[string]string{"environment": "${{ needs.target.outputs.env }}"})), defaultRule, []string{"deploy"}},
		{"expression env on master", pushed([]string{"master"}, call(shared, map[string]string{"env": "${{ vars.TARGET }}"})), defaultRule, []string{"deploy"}},
		{"production stage literal", pushed([]string{"main"}, call("./.github/workflows/_ship.yml", map[string]string{"STAGE": "production"})), defaultRule, []string{"deploy"}},
		{"qa literal", pushed([]string{"main"}, call(shared, map[string]string{"environment": "qa"})), defaultRule, nil},
		{"other input", pushed([]string{"main"}, call(shared, map[string]string{"region": "${{ vars.REGION }}"})), defaultRule, nil},
		{"no reusable call", pushed([]string{"main"}, gha.Job{ID: "deploy", With: map[string]string{"environment": "production"}}), defaultRule, nil},
		{"push without main", pushed([]string{"development"}, call(shared, map[string]string{"environment": "production"})), defaultRule, nil},
		{"push on any branch", pushed(nil, call(shared, map[string]string{"environment": "production"})), defaultRule, nil},
		{"not a push", triggered(pushed([]string{"main"}, call(shared, map[string]string{"environment": "production"})), "workflow_dispatch"), defaultRule, nil},
		{"cluster is not a default input", pushed([]string{"main"}, call(shared, map[string]string{"cluster": "${{ needs.target.outputs.env }}"})), defaultRule, nil},
		{"configured cluster input", pushed([]string{"main"}, call(shared, map[string]string{"cluster": "${{ needs.target.outputs.env }}"})), clusterRule, []string{"deploy"}},
		{"configured input matches any case", pushed([]string{"main"}, call(shared, map[string]string{"Cluster": "${{ needs.target.outputs.env }}"})), clusterRule, []string{"deploy"}},
		{"configured inputs replace the default", pushed([]string{"main"}, call(shared, map[string]string{"environment": "${{ needs.target.outputs.env }}"})), onlyCluster, nil},
		{"literal named in prodEnvironments", pushed([]string{"main"}, call(shared, map[string]string{"environment": "Blue"})), blueIsProd, []string{"deploy"}},
		{"literal outside prodEnvironments", pushed([]string{"main"}, call(shared, map[string]string{"environment": "blue"})), defaultRule, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ids []string
			for _, job := range gha.ReusableProdDeployCalls(tt.wf, tt.rule) {
				ids = append(ids, job.ID)
			}
			if !slices.Equal(ids, tt.want) {
				t.Errorf("ReusableProdDeployCalls = %q, want %q", ids, tt.want)
			}
		})
	}
}

func TestReusableCallRuleEnvironmentInput(t *testing.T) {
	rule := gha.ReusableCallRule{EnvironmentInputs: []string{"environment", "cluster"}}
	tests := []struct {
		name   string
		with   map[string]string
		want   string
		wantOK bool
	}{
		{"environment input", map[string]string{"Environment": "${{ inputs.target }}"}, "Environment", true},
		{"cluster input", map[string]string{"cluster": "${{ needs.target.outputs.env }}", "region": "${{ vars.REGION }}"}, "cluster", true},
		{"listed order decides", map[string]string{"cluster": "production", "environment": "${{ inputs.target }}"}, "environment", true},
		{"qa value does not pick production", map[string]string{"cluster": "qa"}, "", false},
		{"no listed input", map[string]string{"region": "${{ vars.REGION }}"}, "", false},
		{"exact case wins over a case variant", map[string]string{"Environment": "${{ inputs.a }}", "environment": "${{ inputs.b }}", "ENVIRONMENT": "${{ inputs.c }}"}, "environment", true},
		{"first case variant in sorted order", map[string]string{"Cluster": "${{ inputs.a }}", "CLUSTER": "${{ inputs.b }}", "cLuster": "${{ inputs.c }}"}, "CLUSTER", true},
		{"case variant naming production wins over exact case naming qa", map[string]string{"environment": "qa", "Environment": "production"}, "Environment", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Go randomizes map iteration, so repeat to catch an order-dependent pick.
			for range 100 {
				got, ok := rule.EnvironmentInput(gha.Job{Uses: "example-org/shared-workflows/.github/workflows/deploy.yaml@main", With: tt.with})
				if got != tt.want || ok != tt.wantOK {
					t.Fatalf("EnvironmentInput = %q, %v; want %q, %v", got, ok, tt.want, tt.wantOK)
				}
			}
		})
	}
}

func TestLabelClass(t *testing.T) {
	tests := []struct {
		name string
		wf   gha.Workflow
		want gha.Class
	}{
		{"QA file name", pushTo("deploy-staging.yml", "development", "main"), gha.ClassQA},
		{"QA workflow name", named("app.yml", "Deploy QA"), gha.ClassQA},
		{"QA job environment", withEnvironment("app.yml", "qa"), gha.ClassQA},
		{"prod file name", pushTo("deploy-prod.yml", "development"), gha.ClassProd},
		{"branch filter alone says nothing", pushTo("app.yml", "development", "main"), gha.ClassUnclassified},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gha.LabelClass(tt.wf); got != tt.want {
				t.Errorf("LabelClass = %q, want %q", got, tt.want)
			}
		})
	}
}
