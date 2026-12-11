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

// stubCurl puts a curl on PATH that logs each call and fails, so any
// download attempt is both recorded and harmless. The testdata stubs follow
// it, so uname still reports the test platform.
func stubCurl(t *testing.T, tree launcherTree) (pathEnv, log string) {
	t.Helper()
	stubs := filepath.Join(tree.dir, "stubs")
	log = filepath.Join(tree.dir, "curl.log")
	writeExecutable(t, filepath.Join(stubs, "curl"), "#!/bin/sh\necho \"$*\" >> '"+log+"'\nexit 1\n")
	return "PATH=" + strings.Join([]string{stubs, absPath(t, stubsDir), os.Getenv("PATH")}, string(os.PathListSeparator)), log
}

type result struct {
	exit   int
	stderr string
}

func runLauncher(t *testing.T, tree launcherTree, env []string, args ...string) result {
	t.Helper()
	return run(t, tree, exec.Command("sh", append([]string{tree.launcher}, args...)...), env)
}

// runLauncherWithUmask runs the launcher from a shell whose umask is umask.
func runLauncherWithUmask(t *testing.T, tree launcherTree, umask string, env []string, args ...string) result {
	t.Helper()
	script := `umask "$1" && shift && exec sh "$@"`
	argv := append([]string{"-c", script, "sh", umask, tree.launcher}, args...)
	return run(t, tree, exec.Command("sh", argv...), env)
}

func run(t *testing.T, tree launcherTree, cmd *exec.Cmd, env []string) result {
	t.Helper()
	var stderr bytes.Buffer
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

func TestLauncherNoReleaseYet(t *testing.T) {
	tree := newLauncherTree(t)
	pathEnv, curlLog := stubCurl(t, tree)

	got := runLauncher(t, tree, []string{pathEnv}, "audit", "x")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	if !strings.Contains(got.stderr, "set AI_SETUP_BIN") {
		t.Errorf("stderr = %q, want it to contain %q", got.stderr, "set AI_SETUP_BIN")
	}
	if _, err := os.Stat(curlLog); err == nil {
		t.Errorf("curl was called without a release")
	}
}

func TestLauncherPropagatesExit(t *testing.T) {
	tree := newLauncherTree(t)
	bin, _ := fakeBinary(t, tree, 1)

	got := runLauncher(t, tree, []string{"AI_SETUP_BIN=" + bin}, "ratchet", "x")

	if got.exit != 1 {
		t.Errorf("exit = %d, want 1", got.exit)
	}
}

func TestLauncherNoCurlWithBin(t *testing.T) {
	tree := newLauncherTree(t)
	bin, _ := fakeBinary(t, tree, 0)
	pathEnv, curlLog := stubCurl(t, tree)

	got := runLauncher(t, tree, []string{pathEnv, "AI_SETUP_BIN=" + bin}, "audit", "x")

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	if calls, err := os.ReadFile(curlLog); err == nil {
		t.Errorf("curl calls = %q, want none", calls)
	}
}
