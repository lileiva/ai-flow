package distribution_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const launcherSource = "../../scripts/ai-setup"

// launcherTree is a throwaway plugin root holding only scripts/ai-setup, so
// no release/checksums.json exists unless a test adds one.
type launcherTree struct {
	launcher string
	dir      string
}

func newLauncherTree(t *testing.T) launcherTree {
	t.Helper()
	root := t.TempDir()
	src, err := os.ReadFile(launcherSource)
	if err != nil {
		t.Fatalf("reading launcher: %v", err)
	}
	launcher := filepath.Join(root, "scripts", "ai-setup")
	writeExecutable(t, launcher, string(src))
	return launcherTree{launcher: launcher, dir: root}
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

// fakeBinary writes a script that records its arguments in marker and exits
// with the given code.
func fakeBinary(t *testing.T, tree launcherTree, exit int) (bin, marker string) {
	t.Helper()
	bin = filepath.Join(tree.dir, "fake", "ai-setup")
	marker = filepath.Join(tree.dir, "fake", "marker")
	writeExecutable(t, bin, "#!/bin/sh\nprintf '%s' \"$*\" > '"+marker+"'\nexit "+strconv.Itoa(exit)+"\n")
	return bin, marker
}

type result struct {
	exit   int
	stderr string
}

func runLauncher(t *testing.T, tree launcherTree, env []string, args ...string) result {
	t.Helper()
	var stderr bytes.Buffer
	cmd := exec.Command("sh", append([]string{tree.launcher}, args...)...)
	cmd.Dir = tree.dir
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + tree.dir}, env...)
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running launcher: %v", err)
	}
	return result{exit: cmd.ProcessState.ExitCode(), stderr: stderr.String()}
}

func TestLauncherExecsAISetupBin(t *testing.T) {
	tree := newLauncherTree(t)
	bin, marker := fakeBinary(t, tree, 0)

	got := runLauncher(t, tree, []string{"AI_SETUP_BIN=" + bin}, "audit", "x")

	args, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("marker missing: %v (exit %d, stderr %q)", err, got.exit, got.stderr)
	}
	if strings.TrimSpace(string(args)) != "audit x" {
		t.Errorf("args = %q, want %q", args, "audit x")
	}
}
