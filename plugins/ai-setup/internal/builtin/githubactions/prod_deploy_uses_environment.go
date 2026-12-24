package githubactions

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// environmentState is what can be known offline about the environment of a
// production deploy job, ordered from best to worst.
type environmentState int

const (
	environmentDeclared environmentState = iota
	environmentUnverifiable
	environmentMissing
)

// ProdDeployUsesEnvironment passes when every production deploy job declares
// a GitHub environment, the hook for required reviewers and deployment
// branch rules. A job that calls a workflow of the repository is judged by
// that workflow's deploy jobs; a job that calls a workflow of another
// repository counts as partial, because its environment cannot be seen
// offline. A reusable workflow call that passes a run-time or production
// environment input on a push to main is a production deploy too, even when
// the same workflow deploys QA from other branches. Deploys it cannot
// classify are reported as evidence and left out of the score.
func ProdDeployUsesEnvironment(fsys fs.FS, options model.Options) model.Result {
	detect, err := parseDetection(options)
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
	missingAny := false
	var evidence []model.Evidence
	for _, wf := range workflows {
		target, ok := detect.target(wf)
		if !ok || target.class == gha.ClassQA {
			continue
		}
		if target.class == gha.ClassUnclassified {
			evidence = append(evidence, model.Evidence{Path: wf.Path, Line: wf.OnLine, Message: unclassifiedEvidence})
			continue
		}
		jobs := target.jobs
		deploys++
		missing, unverifiable := 0, 0
		for _, job := range jobs {
			state := jobEnvironment(job, byPath, map[string]bool{})
			switch state {
			case environmentDeclared:
				continue
			case environmentUnverifiable:
				unverifiable++
			case environmentMissing:
				missing++
			}
			evidence = append(evidence, model.Evidence{Path: wf.Path, Line: job.Line, Message: environmentEvidence(job, state, detect.rule)})
		}
		missingAny = missingAny || missing > 0
		switch {
		case missing+unverifiable == 0:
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
		if !missingAny {
			result.Summary = "production deploys call external reusable workflows whose environment is not verifiable offline"
		}
		result.Recipe = "github-actions/prod-environment-reviewers"
	}
	return result
}

// jobEnvironment reports whether job declares an environment. GitHub rejects
// `environment` on a job that calls a reusable workflow, so a call to a
// workflow of the repository takes the worst state of that workflow's deploy
// jobs, and a call to another repository's workflow is unverifiable. calling
// holds the callees being inspected, to stop on a cycle.
func jobEnvironment(job gha.Job, byPath map[string]gha.Workflow, calling map[string]bool) environmentState {
	if job.Environment != "" {
		return environmentDeclared
	}
	if job.Uses != "" && localCallee(job) == "" {
		return environmentUnverifiable
	}
	callee, ok := byPath[localCallee(job)]
	if !ok || calling[callee.Path] {
		return environmentMissing
	}
	calling[callee.Path] = true
	defer delete(calling, callee.Path)
	worst := environmentDeclared
	for _, calleeJob := range deployJobsToVerify(callee) {
		worst = max(worst, jobEnvironment(calleeJob, byPath, calling))
	}
	return worst
}

// localCallee returns the path of the repository workflow job calls, or "".
func localCallee(job gha.Job) string {
	if !strings.HasPrefix(job.Uses, "./") {
		return ""
	}
	return strings.TrimPrefix(job.Uses, "./")
}

func environmentEvidence(job gha.Job, state environmentState, rule gha.ReusableCallRule) string {
	callee := localCallee(job)
	switch {
	case state == environmentUnverifiable && callee != "":
		return fmt.Sprintf("production deploy job %q calls %s, which calls an external reusable workflow: %s", job.ID, callee, unverifiableReason)
	case state == environmentUnverifiable:
		return fmt.Sprintf("production deploy job %q calls the external reusable workflow %s: %s%s", job.ID, job.Uses, unverifiableReason, inputNote(job, rule))
	case callee != "":
		return fmt.Sprintf("production deploy job %q calls %s, whose deploy jobs declare no environment", job.ID, callee)
	default:
		return fmt.Sprintf("production deploy job %q declares no environment", job.ID)
	}
}

const unverifiableReason = "its environment is not verifiable offline (GitHub does not allow environment on caller jobs); see github-actions/prod-environment-reviewers"

// inputNote names the input that picks the environment of a reusable workflow
// call when it is not `environment`, so the reader knows which input carries
// the environment.
func inputNote(job gha.Job, rule gha.ReusableCallRule) string {
	input, ok := rule.EnvironmentInput(job)
	if !ok || strings.EqualFold(input, "environment") {
		return ""
	}
	return fmt.Sprintf("; it passes the environment as input %q instead of \"environment\"", input)
}
