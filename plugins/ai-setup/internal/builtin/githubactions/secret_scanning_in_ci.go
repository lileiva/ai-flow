package githubactions

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const secretScanningRecipe = "github-actions/secret-scanning"

var (
	// scannerActions are lowercase: GitHub owner and repository names are
	// case-insensitive.
	scannerActions = []string{
		"gitleaks/gitleaks-action",
		"zricethezav/gitleaks-action",
		"trufflesecurity/trufflehog",
		"gitguardian/ggshield-action",
	}
	scannerCommands    = []string{"gitleaks", "trufflehog", "ggshield", "detect-secrets"}
	commandPrefixes    = []string{"sudo", "exec", "npx"}
	commandSeparatorRE = regexp.MustCompile(`\|\||&&|;|\|`)
	ignoredFailureRE   = regexp.MustCompile(`\|\|\s*(true|exit\s+0)\s*$`)
	lineContinuationRE = regexp.MustCompile(`\\\n\s*`)
)

// SecretScanningInCI passes when a workflow started by pull_request or push
// runs a secret scanner whose failure fails the run, and warns when every such
// scanner is advisory: continue-on-error, or its failure ignored with
// `|| true`.
func SecretScanningInCI(fsys fs.FS, _ model.Options) model.Result {
	workflows, err := gha.ReadAll(fsys)
	if err != nil {
		return model.Error(err.Error())
	}
	var advisory []model.Evidence
	for _, wf := range workflows {
		if !scansChanges(wf) {
			continue
		}
		for _, job := range wf.Jobs {
			for _, step := range job.Steps {
				scanLine, ok := scannerRun(step)
				if !ok {
					continue
				}
				reason, isAdvisory := advisoryReason(job, step, scanLine)
				if !isAdvisory {
					return model.Pass()
				}
				advisory = append(advisory, model.Evidence{
					Path:    wf.Path,
					Line:    job.Line,
					Message: fmt.Sprintf("secret scanner in job %q is advisory: %s", job.ID, reason),
				})
			}
		}
	}
	if len(advisory) > 0 {
		result := model.Warn(0.5)
		result.Summary = "secret scanning runs only in advisory mode; make it fail the run"
		result.Evidence = advisory
		result.Recipe = secretScanningRecipe
		return result
	}
	result := model.Fail()
	result.Summary = "no workflow runs a secret scanner on pull_request or push"
	result.Recipe = secretScanningRecipe
	return result
}

// scansChanges reports whether wf runs on proposed or pushed changes.
func scansChanges(wf gha.Workflow) bool {
	return slices.Contains(wf.On.Events, "pull_request") || slices.Contains(wf.On.Events, "push")
}

// scannerRun reports whether step runs a secret scanner and, for a script,
// returns the script line that invokes it.
func scannerRun(step gha.Step) (scanLine string, ok bool) {
	uses := strings.ToLower(step.Uses)
	if slices.ContainsFunc(scannerActions, func(action string) bool { return strings.HasPrefix(uses, action) }) {
		return "", true
	}
	return scannerLine(step.Run)
}

// scannerLine returns the first script line with a command that invokes a
// secret scanner, so that `echo gitleaks` or a download of the scanner does
// not count. Continued lines are joined first.
func scannerLine(script string) (string, bool) {
	for _, line := range strings.Split(lineContinuationRE.ReplaceAllString(script, " "), "\n") {
		for _, command := range commandSeparatorRE.Split(line, -1) {
			if slices.Contains(scannerCommands, programName(command)) {
				return line, true
			}
		}
	}
	return "", false
}

// programName is the base name of the program a shell command runs, past a
// sudo, exec or npx prefix.
func programName(command string) string {
	words := strings.Fields(command)
	for len(words) > 1 && slices.Contains(commandPrefixes, words[0]) {
		words = words[1:]
	}
	if len(words) == 0 {
		return ""
	}
	return path.Base(strings.Trim(words[0], `"'`))
}

// advisoryReason tells why a scanner failure would not fail the run. A
// continue-on-error expression counts as advisory because it may be true.
func advisoryReason(job gha.Job, step gha.Step, scanLine string) (string, bool) {
	switch {
	case continuesOnError(step.ContinueOnError):
		return "the step has continue-on-error", true
	case continuesOnError(job.ContinueOnError):
		return "the job has continue-on-error", true
	case ignoredFailureRE.MatchString(scanLine):
		return "its failure is ignored with || true or || exit 0", true
	}
	return "", false
}

func continuesOnError(value string) bool {
	return value != "" && !strings.EqualFold(value, "false")
}
