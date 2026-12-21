package githubactions

import (
	"slices"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
)

// deployTarget is the environment class a deploy workflow targets and the
// jobs whose deploy to judge.
type deployTarget struct {
	class gha.Class
	jobs  []gha.Job
}

// detection is the one decision of which workflows deploy and to what, shared
// by the checks that judge deploys.
type detection struct {
	overrides gha.Overrides
	rule      gha.ReusableCallRule
}

func parseDetection(options map[string]any) (detection, error) {
	overrides, err := gha.ParseOverrides(options)
	if err != nil {
		return detection{}, err
	}
	rule, err := gha.ParseReusableCallRule(options)
	if err != nil {
		return detection{}, err
	}
	return detection{overrides: overrides, rule: rule}, nil
}

// target tells what wf deploys, or false when it deploys nothing. A workflow
// that deploys QA and production from different branches through a reusable
// workflow is QA by its branch filter, yet its run on main deploys
// production, so its calls that pass an environment input make it a
// production deploy, unless an override or a QA label decides.
func (d detection) target(wf gha.Workflow) (deployTarget, bool) {
	isDeploy := gha.IsDeploy(wf) || d.overrides.ListsDeploy(wf.Path)
	class := gha.Classify(wf, d.overrides)
	if !isDeploy || class == gha.ClassQA {
		if calls := d.reusableProdDeployCalls(wf); calls != nil {
			return deployTarget{class: gha.ClassProd, jobs: calls}, true
		}
	}
	switch {
	case !isDeploy:
		return deployTarget{}, false
	case class == gha.ClassUnclassified:
		return deployTarget{class: class}, true
	}
	return deployTarget{class: class, jobs: deployJobsToVerify(wf)}, true
}

// reusableProdDeployCalls returns the production deploy calls of wf, or none
// when an override decides wf or its file name, name or a job environment
// says QA: only a QA verdict taken from the branch filter gives way to them.
func (d detection) reusableProdDeployCalls(wf gha.Workflow) []gha.Job {
	if d.overrides.ProdDeployWorkflows != nil || slices.Contains(d.overrides.QADeployWorkflows, wf.Path) || gha.LabelClass(wf) == gha.ClassQA {
		return nil
	}
	return gha.ReusableProdDeployCalls(wf, d.rule)
}
