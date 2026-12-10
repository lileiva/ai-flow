// Package githubactions holds the builtin checks of the github-actions pack.
package githubactions

import (
	"fmt"
	"io/fs"
	"slices"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const gateQADeployRecipe = "github-actions/gate-qa-deploy-on-ci"

// gate is how firmly a QA deploy waits for CI, in points out of 2.
type gate int

const (
	ungated gate = iota
	partiallyGated
	gated
)

var gateEvidence = map[gate]string{
	ungated:        "QA deploy does not depend on a CI job (needs) nor on a successful CI run (workflow_run)",
	partiallyGated: "QA deploy runs after CI completes (workflow_run) but no `if` checks github.event.workflow_run.conclusion == 'success'",
}

// QADeployGatedOnCI fails when a workflow deploys to QA or staging without
// waiting for CI to pass. Deploys it cannot classify are reported as evidence
// and left out of the score.
func QADeployGatedOnCI(fsys fs.FS, options model.Options) model.Result {
	overrides, err := gha.ParseOverrides(options)
	if err != nil {
		return model.Error(err.Error())
	}
	workflows, err := gha.ReadAll(fsys)
	if err != nil {
		return model.Error(err.Error())
	}
	ci := ciWorkflowsOf(workflows, overrides)
	qaDeploys, notGated, points := 0, 0, 0
	var evidence []model.Evidence
	for _, wf := range workflows {
		if !gha.IsDeploy(wf) && !overrides.ListsDeploy(wf.Path) {
			continue
		}
		switch gha.Classify(wf, overrides) {
		case gha.ClassUnclassified:
			evidence = append(evidence, model.Evidence{Path: wf.Path, Line: wf.OnLine, Message: unclassifiedEvidence})
		case gha.ClassQA:
			qaDeploys++
			g := gateOf(wf, ci)
			points += int(g)
			if g != gated {
				notGated++
				evidence = append(evidence, model.Evidence{Path: wf.Path, Line: wf.OnLine, Message: gateEvidence[g]})
			}
		}
	}
	if qaDeploys == 0 {
		result := model.Skip("no QA/staging deploy workflow")
		result.Evidence = evidence
		return result
	}
	result := model.Graded(points, 2*qaDeploys)
	result.Evidence = evidence
	if notGated > 0 {
		result.Summary = fmt.Sprintf("%d of %d QA deploy workflow(s) not fully gated on CI", notGated, qaDeploys)
		result.Recipe = gateQADeployRecipe
	}
	return result
}

const unclassifiedEvidence = "unclassified deploy workflow: not scored; list it in the github-actions option qaDeployWorkflows or prodDeployWorkflows"

// ciWorkflows identifies the CI workflows, by path for local `uses` callees
// and by name for `workflow_run` triggers.
type ciWorkflows struct {
	paths map[string]bool
	names map[string]bool
}

// ciWorkflowsOf takes the workflows that run tests as CI, unless the
// ciWorkflows override lists them.
func ciWorkflowsOf(workflows []gha.Workflow, o gha.Overrides) ciWorkflows {
	if o.CIWorkflows == nil {
		return ciWorkflows{paths: gha.TestWorkflows(workflows), names: gha.TestWorkflowNames(workflows)}
	}
	ci := ciWorkflows{paths: map[string]bool{}, names: map[string]bool{}}
	for _, wf := range workflows {
		if slices.Contains(o.CIWorkflows, wf.Path) {
			ci.paths[wf.Path] = true
			ci.names[wf.Name] = true
		}
	}
	return ci
}

// gateOf rates wf by its least gated deploy job: a job that waits for a CI
// job or for a successful CI run is gated; one that only runs after CI
// completes, whatever the conclusion, is partially gated.
func gateOf(wf gha.Workflow, ci ciWorkflows) gate {
	least := gated
	for _, job := range gha.DeployJobs(wf) {
		switch {
		case gha.NeedsCI(wf, job, ci.paths) || gha.WaitsForCISuccess(wf, job, ci.names):
		case gha.RunsAfterCI(wf, ci.names):
			least = min(least, partiallyGated)
		default:
			return ungated
		}
	}
	return least
}
