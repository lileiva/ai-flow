package distribution_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testVersion = "0.0.0-test"
	testAsset   = "ai-setup_0.0.0-test_linux_amd64"
	// fakeRelease is the asset the curl stub serves; every asset in
	// checksumsFixture carries its sha256.
	fakeRelease      = "testdata/fake-ai-setup"
	checksumsFixture = "testdata/checksums.test.json"
	stubsDir         = "testdata/stubs"
)

func absPath(t *testing.T, rel string) string {
	t.Helper()
	abs, err := filepath.Abs(rel)
	if err != nil {
		t.Fatalf("resolving %s: %v", rel, err)
	}
	return abs
}

// withRelease gives the tree the test release/checksums.json.
func withRelease(t *testing.T, tree launcherTree) {
	t.Helper()
	sums, err := os.ReadFile(checksumsFixture)
	if err != nil {
		t.Fatalf("reading %s: %v", checksumsFixture, err)
	}
	path := filepath.Join(tree.dir, "release", "checksums.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, sums, 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

// downloadEnv stubs uname (Linux on x86_64) and curl, which serves payload
// whatever the URL and logs its arguments in curlLog.
func downloadEnv(t *testing.T, tree launcherTree, payload string) (env []string, curlLog string) {
	t.Helper()
	curlLog = filepath.Join(tree.dir, "curl.log")
	return []string{
		"PATH=" + absPath(t, stubsDir) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"STUB_CURL_LOG=" + curlLog,
		"STUB_CURL_PAYLOAD=" + absPath(t, payload),
	}, curlLog
}

// ranWith returns the arguments the fake release recorded, failing the test
// when it never ran.
func ranWith(t *testing.T, tree launcherTree, got result) string {
	t.Helper()
	args, err := os.ReadFile(filepath.Join(tree.dir, "ran.marker"))
	if err != nil {
		t.Fatalf("marker missing: %v (exit %d, stderr %q)", err, got.exit, got.stderr)
	}
	return strings.TrimSpace(string(args))
}

func TestLauncherDownloadsOnFirstUse(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, _ := downloadEnv(t, tree, fakeRelease)
	env = append(env, "CLAUDE_PLUGIN_DATA="+filepath.Join(tree.dir, "data"))

	got := runLauncher(t, tree, env, "audit", "x")

	if args := ranWith(t, tree, got); args != "audit x" {
		t.Errorf("args = %q, want %q", args, "audit x")
	}
}
