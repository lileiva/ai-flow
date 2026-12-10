package githubactions

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// ProdDeployUsesEnvironment passes when every production deploy job declares
// a GitHub environment, the hook for required reviewers and deployment
// branch rules. A job that calls a workflow of the repository is judged by
// that workflow's deploy jobs. Deploys it cannot classify are reported as
// evidence and left out of the score.
func ProdDeployUsesEnvironment(fsys fs.FS, options model.Options) model.Result {
	overrides, err := gha.ParseOverrides(options)
	if err != nil {
		return model.Error(err.Error())
	}
	workflows, err := gha.ReadAll(fsys)
	if err != nil {
		return model.Error(err.Error())
	}
	byPath := make(map[string]gha.Workflow, len(workflows))
	for _, wf := range workflows {
		byPath[wf.Path] = wf
	}
	deploys, points := 0, 0
	var evidence []model.Evidence
	for _, wf := range workflows {
		if !gha.IsDeploy(wf) && !overrides.ListsDeploy(wf.Path) {
			continue
		}
		switch gha.Classify(wf, overrides) {
		case gha.ClassUnclassified:
			evidence = append(evidence, model.Evidence{Path: wf.Path, Line: wf.OnLine, Message: unclassifiedEvidence})
			continue
		case gha.ClassQA:
			continue
		}
		deploys++
		jobs := deployJobsToVerify(wf)
		missing := 0
		for _, job := range jobs {
			if !declaresEnvironment(job, byPath, map[string]bool{}) {
				missing++
				evidence = append(evidence, model.Evidence{Path: wf.Path, Line: job.Line, Message: noEnvironmentEvidence(job)})
			}
		}
		switch {
		case missing == 0:
			points += 2
		case missing < len(jobs):
			points++
		}
	}
	if deploys == 0 {
		result := model.Skip("no production deploy workflow")
		result.Evidence = evidence
		return result
	}
	result := model.Graded(points, 2*deploys)
	result.Evidence = evidence
	if points < 2*deploys {
		result.Summary = "production deploy jobs do not declare an environment"
		result.Recipe = "github-actions/prod-environment-reviewers"
	}
	return result
}

// declaresEnvironment reports whether job declares an environment or calls a
// workflow of the repository whose deploy jobs all do: GitHub rejects
// `environment` on a job that calls a reusable workflow, so it belongs in the
// callee. calling holds the callees being inspected, to stop on a cycle.
func declaresEnvironment(job gha.Job, byPath map[string]gha.Workflow, calling map[string]bool) bool {
	if job.Environment != "" {
		return true
	}
	callee, ok := byPath[localCallee(job)]
	if !ok || calling[callee.Path] {
		return false
	}
	calling[callee.Path] = true
	defer delete(calling, callee.Path)
	return !slices.ContainsFunc(deployJobsToVerify(callee), func(calleeJob gha.Job) bool {
		return !declaresEnvironment(calleeJob, byPath, calling)
	})
}

// localCallee returns the path of the repository workflow job calls, or "".
func localCallee(job gha.Job) string {
	if !strings.HasPrefix(job.Uses, "./") {
		return ""
	}
	return strings.TrimPrefix(job.Uses, "./")
}

func noEnvironmentEvidence(job gha.Job) string {
	if callee := localCallee(job); callee != "" {
		return fmt.Sprintf("production deploy job %q calls %s, whose deploy jobs declare no environment", job.ID, callee)
	}
	return fmt.Sprintf("production deploy job %q declares no environment", job.ID)
}
