package gha

import (
	"path"
	"regexp"
)

var (
	deployRE    = regexp.MustCompile(`(?i)deploy`)
	testRE      = regexp.MustCompile(`(?i)\b(test|tests|jest|vitest|mocha|pytest|go test|cargo test|rspec|phpunit|lint|typecheck|tsc)\b`)
	ciSuccessRE = regexp.MustCompile(`workflow_run\.conclusion\s*==\s*'success'`)
	qaRE        = regexp.MustCompile(`(?i)stag|(^|[^a-z])qa([^a-z]|$)|(^|[^a-z])dev([^a-z]|$)|develop|preview|uat|sandbox|test`)
)

// IsDeploy reports whether the workflow deploys: its file name or `name`
// mentions deploy, or one of its jobs calls a deploy workflow.
func IsDeploy(wf Workflow) bool {
	if deployRE.MatchString(path.Base(wf.Path)) || deployRE.MatchString(wf.Name) {
		return true
	}
	for _, job := range wf.Jobs {
		if deployRE.MatchString(job.Uses) {
			return true
		}
	}
	return false
}

// IsQA reports whether the workflow's file name or `name` points at a QA,
// staging or other non-production environment.
func IsQA(wf Workflow) bool {
	return qaRE.MatchString(path.Base(wf.Path)) || qaRE.MatchString(wf.Name)
}
