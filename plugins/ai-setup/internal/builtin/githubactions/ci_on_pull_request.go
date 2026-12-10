package githubactions

import (
	"io/fs"
	"slices"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// CIOnPullRequest passes when some workflow runs tests, lint, a type check or
// a build on pull_request. pull_request_target does not count: it runs the
// base branch workflow, not the proposed change.
func CIOnPullRequest(fsys fs.FS, _ model.Options) model.Result {
	workflows, err := gha.ReadAll(fsys)
	if err != nil {
		return model.Error(err.Error())
	}
	if len(workflows) == 0 {
		return model.Skip("no GitHub Actions workflow")
	}
	testWorkflows := gha.TestWorkflows(workflows)
	if slices.ContainsFunc(workflows, func(wf gha.Workflow) bool { return gha.ChecksPullRequests(wf, testWorkflows) }) {
		return model.Pass()
	}
	result := model.Fail()
	result.Summary = "no workflow runs tests, lint or a build on pull_request"
	for _, wf := range workflows {
		result.Evidence = append(result.Evidence, model.Evidence{Path: wf.Path, Line: wf.OnLine, Message: noPullRequestCheckEvidence})
	}
	return result
}

const noPullRequestCheckEvidence = "no job runs tests, lint or a build on pull_request"
