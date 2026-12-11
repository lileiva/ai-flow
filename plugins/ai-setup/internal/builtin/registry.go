// Package builtin maps official check ids to the Go functions that implement
// them, for the `ai-setup builtin <id>` subcommand.
package builtin

import (
	"io/fs"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/core"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/githubactions"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/nx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/tsnode"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// Func inspects a repository and reports a check result.
type Func func(fs.FS, model.Options) model.Result

var checks = map[string]Func{
	"core/agent-instructions-present":               core.AgentInstructionsPresent,
	"core/qa-verify-map-present":                    core.QAVerifyMapPresent,
	"github-actions/ci-on-pull-request":             githubactions.CIOnPullRequest,
	"github-actions/codeowners-present":             githubactions.CodeownersPresent,
	"github-actions/post-deploy-smoke":              githubactions.PostDeploySmoke,
	"github-actions/prod-deploy-uses-environment":   githubactions.ProdDeployUsesEnvironment,
	"github-actions/prod-environment-reviewers":     githubactions.ProdEnvironmentReviewers,
	"github-actions/qa-deploy-gated-on-ci":          githubactions.QADeployGatedOnCI,
	"github-actions/secret-scanning-in-ci":          githubactions.SecretScanningInCI,
	"nx-monorepo/module-boundaries-effective":       nx.ModuleBoundariesEffective,
	"typescript-node/coverage-threshold-configured": tsnode.CoverageThresholdConfigured,
	"typescript-node/escape-hatch-count":            tsnode.EscapeHatchCount,
}

// Lookup returns the builtin check registered under id.
func Lookup(id string) (Func, bool) {
	fn, ok := checks[id]
	return fn, ok
}
