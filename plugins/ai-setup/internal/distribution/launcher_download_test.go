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
	curlLog = filepath.Join(tree.dir, "downloads.log")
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

// pluginDataEnv is the environment a skill gives the launcher: the download
// stubs plus CLAUDE_PLUGIN_DATA inside the tree.
func pluginDataEnv(t *testing.T, tree launcherTree) (env []string, curlLog string) {
	t.Helper()
	env, curlLog = downloadEnv(t, tree, fakeRelease)
	return append(env, "CLAUDE_PLUGIN_DATA="+pluginData(tree)), curlLog
}

func pluginData(tree launcherTree) string {
	return filepath.Join(tree.dir, "data")
}

// pluginCache is the cache the launcher uses under CLAUDE_PLUGIN_DATA.
func pluginCache(tree launcherTree) string {
	return filepath.Join(pluginData(tree), "bin")
}

// cachedBinary is where the launcher keeps the test release under cacheDir.
func cachedBinary(cacheDir string) string {
	return filepath.Join(cacheDir, testVersion, testAsset)
}

func curlCalls(t *testing.T, curlLog string) []string {
	t.Helper()
	calls, err := os.ReadFile(curlLog)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(calls)), "\n")
}

func TestLauncherDownloadsOnFirstUse(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, _ := pluginDataEnv(t, tree)

	got := runLauncher(t, tree, env, "audit", "x")

	if args := ranWith(t, tree, got); args != "audit x" {
		t.Errorf("args = %q, want %q", args, "audit x")
	}
}

func TestLauncherCachesWith755(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, _ := pluginDataEnv(t, tree)

	got := runLauncherWithUmask(t, tree, "077", env, "audit", "x")

	ranWith(t, tree, got)
	info, err := os.Stat(cachedBinary(pluginCache(tree)))
	if err != nil {
		t.Fatalf("cached binary: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o755 {
		t.Errorf("cached binary mode = %v, want %v", mode, os.FileMode(0o755))
	}
}

func TestLauncherSecondRunNoNetwork(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, _ := pluginDataEnv(t, tree)
	ranWith(t, tree, runLauncher(t, tree, env, "audit", "first"))
	failingCurl, curlLog := stubCurl(t, tree)

	got := runLauncher(t, tree, append(env, failingCurl), "audit", "second")

	if calls := curlCalls(t, curlLog); calls != nil {
		t.Errorf("curl called on second run: %q", calls)
	}
	if args := ranWith(t, tree, got); args != "audit second" {
		t.Errorf("args = %q, want %q", args, "audit second")
	}
}

func TestLauncherCacheDirPrecedence(t *testing.T) {
	cases := []struct {
		name string
		set  []string
		want func(dir string) string
	}{
		{"AI_SETUP_CACHE_DIR first", []string{"AI_SETUP_CACHE_DIR", "CLAUDE_PLUGIN_DATA", "XDG_CACHE_HOME"},
			func(dir string) string { return filepath.Join(dir, "AI_SETUP_CACHE_DIR") }},
		{"then CLAUDE_PLUGIN_DATA/bin", []string{"CLAUDE_PLUGIN_DATA", "XDG_CACHE_HOME"},
			func(dir string) string { return filepath.Join(dir, "CLAUDE_PLUGIN_DATA", "bin") }},
		{"then XDG_CACHE_HOME/ai-setup/bin", []string{"XDG_CACHE_HOME"},
			func(dir string) string { return filepath.Join(dir, "XDG_CACHE_HOME", "ai-setup", "bin") }},
		{"else HOME/.cache/ai-setup/bin", nil,
			func(dir string) string { return filepath.Join(dir, ".cache", "ai-setup", "bin") }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tree := newLauncherTree(t)
			withRelease(t, tree)
			env, _ := downloadEnv(t, tree, fakeRelease)
			for _, name := range c.set {
				env = append(env, name+"="+filepath.Join(tree.dir, name))
			}

			got := runLauncher(t, tree, env, "audit", "x")

			ranWith(t, tree, got)
			if _, err := os.Stat(cachedBinary(c.want(tree.dir))); err != nil {
				t.Errorf("cached binary: %v", err)
			}
		})
	}
}

func TestLauncherDownloadBaseOverride(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, curlLog := pluginDataEnv(t, tree)
	env = append(env, "AI_SETUP_DOWNLOAD_BASE=https://mirror.example/ai-flow")

	got := runLauncher(t, tree, env, "audit", "x")

	ranWith(t, tree, got)
	calls := curlCalls(t, curlLog)
	wantURL := "https://mirror.example/ai-flow/ai-setup--v0.0.0-test/" + testAsset
	if len(calls) != 1 || !strings.HasSuffix(calls[0], " "+wantURL) {
		t.Errorf("curl calls = %q, want one fetching %s", calls, wantURL)
	}
}

// tamperedRelease is the fake release with one more line, so its sha256 no
// longer matches the committed checksums.
func tamperedRelease(t *testing.T, tree launcherTree) string {
	t.Helper()
	fake, err := os.ReadFile(fakeRelease)
	if err != nil {
		t.Fatalf("reading %s: %v", fakeRelease, err)
	}
	path := filepath.Join(tree.dir, "tampered-ai-setup")
	writeExecutable(t, path, string(fake)+"# tampered\n")
	return path
}

func TestLauncherVerifiesDownloadAgainstCommittedChecksums(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, _ := downloadEnv(t, tree, tamperedRelease(t, tree))
	env = append(env, "CLAUDE_PLUGIN_DATA="+pluginData(tree))

	got := runLauncher(t, tree, env, "audit", "x")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	if _, err := os.Stat(filepath.Join(tree.dir, "ran.marker")); err == nil {
		t.Errorf("marker exists, want binary not executed")
	}
	if _, err := os.Stat(cachedBinary(pluginCache(tree))); err == nil {
		t.Errorf("unverified binary left in the cache")
	}
}

func TestLauncherURLAndAssetName(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, curlLog := pluginDataEnv(t, tree)

	got := runLauncher(t, tree, env, "audit", "x")

	ranWith(t, tree, got)
	calls := curlCalls(t, curlLog)
	if len(calls) != 1 {
		t.Fatalf("curl calls = %q, want 1", calls)
	}
	wantURL := "https://github.com/lileiva/ai-flow/releases/download/ai-setup--v0.0.0-test/" + testAsset
	if !strings.HasSuffix(calls[0], " "+wantURL) {
		t.Errorf("curl call = %q, want it to fetch %s", calls[0], wantURL)
	}
	for _, flag := range []string{"-fsSL", "--proto =https", "--tlsv1.2"} {
		if !strings.Contains(calls[0], flag) {
			t.Errorf("curl call = %q, want flag %q", calls[0], flag)
		}
	}
}
