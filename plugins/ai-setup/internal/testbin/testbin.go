// Package testbin locates the ai-setup binary that process tests execute.
package testbin

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// binEnv lets tests/coverage.sh supply a binary built with -cover, so
// subprocess runs count towards coverage.
const binEnv = "AI_SETUP_TEST_BIN"

const mainPackage = "github.com/lileiva/ai-flow/plugins/ai-setup/cmd/ai-setup"

// Path returns $AI_SETUP_TEST_BIN when set; otherwise it builds the binary
// into a per-process temporary directory.
func Path() (string, error) {
	if bin := os.Getenv(binEnv); bin != "" {
		return bin, nil
	}
	out := filepath.Join(os.TempDir(), fmt.Sprintf("ai-setup-testbin-%d", os.Getpid()), "ai-setup")
	return build(".", out)
}

func build(dir, out string) (string, error) {
	cmd := exec.Command("go", "build", "-o", out, mainPackage)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build %s: %w\n%s", mainPackage, err, output)
	}
	return out, nil
}
