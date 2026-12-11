package distribution_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var supportedTargets = []string{"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64"}

// platformEnv is downloadEnv with uname reporting system and machine.
func platformEnv(t *testing.T, tree launcherTree, system, machine string) (env []string, curlLog string) {
	t.Helper()
	env, curlLog = downloadEnv(t, tree, fakeRelease)
	return append(env,
		"CLAUDE_PLUGIN_DATA="+pluginData(tree),
		"STUB_UNAME_S="+system,
		"STUB_UNAME_M="+machine,
	), curlLog
}

// assertUnsupported checks that the launcher stopped before any download,
// listing the targets it supports.
func assertUnsupported(t *testing.T, tree launcherTree, got result, curlLog string) {
	t.Helper()
	assertNotRun(t, tree, got)
	for _, target := range supportedTargets {
		if !strings.Contains(got.stderr, target) {
			t.Errorf("stderr = %q, want it to list target %s", got.stderr, target)
		}
	}
	if calls := curlCalls(t, curlLog); calls != nil {
		t.Errorf("curl calls = %q, want none for an unsupported target", calls)
	}
}

func TestLauncherUnsupportedArch(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, curlLog := platformEnv(t, tree, "Linux", "riscv64")

	got := runLauncher(t, tree, env, "audit", "x")

	assertUnsupported(t, tree, got, curlLog)
}

func TestLauncherUnsupportedOS(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, curlLog := platformEnv(t, tree, "SunOS", "x86_64")

	got := runLauncher(t, tree, env, "audit", "x")

	assertUnsupported(t, tree, got, curlLog)
}

// assertFetchedAndRan checks that the launcher downloaded asset once, cached
// it under that name and ran it.
func assertFetchedAndRan(t *testing.T, tree launcherTree, got result, curlLog, asset string) {
	t.Helper()
	if args := ranWith(t, tree, got); args != "audit x" {
		t.Errorf("args = %q, want %q", args, "audit x")
	}
	calls := curlCalls(t, curlLog)
	if len(calls) != 1 || !strings.HasSuffix(calls[0], "/ai-setup--v"+testVersion+"/"+asset) {
		t.Errorf("curl calls = %q, want one fetching %s", calls, asset)
	}
	cached := filepath.Join(pluginCache(tree), testVersion, asset)
	if _, err := os.Stat(cached); err != nil {
		t.Errorf("cached binary: %v", err)
	}
}

func TestLauncherArchAliases(t *testing.T) {
	cases := []struct {
		system, machine, target string
	}{
		{"Linux", "x86_64", "linux_amd64"},
		{"Linux", "amd64", "linux_amd64"},
		{"Linux", "arm64", "linux_arm64"},
		{"Linux", "aarch64", "linux_arm64"},
		{"Darwin", "x86_64", "darwin_amd64"},
		{"Darwin", "arm64", "darwin_arm64"},
	}
	for _, c := range cases {
		t.Run(c.system+" "+c.machine, func(t *testing.T) {
			tree := newLauncherTree(t)
			withRelease(t, tree)
			env, curlLog := platformEnv(t, tree, c.system, c.machine)

			got := runLauncher(t, tree, env, "audit", "x")

			assertFetchedAndRan(t, tree, got, curlLog, "ai-setup_"+testVersion+"_"+c.target)
		})
	}
}

func TestLauncherWindowsExe(t *testing.T) {
	for _, system := range []string{"MINGW64_NT-10.0-26100", "MSYS_NT-10.0-26100", "CYGWIN_NT-10.0-26100"} {
		t.Run(system, func(t *testing.T) {
			tree := newLauncherTree(t)
			withRelease(t, tree)
			env, curlLog := platformEnv(t, tree, system, "x86_64")

			got := runLauncher(t, tree, env, "audit", "x")

			assertFetchedAndRan(t, tree, got, curlLog, "ai-setup_"+testVersion+"_windows_amd64.exe")
		})
	}
}

func TestLauncherWindowsArm64Unsupported(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	env, curlLog := platformEnv(t, tree, "MINGW64_NT-10.0-26100", "aarch64")

	got := runLauncher(t, tree, env, "audit", "x")

	assertUnsupported(t, tree, got, curlLog)
}

// withoutChecksumFor rewrites the tree's checksums.json without asset's line.
func withoutChecksumFor(t *testing.T, tree launcherTree, asset string) {
	t.Helper()
	path := filepath.Join(tree.dir, "release", "checksums.json")
	sums, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	var kept []string
	for _, line := range strings.Split(string(sums), "\n") {
		if !strings.Contains(line, `"`+asset+`"`) {
			kept = append(kept, line)
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func TestLauncherAssetMissingFromChecksumsAborts(t *testing.T) {
	tree := newLauncherTree(t)
	withRelease(t, tree)
	withoutChecksumFor(t, tree, testAsset)
	env, curlLog := pluginDataEnv(t, tree)

	got := runLauncher(t, tree, env, "audit", "x")

	assertNotRun(t, tree, got)
	if want := "no checksum for " + testAsset; !strings.Contains(got.stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", got.stderr, want)
	}
	if calls := curlCalls(t, curlLog); calls != nil {
		t.Errorf("curl calls = %q, want none without a checksum to verify against", calls)
	}
}
