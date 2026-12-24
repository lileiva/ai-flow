package gha

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	deployUsesRE    = regexp.MustCompile(`(?i)deploy`)
	deployNameRE    = regexp.MustCompile(`(?i)deploy|release|rollout|publish`)
	deployCommandRE = regexp.MustCompile(`(?i)kubectl\s+(apply|set\s+image|rollout)|helm\s+(upgrade|install)|terraform\s+apply|serverless\s+deploy|sam\s+deploy|cdk\s+deploy|fly\s+deploy|vercel\b.*--prod|gcloud\b.*\bdeploy|aws\s+ecs\s+update-service|docker\s+push`)
	testRE          = regexp.MustCompile(`(?i)\b(test|tests|jest|vitest|mocha|pytest|go test|cargo test|rspec|phpunit|lint|typecheck|tsc)\b`)
	buildRE         = regexp.MustCompile(`(?i)\bbuild\b`)
	ciSuccessRE     = regexp.MustCompile(`workflow_run\.conclusion\s*==\s*'success'`)
	prodRE          = regexp.MustCompile(`(?i)(^|[^a-z])(prod|production|prd|live)([^a-z]|$)`)
	qaRE            = regexp.MustCompile(`(?i)stag|(^|[^a-z])qa([^a-z]|$)|(^|[^a-z])dev([^a-z]|$)|develop|preview|uat|sandbox|test`)
)

// IsDeploy reports whether the workflow deploys on its own: an automatic
// trigger starts it, and its file name or `name` says so, a job calls a deploy
// workflow, or a step runs a deploy command. Manually dispatched workflows are
// left out.
func IsDeploy(wf Workflow) bool {
	if !slices.ContainsFunc(wf.On.Events, isAutomaticTrigger) {
		return false
	}
	if deployNameRE.MatchString(path.Base(wf.Path)) || deployNameRE.MatchString(wf.Name) {
		return true
	}
	return slices.ContainsFunc(wf.Jobs, isDeployJob)
}

func isAutomaticTrigger(event string) bool {
	switch event {
	case "push", "workflow_run", "schedule", "release":
		return true
	}
	return false
}

// isDeployJob reports whether job calls a deploy workflow or runs a deploy
// command.
func isDeployJob(job Job) bool {
	return deployUsesRE.MatchString(job.Uses) || slices.ContainsFunc(job.Steps, func(step Step) bool {
		return deployCommandRE.MatchString(step.Run)
	})
}

// IsCIWorkflow reports whether wf is continuous integration: a pull_request or
// push trigger starts it, it is not a deploy, and a job runs tests or calls one
// of testWorkflows. A CI override list replaces that rule.
func IsCIWorkflow(wf Workflow, testWorkflows map[string]bool, o Overrides) bool {
	if o.CIWorkflows != nil {
		return slices.Contains(o.CIWorkflows, wf.Path)
	}
	triggered := slices.Contains(wf.On.Events, "pull_request") || slices.Contains(wf.On.Events, "push")
	return triggered && !IsDeploy(wf) && slices.ContainsFunc(wf.Jobs, func(job Job) bool {
		return isCIJob(job, testWorkflows)
	})
}

// ChecksPullRequests reports whether a pull_request trigger starts wf and a
// job of it runs tests, lint, a type check or a build, or calls one of
// testWorkflows.
func ChecksPullRequests(wf Workflow, testWorkflows map[string]bool) bool {
	return slices.Contains(wf.On.Events, "pull_request") && slices.ContainsFunc(wf.Jobs, func(job Job) bool {
		return isCIJob(job, testWorkflows) || runsBuild(job)
	})
}

func runsBuild(job Job) bool {
	return slices.ContainsFunc(job.Steps, func(step Step) bool {
		return buildRE.MatchString(step.Run)
	})
}

// Class is the environment a deploy workflow targets.
type Class string

const (
	ClassProd         Class = "prod"
	ClassQA           Class = "qa"
	ClassUnclassified Class = "unclassified"
)

// Overrides are workflow paths a repository declares per category. A non-nil
// list replaces the automatic classification of its category.
type Overrides struct {
	CIWorkflows         []string
	QADeployWorkflows   []string
	ProdDeployWorkflows []string
}

// Classify tells whether the deploy workflow wf targets production or a QA
// environment: overrides first, then its file name, `name` or job
// environments, then the branches its push trigger deploys.
func Classify(wf Workflow, o Overrides) Class {
	switch {
	case slices.Contains(o.ProdDeployWorkflows, wf.Path):
		return ClassProd
	case slices.Contains(o.QADeployWorkflows, wf.Path):
		return ClassQA
	}
	class := automaticClass(wf)
	if (class == ClassProd && o.ProdDeployWorkflows != nil) || (class == ClassQA && o.QADeployWorkflows != nil) {
		return ClassUnclassified
	}
	return class
}

func automaticClass(wf Workflow) Class {
	if class := LabelClass(wf); class != ClassUnclassified {
		return class
	}
	return pushTarget(wf)
}

// LabelClass classifies wf by what it is called alone: its file name, its
// `name` and its jobs' environments. Without such a label it is unclassified,
// whatever branches it deploys.
func LabelClass(wf Workflow) Class {
	labels := []string{path.Base(wf.Path), wf.Name}
	for _, job := range wf.Jobs {
		labels = append(labels, job.Environment)
	}
	switch {
	case slices.ContainsFunc(labels, prodRE.MatchString):
		return ClassProd
	case slices.ContainsFunc(labels, qaRE.MatchString):
		return ClassQA
	}
	return ClassUnclassified
}

// pushTarget classifies by the push branch filter: only main or master is
// production, any other branch is QA, and no filter says nothing.
func pushTarget(wf Workflow) Class {
	if !slices.Contains(wf.On.Events, "push") || len(wf.On.PushBranches) == 0 {
		return ClassUnclassified
	}
	if slices.ContainsFunc(wf.On.PushBranches, func(b string) bool { return !isProdBranch(b) }) {
		return ClassQA
	}
	return ClassProd
}

// ReusableProdDeployCalls returns the jobs of wf that call a reusable
// workflow and pass it one of rule's environment inputs that may name
// production: an expression, decided at run time, or a production name. It
// returns none unless a push to main or master triggers wf, because only such
// a run can deploy production, whatever other branches the same workflow
// deploys to QA.
func ReusableProdDeployCalls(wf Workflow, rule ReusableCallRule) []Job {
	if !slices.Contains(wf.On.Events, "push") || !slices.ContainsFunc(wf.On.PushBranches, isProdBranch) {
		return nil
	}
	var out []Job
	for _, job := range wf.Jobs {
		if _, ok := rule.EnvironmentInput(job); ok && job.Uses != "" {
			out = append(out, job)
		}
	}
	return out
}

// EnvironmentInput returns the name, as job spells it, of the first of r's
// environment inputs that job passes with a value that may name production.
// Input names match in any case; when job spells one input in several cases,
// the exact spelling is tried first, then the others in sorted order.
func (r ReusableCallRule) EnvironmentInput(job Job) (string, bool) {
	for _, input := range r.EnvironmentInputs {
		for _, name := range spellings(job.With, input) {
			if r.mayNameProduction(job.With[name]) {
				return name, true
			}
		}
	}
	return "", false
}

// LiteralEnvironment returns the environment name that job's environment
// input, as EnvironmentInput picks it, passes literally, or false when it
// passes none or an expression, which names one only at run time.
func (r ReusableCallRule) LiteralEnvironment(job Job) (string, bool) {
	input, ok := r.EnvironmentInput(job)
	if !ok || strings.Contains(job.With[input], "${{") {
		return "", false
	}
	return job.With[input], true
}

// spellings returns the keys of with that equal input in any case: input
// itself first, then the case variants in sorted order.
func spellings(with map[string]string, input string) []string {
	var variants []string
	for name := range with {
		if name != input && strings.EqualFold(name, input) {
			variants = append(variants, name)
		}
	}
	slices.Sort(variants)
	if _, ok := with[input]; ok {
		return append([]string{input}, variants...)
	}
	return variants
}

func (r ReusableCallRule) mayNameProduction(value string) bool {
	return strings.Contains(value, "${{") || prodRE.MatchString(value) || slices.ContainsFunc(r.ProdEnvironments, func(name string) bool {
		return strings.EqualFold(name, value)
	})
}

func isProdBranch(branch string) bool {
	return branch == "main" || branch == "master"
}
