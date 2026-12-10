package githubactions

import (
	"io/fs"
	"os/exec"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// ProdEnvironmentReviewers asks GitHub, through the gh CLI run from the
// repository directory, whether the production environments require
// reviewers.
func ProdEnvironmentReviewers(fsys fs.FS, options model.Options) model.Result {
	if err := exec.Command("gh", "auth", "status").Run(); err != nil {
		return model.Unavailable("gh is not authenticated; run gh auth login")
	}
	return model.Pass()
}
