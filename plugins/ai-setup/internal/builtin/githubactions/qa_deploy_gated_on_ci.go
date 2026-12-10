// Package githubactions holds the builtin checks of the github-actions pack.
package githubactions

import (
	"fmt"
	"io/fs"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const gateQADeployRecipe = "github-actions/gate-qa-deploy-on-ci"

// QADeployGatedOnCI fails when a workflow deploys to QA or staging without
// waiting for CI to pass.
func QADeployGatedOnCI(fsys fs.FS, _ model.Options) model.Result {
	workflows, err := gha.ReadAll(fsys)
	if err != nil {
		return model.Error(err.Error())
	}
	ci := ciWorkflows{paths: gha.TestWorkflows(workflows), names: gha.TestWorkflowNames(workflows)}
	qaDeploys := qaDeployWorkflows(workflows)
	if len(qaDeploys) == 0 {
		return model.Skip("no QA/staging deploy workflow")
	}
	var ungated []model.Evidence
	for _, wf := range qaDeploys {
		if !gatedOnCI(wf, ci) {
			ungated = append(ungated, model.Evidence{
				Path:    wf.Path,
				Line:    wf.OnLine,
				Message: "QA deploy does not depend on a CI job (needs) nor on a successful CI run (workflow_run)",
			})
		}
	}
	if len(ungated) == 0 {
		return model.Pass()
	}
	result := model.Fail()
	result.Summary = fmt.Sprintf("%d QA deploy workflow(s) not gated on CI", len(ungated))
	result.Evidence = ungated
	result.Recipe = gateQADeployRecipe
	return result
}

// ciWorkflows identifies the workflows that run tests, by path for local
// `uses` callees and by name for `workflow_run` triggers.
type ciWorkflows struct {
	paths map[string]bool
	names map[string]bool
}

// gatedOnCI reports whether every deploy job of wf waits for a CI job or for
// a successful CI run.
func gatedOnCI(wf gha.Workflow, ci ciWorkflows) bool {
	for _, job := range gha.DeployJobs(wf) {
		if !gha.NeedsCI(wf, job, ci.paths) && !gha.WaitsForCISuccess(wf, job, ci.names) {
			return false
		}
	}
	return true
}

func qaDeployWorkflows(workflows []gha.Workflow) []gha.Workflow {
	var qaDeploys []gha.Workflow
	for _, wf := range workflows {
		if gha.IsDeploy(wf) && gha.Classify(wf, gha.Overrides{}) == gha.ClassQA {
			qaDeploys = append(qaDeploys, wf)
		}
	}
	return qaDeploys
}
