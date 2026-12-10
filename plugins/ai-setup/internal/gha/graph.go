package gha

import (
	"slices"
	"strings"
)

// DeployJobs returns the jobs of wf that call a deploy workflow, or every job
// when none does, since the deploy then happens somewhere in the job steps.
func DeployJobs(wf Workflow) []Job {
	var out []Job
	for _, job := range wf.Jobs {
		if deployRE.MatchString(job.Uses) {
			out = append(out, job)
		}
	}
	if out == nil {
		return wf.Jobs
	}
	return out
}

// TestWorkflows returns the paths of the workflows that have a job running
// tests, the set NeedsCI accepts as callees of a CI job.
func TestWorkflows(workflows []Workflow) map[string]bool {
	paths := map[string]bool{}
	for _, wf := range workflows {
		if slices.ContainsFunc(wf.Jobs, runsTests) {
			paths[wf.Path] = true
		}
	}
	return paths
}

// NeedsCI reports whether job depends, through `needs`, on a job of wf that
// runs tests or calls one of testWorkflows.
func NeedsCI(wf Workflow, job Job, testWorkflows map[string]bool) bool {
	for _, dep := range Ancestors(wf, job) {
		if runsTests(dep) || testWorkflows[strings.TrimPrefix(dep.Uses, "./")] {
			return true
		}
	}
	return false
}

// Ancestors returns the jobs of wf that job depends on through `needs`,
// directly or transitively.
func Ancestors(wf Workflow, job Job) []Job {
	byID := make(map[string]Job, len(wf.Jobs))
	for _, j := range wf.Jobs {
		byID[j.ID] = j
	}
	var out []Job
	pending := slices.Clone(job.Needs)
	for len(pending) > 0 {
		dep, unvisited := byID[pending[0]]
		pending = pending[1:]
		if !unvisited {
			continue
		}
		delete(byID, dep.ID)
		pending = append(pending, dep.Needs...)
		out = append(out, dep)
	}
	return out
}

// runsTests reports whether one of the job steps runs tests, lint or a type check.
func runsTests(job Job) bool {
	return slices.ContainsFunc(job.Steps, func(step Step) bool {
		return testRE.MatchString(step.Run)
	})
}
