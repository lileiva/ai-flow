package distribution_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sha256Of(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func assertNotRun(t *testing.T, tree launcherTree, got result) {
	t.Helper()
	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	if _, err := os.Stat(filepath.Join(tree.dir, "ran.marker")); err == nil {
		t.Errorf("marker exists, want binary not executed")
	}
}

// assertNothingCached fails when the version's cache dir holds any file,
// neither the binary nor a leftover temporary download.
func assertNothingCached(t *testing.T, tree launcherTree) {
	t.Helper()
	versionDir := filepath.Dir(cachedBinary(pluginCache(tree)))
	left, err := os.ReadDir(versionDir)
	if err != nil {
		t.Fatalf("reading %s: %v", versionDir, err)
	}
	for _, f := range left {
		t.Errorf("cache keeps %s, want nothing cached", f.Name())
	}
}

func TestLauncherHashMismatchAborts(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	tampered := tamperedRelease(t, tree)
	env, _ := downloadEnv(t, tree, tampered)
	env = append(env, "CLAUDE_PLUGIN_DATA="+pluginData(tree))

	got := runLauncher(t, tree, env, "audit", "x")

	assertNotRun(t, tree, got)
	assertNothingCached(t, tree)
	url := "https://github.com/lileiva/ai-flow/releases/download/ai-setup--v0.0.0-test/" + testAsset
	for _, want := range []string{url, "expected " + sha256Of(t, fakeRelease), "got " + sha256Of(t, tampered)} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
}

// partialCurl puts a curl on PATH that writes the first bytes of the fake
// release to its -o file and then fails as curl does on a broken transfer.
func partialCurl(t *testing.T, tree launcherTree) (pathEnv string) {
	t.Helper()
	stubs := filepath.Join(tree.dir, "partial-stubs")
	writeExecutable(t, filepath.Join(stubs, "curl"), `#!/bin/sh
while [ $# -gt 0 ]; do
	[ "$1" = -o ] && out=$2
	shift
done
head -c 10 '`+absPath(t, fakeRelease)+`' > "$out"
exit 22
`)
	return "PATH=" + strings.Join([]string{stubs, absPath(t, stubsDir), os.Getenv("PATH")}, string(os.PathListSeparator))
}

func TestLauncherPartialDownloadNoCacheFile(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env := []string{partialCurl(t, tree), "CLAUDE_PLUGIN_DATA=" + pluginData(tree)}

	got := runLauncher(t, tree, env, "audit", "x")

	assertNotRun(t, tree, got)
	assertNothingCached(t, tree)
}

// A failed download, such as the 404 of a tag whose release is not published
// yet, names what the launcher tried and the way out for development.
func TestLauncherDownloadFailureNamesVersionAndURL(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	failingCurl, _ := stubCurl(t, tree)
	env := []string{failingCurl, "CLAUDE_PLUGIN_DATA=" + pluginData(tree)}

	got := runLauncher(t, tree, env, "audit", "x")

	assertNotRun(t, tree, got)
	assertNothingCached(t, tree)
	url := "https://github.com/lileiva/ai-flow/releases/download/ai-setup--v0.0.0-test/" + testAsset
	for _, want := range []string{
		"ai-setup: cannot download ai-setup 0.0.0-test from " + url,
		"the release may not be published yet",
		"AI_SETUP_BIN",
	} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
		}
	}
}

func TestLauncherCorruptCacheRedownloads(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, curlLog := pluginDataEnv(t, tree)
	cached := cachedBinary(pluginCache(tree))
	writeExecutable(t, cached, "#!/bin/sh\nprintf 'corrupt cache ran\\n' > ran.marker\n")

	got := runLauncher(t, tree, env, "audit", "x")

	if args := ranWith(t, tree, got); args != "audit x" {
		t.Errorf("ran %q, want the verified release with %q", args, "audit x")
	}
	if calls := curlCalls(t, curlLog); len(calls) != 1 {
		t.Errorf("curl calls = %q, want 1 download replacing the corrupt binary", calls)
	}
	if sum := sha256Of(t, cached); sum != sha256Of(t, fakeRelease) {
		t.Errorf("cached binary sha256 = %s, want the release's %s", sum, sha256Of(t, fakeRelease))
	}
}
