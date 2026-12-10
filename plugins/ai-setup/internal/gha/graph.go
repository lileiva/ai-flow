package gha

import (
	"slices"
	"strings"
)

// DeployJobs returns the jobs of wf that call a deploy workflow or run a
// deploy command, or every job when none does, since the deploy then hides in
// a step the heuristics do not recognize.
func DeployJobs(wf Workflow) []Job {
	var out []Job
	for _, job := range wf.Jobs {
		if isDeployJob(job) {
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
	return slices.ContainsFunc(Ancestors(wf, job), func(dep Job) bool {
		return isCIJob(dep, testWorkflows)
	})
}

// isCIJob reports whether job runs tests or calls one of testWorkflows.
func isCIJob(job Job, testWorkflows map[string]bool) bool {
	return runsTests(job) || testWorkflows[strings.TrimPrefix(job.Uses, "./")]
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

// TestWorkflowNames returns the `name` of the workflows that have a job
// running tests, the names a `workflow_run` trigger refers to.
func TestWorkflowNames(workflows []Workflow) map[string]bool {
	names := map[string]bool{}
	for _, wf := range workflows {
		if slices.ContainsFunc(wf.Jobs, runsTests) {
			names[wf.Name] = true
		}
	}
	return names
}

// RunsAfterCI reports whether only a completed run of one of the ciNames
// workflows starts wf, through `workflow_run`, whatever that run concluded.
func RunsAfterCI(wf Workflow, ciNames map[string]bool) bool {
	return !slices.Contains(wf.On.Events, "push") && StartsAfterRunOf(wf, ciNames)
}

// StartsAfterRunOf reports whether a completed run of one of the named
// workflows starts wf through `workflow_run`, whatever that run concluded.
func StartsAfterRunOf(wf Workflow, names map[string]bool) bool {
	if !slices.ContainsFunc(wf.On.WorkflowRun.Workflows, func(name string) bool { return names[name] }) {
		return false
	}
	types := wf.On.WorkflowRun.Types
	return types == nil || slices.Contains(types, "completed")
}

// WaitsForCISuccess reports whether job only runs after a successful run of
// one of the ciNames workflows, which triggered wf through `workflow_run`.
func WaitsForCISuccess(wf Workflow, job Job, ciNames map[string]bool) bool {
	return RunsAfterCI(wf, ciNames) && slices.ContainsFunc(append([]Job{job}, Ancestors(wf, job)...), func(j Job) bool {
		return ciSuccessRE.MatchString(j.If)
	})
}

// Descendants returns the jobs of wf that depend on job through `needs`,
// directly or transitively.
func Descendants(wf Workflow, job Job) []Job {
	visited := map[string]bool{}
	var out []Job
	pending := []string{job.ID}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		for _, j := range wf.Jobs {
			if !visited[j.ID] && slices.Contains(j.Needs, id) {
				visited[j.ID] = true
				pending = append(pending, j.ID)
				out = append(out, j)
			}
		}
	}
	return out
}
