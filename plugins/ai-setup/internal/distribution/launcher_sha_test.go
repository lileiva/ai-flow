package distribution_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// launcherTools are the host programs the launcher and the curl stub need,
// leaving out every sha256 tool.
var launcherTools = []string{"sh", "sed", "dirname", "mkdir", "mktemp", "chmod", "mv", "rm", "cp"}

// toolsPathEnv gives the launcher a PATH holding only launcherTools, extra
// host programs and the uname and curl stubs, so a test decides which sha256
// tool exists.
func toolsPathEnv(t *testing.T, tree launcherTree, extra ...string) string {
	t.Helper()
	stubs := []string{filepath.Join(absPath(t, stubsDir), "uname"), filepath.Join(absPath(t, stubsDir), "curl")}
	return onlyToolsPath(t, filepath.Join(tree.dir, "tools"), append(launcherTools, extra...), stubs)
}

// onlyToolsPath fills dir with symlinks to the host programs named in host
// and to the stub files in stubs, and returns a PATH holding only dir. The
// test is skipped when the host lacks one of the programs.
func onlyToolsPath(t *testing.T, dir string, host, stubs []string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("creating %s: %v", dir, err)
	}
	link := func(target, name string) {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatalf("linking %s: %v", name, err)
		}
	}
	for _, tool := range host {
		found, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("%s is not installed on this host", tool)
		}
		link(found, tool)
	}
	for _, stub := range stubs {
		link(stub, filepath.Base(stub))
	}
	return "PATH=" + dir
}

func TestLauncherShasumFallback(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, _ := pluginDataEnv(t, tree)
	env = append(env, toolsPathEnv(t, tree, "shasum"))

	got := runLauncher(t, tree, env, "audit", "x")

	if args := ranWith(t, tree, got); args != "audit x" {
		t.Errorf("args = %q, want %q", args, "audit x")
	}
	if sum := sha256Of(t, cachedBinary(pluginCache(tree))); sum != sha256Of(t, fakeRelease) {
		t.Errorf("cached binary sha256 = %s, want the release's %s", sum, sha256Of(t, fakeRelease))
	}
}

func TestLauncherNoShaToolAborts(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, curlLog := pluginDataEnv(t, tree)
	env = append(env, toolsPathEnv(t, tree))

	got := runLauncher(t, tree, env, "audit", "x")

	assertNotRun(t, tree, got)
	for _, want := range []string{"ai-setup: ", "sha256sum", "shasum"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
	if calls := curlCalls(t, curlLog); calls != nil {
		t.Errorf("curl calls = %q, want none when nothing can verify the download", calls)
	}
}
