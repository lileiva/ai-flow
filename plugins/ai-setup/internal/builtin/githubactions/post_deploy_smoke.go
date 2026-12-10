package githubactions

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

var (
	smokeRE        = regexp.MustCompile(`(?i)\b(smoke|health\s*-?check|healthz|readiness|liveness|e2e|verify|verification|post-deploy|synthetic)\b`)
	curlRE         = regexp.MustCompile(`(^|\s)curl\s`)
	curlFailFlagRE = regexp.MustCompile(`\s(--fail|-[A-Za-z]*f[A-Za-z]*)(\s|$)`)
	probeURLRE     = regexp.MustCompile(`https?://\S*/(health|version|ready)`)
)

// PostDeploySmoke passes when every QA and production deploy workflow is
// followed by a smoke test or health check: a job that needs the deploy job,
// or a workflow that a completed run of the deploy starts. Deploys it cannot
// classify are reported as evidence and left out of the score.
func PostDeploySmoke(fsys fs.FS, options model.Options) model.Result {
	overrides, err := gha.ParseOverrides(options)
	if err != nil {
		return model.Error(err.Error())
	}
	workflows, err := gha.ReadAll(fsys)
	if err != nil {
		return model.Error(err.Error())
	}
	deploys, notSmoked, points := 0, 0, 0
	var evidence []model.Evidence
	for _, wf := range workflows {
		if !gha.IsDeploy(wf) && !overrides.ListsDeploy(wf.Path) {
			continue
		}
		if gha.Classify(wf, overrides) == gha.ClassUnclassified {
			evidence = append(evidence, model.Evidence{Path: wf.Path, Line: wf.OnLine, Message: unclassifiedEvidence})
			continue
		}
		deploys++
		jobs := deployJobsToVerify(wf)
		unsmoked := unsmokedJobs(wf, jobs)
		if len(unsmoked) == 0 || slices.ContainsFunc(workflows, func(other gha.Workflow) bool { return smokesAfter(other, wf) }) {
			points += 2
			continue
		}
		if len(unsmoked) < len(jobs) {
			points++
		}
		notSmoked++
		evidence = append(evidence, model.Evidence{Path: wf.Path, Line: wf.OnLine, Message: noSmokeEvidence(unsmoked)})
	}
	if deploys == 0 {
		result := model.Skip("no QA or production deploy workflow")
		result.Evidence = evidence
		return result
	}
	result := model.Graded(points, 2*deploys)
	result.Evidence = evidence
	if notSmoked > 0 {
		result.Summary = "deploy workflows are not followed by a smoke test or health check"
	}
	return result
}

func noSmokeEvidence(jobs []string) string {
	return fmt.Sprintf("no smoke test or health check runs after deploy job(s) %q", jobs)
}

// deployJobsToVerify returns the deploy jobs of wf, leaving out the jobs that
// verify an earlier job: a smoke job often runs `kubectl rollout status`, and
// when no job looks like a deploy every job is one.
func deployJobsToVerify(wf gha.Workflow) []gha.Job {
	verifiesEarlierJob := func(job gha.Job) bool {
		return runsSmoke(job) && len(gha.Ancestors(wf, job)) > 0
	}
	jobs := slices.DeleteFunc(slices.Clone(gha.DeployJobs(wf)), verifiesEarlierJob)
	if len(jobs) == 0 {
		jobs = slices.DeleteFunc(slices.Clone(wf.Jobs), verifiesEarlierJob)
	}
	return jobs
}

// unsmokedJobs lists the ids of the jobs that no job needing them verifies.
func unsmokedJobs(wf gha.Workflow, jobs []gha.Job) []string {
	var ids []string
	for _, job := range jobs {
		if !slices.ContainsFunc(gha.Descendants(wf, job), runsSmoke) {
			ids = append(ids, job.ID)
		}
	}
	return ids
}

// smokesAfter reports whether other runs a smoke test once a run of deploy
// completes.
func smokesAfter(other, deploy gha.Workflow) bool {
	return gha.StartsAfterRunOf(other, map[string]bool{deploy.Name: true}) && slices.ContainsFunc(other.Jobs, runsSmoke)
}

func runsSmoke(job gha.Job) bool {
	return slices.ContainsFunc(job.Steps, func(step gha.Step) bool {
		return smokeRE.MatchString(step.Name) || smokeRE.MatchString(step.Run) || smokeRE.MatchString(step.Uses) || probesHealth(step.Run)
	})
}

// probesHealth reports whether a script line runs curl so that it fails the
// step when a health, version or readiness endpoint does not answer.
func probesHealth(script string) bool {
	for _, line := range strings.Split(lineContinuationRE.ReplaceAllString(script, " "), "\n") {
		if curlRE.MatchString(line) && curlFailFlagRE.MatchString(line) && probeURLRE.MatchString(line) {
			return true
		}
	}
	return false
}
