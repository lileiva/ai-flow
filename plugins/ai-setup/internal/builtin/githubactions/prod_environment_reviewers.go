package githubactions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os/exec"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// prodEnvironment is a GitHub environment that production deploys use, with
// where the repository names it. A fallback environment is only a guess at
// the usual name, so its absence is not a finding.
type prodEnvironment struct {
	name     string
	at       model.Evidence
	fallback bool
}

// fallbackEnvironments are queried when neither the production deploys nor
// the prodEnvironments option name an environment.
var fallbackEnvironments = []string{"production", "prod"}

// ProdEnvironmentReviewers asks GitHub, through the gh CLI run from the
// repository directory, whether the environments of the production deploys
// require reviewers. It only reads: every gh api call is a GET.
func ProdEnvironmentReviewers(fsys fs.FS, options model.Options) model.Result {
	detect, err := parseDetection(options)
	if err != nil {
		return model.Error(err.Error())
	}
	workflows, err := gha.ReadAll(fsys)
	if err != nil {
		return model.Error(err.Error())
	}
	environments := uniqueEnvironments(append(prodEnvironments(workflows, detect), optionEnvironments(detect.rule)...))
	if err := exec.Command("gh", "auth", "status").Run(); err != nil {
		return model.Unavailable("gh is not authenticated; run gh auth login")
	}
	repo, failure := repositoryName()
	if failure != nil {
		return *failure
	}
	return reviewEnvironments(repo, environments)
}

func reviewEnvironments(repo string, environments []prodEnvironment) model.Result {
	reviewed, protected := 0, 0
	var evidence []model.Evidence
	for _, env := range environments {
		endpoint := "repos/" + repo + "/environments/" + url.PathEscape(env.name)
		body, ghErr := runGh("api", endpoint)
		if ghErr != nil && !ghErr.notFound() {
			return ghErr.result()
		}
		if ghErr != nil && env.fallback {
			continue
		}
		reviewed++
		ev := env.at
		if ghErr != nil {
			ev.Message = fmt.Sprintf("environment %q does not exist (HTTP 404)", env.name)
			evidence = append(evidence, ev)
			continue
		}
		hasReviewers, err := requiresReviewers(body)
		if err != nil {
			return model.Error(fmt.Sprintf("gh api %s returned an unexpected environment: %v", endpoint, err))
		}
		if hasReviewers {
			protected++
			continue
		}
		ev.Message = fmt.Sprintf("environment %q requires no reviewers", env.name)
		evidence = append(evidence, ev)
	}
	if reviewed == 0 {
		result := model.Fail()
		result.Summary = "no production environment exists"
		result.Evidence = []model.Evidence{{Path: ".", Message: `no environment named "production" or "prod"; name it in the github-actions option prodEnvironments`}}
		result.Recipe = recipeProdEnvironmentReviewers
		return result
	}
	result := model.Graded(protected, reviewed)
	result.Evidence = evidence
	if protected < reviewed {
		result.Summary = fmt.Sprintf("%d of %d production environment(s) require no reviewers", reviewed-protected, reviewed)
		result.Recipe = recipeProdEnvironmentReviewers
	}
	return result
}

const recipeProdEnvironmentReviewers = "github-actions/prod-environment-reviewers"

// repositoryName asks gh for the owner/name of the repository in the working
// directory.
func repositoryName() (string, *model.Result) {
	out, ghErr := runGh("repo", "view", "--json", "nameWithOwner")
	if ghErr != nil {
		result := ghErr.result()
		return "", &result
	}
	var repo struct {
		NameWithOwner string `json:"nameWithOwner"`
	}
	if err := json.Unmarshal(out, &repo); err != nil || repo.NameWithOwner == "" {
		result := model.Error("gh repo view returned no nameWithOwner")
		return "", &result
	}
	return repo.NameWithOwner, nil
}

// prodEnvironments lists, in workflow order, the environments that
// production deploy jobs declare, directly or in the repository workflow
// they call, or pass literally to an external reusable workflow.
func prodEnvironments(workflows []gha.Workflow, detect detection) []prodEnvironment {
	byPath := make(map[string]gha.Workflow, len(workflows))
	for _, wf := range workflows {
		byPath[wf.Path] = wf
	}
	var environments []prodEnvironment
	for _, wf := range workflows {
		if target, ok := detect.target(wf); ok && target.class == gha.ClassProd {
			environments = append(environments, deployEnvironments(wf.Path, target.jobs, byPath, detect.rule, map[string]bool{})...)
		}
	}
	return environments
}

// deployEnvironments lists the environments of the deploy jobs of the
// workflow at path. An expression names an environment only at run time, so
// it is left out. calling holds the callees being inspected, to stop on a
// cycle.
func deployEnvironments(path string, jobs []gha.Job, byPath map[string]gha.Workflow, rule gha.ReusableCallRule, calling map[string]bool) []prodEnvironment {
	var environments []prodEnvironment
	for _, job := range jobs {
		at := model.Evidence{Path: path, Line: job.Line}
		if job.Environment != "" {
			if !strings.Contains(job.Environment, "${{") {
				environments = append(environments, prodEnvironment{name: job.Environment, at: at})
			}
			continue
		}
		if job.Uses != "" && localCallee(job) == "" {
			if name, ok := rule.LiteralEnvironment(job); ok {
				environments = append(environments, prodEnvironment{name: name, at: at})
			}
			continue
		}
		callee, ok := byPath[localCallee(job)]
		if !ok || calling[callee.Path] {
			continue
		}
		calling[callee.Path] = true
		environments = append(environments, deployEnvironments(callee.Path, deployJobsToVerify(callee), byPath, rule, calling)...)
		delete(calling, callee.Path)
	}
	return environments
}

// optionEnvironments lists the environment names of the prodEnvironments
// option, to check besides those the workflows declare.
func optionEnvironments(rule gha.ReusableCallRule) []prodEnvironment {
	environments := make([]prodEnvironment, 0, len(rule.ProdEnvironments))
	for _, name := range rule.ProdEnvironments {
		environments = append(environments, prodEnvironment{name: name, at: model.Evidence{Path: "."}})
	}
	return environments
}

// uniqueEnvironments keeps the first mention of each environment, or the
// fallback environments when there is none.
func uniqueEnvironments(mentions []prodEnvironment) []prodEnvironment {
	if len(mentions) == 0 {
		for _, name := range fallbackEnvironments {
			mentions = append(mentions, prodEnvironment{name: name, at: model.Evidence{Path: "."}, fallback: true})
		}
	}
	seen := map[string]bool{}
	var environments []prodEnvironment
	for _, env := range mentions {
		if !seen[env.name] {
			seen[env.name] = true
			environments = append(environments, env)
		}
	}
	return environments
}

// requiresReviewers reports whether a GitHub environment, as the REST API
// returns it, has a required-reviewers rule naming at least one reviewer.
func requiresReviewers(environment []byte) (bool, error) {
	var env struct {
		ProtectionRules []struct {
			Type      string            `json:"type"`
			Reviewers []json.RawMessage `json:"reviewers"`
		} `json:"protection_rules"`
	}
	if err := json.Unmarshal(environment, &env); err != nil {
		return false, err
	}
	for _, rule := range env.ProtectionRules {
		if rule.Type == "required_reviewers" && len(rule.Reviewers) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// ghError is a gh call that failed, with what gh wrote to stderr.
type ghError struct {
	call   string
	stderr string
}

func runGh(args ...string) ([]byte, *ghError) {
	var stderr bytes.Buffer
	cmd := exec.Command("gh", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		said := strings.TrimSpace(stderr.String())
		if said == "" {
			said = err.Error()
		}
		return nil, &ghError{call: strings.Join(args, " "), stderr: said}
	}
	return out, nil
}

// notFound reports a GitHub API 404, which gh signals only in its message.
func (e *ghError) notFound() bool {
	return strings.Contains(e.stderr, "(HTTP 404)")
}

func (e *ghError) result() model.Result {
	result := model.Error("gh " + e.call + " failed")
	result.Evidence = []model.Evidence{{Path: ".", Message: e.stderr}}
	return result
}
