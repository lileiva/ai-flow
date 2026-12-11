// Package core implements the checks of the core pack, which applies to every
// repository.
package core

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

var instructionFiles = []string{"CLAUDE.md", "AGENTS.md"}

// AgentInstructionsPresent passes when the repository root has a CLAUDE.md or
// AGENTS.md with some text in it. Files in subdirectories do not count.
func AgentInstructionsPresent(fsys fs.FS, _ model.Options) model.Result {
	var blank []model.Evidence
	for _, name := range instructionFiles {
		src, err := fs.ReadFile(fsys, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return model.Error(err.Error())
		}
		if strings.TrimSpace(string(src)) != "" {
			return model.Pass()
		}
		blank = append(blank, model.Evidence{Path: name, Message: name + " is blank"})
	}
	r := model.Fail()
	r.Summary = "no CLAUDE.md or AGENTS.md with instructions at the repository root"
	r.Evidence = blank
	return r
}
