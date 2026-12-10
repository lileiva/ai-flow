// Package runner executes checks as processes under the check-result
// contract.
package runner

import (
	"context"
	"os/exec"
)

// selfArg0 in a check's run argv stands for the running ai-setup binary.
const selfArg0 = "ai-setup"

// Spec describes one check run. Self is the path of the ai-setup binary
// that replaces a leading "ai-setup" in Argv.
type Spec struct {
	CheckID string
	Argv    []string
	Repo    string
	Self    string
	Offline bool
}

func execute(ctx context.Context, s Spec) ([]byte, error) {
	name := s.Argv[0]
	if name == selfArg0 {
		name = s.Self
	}
	cmd := exec.CommandContext(ctx, name, s.Argv[1:]...)
	cmd.Dir = s.Repo
	return cmd.Output()
}
