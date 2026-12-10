// Package runner executes checks as processes under the check-result
// contract.
package runner

import (
	"context"
	"encoding/json"
	"os/exec"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// selfArg0 in a check's run argv stands for the running ai-setup binary.
const selfArg0 = "ai-setup"

// Spec describes one check run. Repo is the absolute path of the audited
// repository, Self the path of the ai-setup binary that replaces a leading
// "ai-setup" in Argv, and Options the JSON object handed to the check
// (empty means {}).
type Spec struct {
	CheckID string
	Argv    []string
	Repo    string
	Self    string
	Offline bool
	Options json.RawMessage
}

// RunOne runs one check and returns its result.
func RunOne(ctx context.Context, s Spec) model.Result {
	stdout, err := execute(ctx, s)
	if err != nil {
		return model.Error(err.Error())
	}
	return decode(stdout)
}

func execute(ctx context.Context, s Spec) ([]byte, error) {
	name := s.Argv[0]
	if name == selfArg0 {
		name = s.Self
	}
	cmd := exec.CommandContext(ctx, name, s.Argv[1:]...)
	cmd.Dir = s.Repo
	cmd.Env = checkEnv(s)
	return cmd.Output()
}
