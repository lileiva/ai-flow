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
	testWorkflows := gha.TestWorkflows(workflows)
	var ungated []model.Evidence
	for _, wf := range workflows {
		if gha.IsDeploy(wf) && gha.IsQA(wf) && !gatedOnCI(wf, testWorkflows) {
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

// gatedOnCI reports whether every deploy job of wf waits for a CI job.
func gatedOnCI(wf gha.Workflow, testWorkflows map[string]bool) bool {
	for _, job := range gha.DeployJobs(wf) {
		if !gha.NeedsCI(wf, job, testWorkflows) {
			return false
		}
	}
	return true
}
