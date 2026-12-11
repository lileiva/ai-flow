package distribution_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const runShSource = "../../tests/run.sh"

// runShHostTools are the host programs tests/run.sh itself needs; every
// program it runs as a step is a recorder instead.
var runShHostTools = []string{"sh", "bash", "dirname", "git", "cmp"}

// runShTools are the programs tests/run.sh runs as steps from PATH.
var runShTools = []string{"go", "claude", "shellcheck", "govulncheck"}

// runShTree is a throwaway repository laid out like this one: the real
// tests/run.sh under plugins/ai-setup, and a recorder in place of every
// script and program it runs as a step.
type runShTree struct {
	root, plugin, script, stubs, log string
}

func newRunShTree(t *testing.T) runShTree {
	t.Helper()
	root := t.TempDir()
	tree := runShTree{
		root:   root,
		plugin: filepath.Join(root, "plugins", "ai-setup"),
		stubs:  filepath.Join(t.TempDir(), "stubs"),
		log:    filepath.Join(t.TempDir(), "calls.log"),
	}
	tree.script = filepath.Join(tree.plugin, "tests", "run.sh")
	src, err := os.ReadFile(runShSource)
	if err != nil {
		t.Fatalf("reading run.sh: %v", err)
	}
	writeExecutable(t, tree.script, string(src))
	for _, script := range []string{"tests/coverage.sh", "tests/shellcheck.sh", "scripts/release-build.sh"} {
		writeExecutable(t, filepath.Join(tree.plugin, script), tree.recorder(script))
	}
	writeExecutable(t, filepath.Join(root, "plugins", "ai-flow", "tests", "run.sh"), tree.recorder("plugins/ai-flow/tests/run.sh"))
	for _, tool := range runShTools {
		writeExecutable(t, filepath.Join(tree.stubs, tool), tree.recorder(tool))
	}
	return tree
}

// recorder is a script that logs its working directory and its call
// (name plus arguments), then fails when RUNSH_FAIL names that call.
func (tree runShTree) recorder(name string) string {
	return `#!/bin/sh
call='` + name + `'
[ $# -eq 0 ] || call="$call $*"
printf '%s\t%s\n' "$(pwd -P)" "$call" >> '` + tree.log + `'
[ "${RUNSH_FAIL:-}" != "$call" ] || exit 1
`
}

// path is a PATH holding only the host tools and the named recorders.
func (tree runShTree) path(t *testing.T, tools ...string) string {
	t.Helper()
	var stubs []string
	for _, tool := range tools {
		stubs = append(stubs, filepath.Join(tree.stubs, tool))
	}
	return onlyToolsPath(t, filepath.Join(t.TempDir(), "bin"), runShHostTools, stubs)
}

func (tree runShTree) run(t *testing.T, env []string, args ...string) scriptRun {
	t.Helper()
	if !slices.ContainsFunc(env, func(e string) bool { return strings.HasPrefix(e, "PATH=") }) {
		env = append(env, tree.path(t, runShTools...))
	}
	return runScript(t, tree.script, t.TempDir(), append([]string{"HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}, env...), args...)
}

// calls lists the recorded calls as "<dir>$ <call>", dir relative to the
// repository root.
func (tree runShTree) calls(t *testing.T) []string {
	t.Helper()
	root, err := filepath.EvalSymlinks(tree.root)
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	for _, line := range strings.Split(strings.TrimSuffix(readLog(t, tree.log), "\n"), "\n") {
		if line == "" {
			continue
		}
		dir, call, _ := strings.Cut(line, "\t")
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		calls = append(calls, filepath.ToSlash(rel)+"$ "+call)
	}
	return calls
}

var runShSteps = []string{
	"plugins/ai-setup$ go vet ./...",
	"plugins/ai-setup$ tests/coverage.sh",
	"plugins/ai-setup$ tests/shellcheck.sh",
	"plugins/ai-setup$ scripts/release-build.sh build",
	"plugins/ai-setup$ govulncheck ./...",
	".$ claude plugin validate plugins/ai-setup",
	".$ claude plugin validate .",
}

func TestRunShRunsEveryStepInOrder(t *testing.T) {
	t.Parallel()
	tree := newRunShTree(t)

	got := tree.run(t, nil)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	if calls := tree.calls(t); !slices.Equal(calls, runShSteps) {
		t.Errorf("calls = %q, want %q", calls, runShSteps)
	}
}

func TestRunShReportsFailingStep(t *testing.T) {
	t.Parallel()
	for i, step := range []string{
		"go vet",
		"tests/coverage.sh",
		"tests/shellcheck.sh",
		"release-build.sh build",
		"govulncheck",
		"claude plugin validate plugins/ai-setup",
		"claude plugin validate .",
	} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			tree := newRunShTree(t)
			_, failing, _ := strings.Cut(runShSteps[i], "$ ")

			got := tree.run(t, []string{"RUNSH_FAIL=" + failing})

			if got.exit == 0 {
				t.Errorf("exit = 0, want != 0")
			}
			if !strings.Contains(got.stderr, "FAILED: "+step+"\n") {
				t.Errorf("stderr = %q, want it to name the step: FAILED: %s", got.stderr, step)
			}
			if calls := tree.calls(t); !slices.Equal(calls, runShSteps[:i+1]) {
				t.Errorf("calls = %q, want it to stop at the failing step: %q", calls, runShSteps[:i+1])
			}
		})
	}
}

func TestRunShStopsAtFirstFailure(t *testing.T) {
	t.Parallel()
	tree := newRunShTree(t)

	got := tree.run(t, []string{"RUNSH_FAIL=go vet ./..."})

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	for _, call := range tree.calls(t) {
		if strings.Contains(call, "claude") {
			t.Errorf("calls include %q after go vet failed, want claude never invoked", call)
		}
	}
	if calls := tree.calls(t); !slices.Equal(calls, runShSteps[:1]) {
		t.Errorf("calls = %q, want only %q", calls, runShSteps[:1])
	}
}

// runShStepsWithout returns runShSteps minus the call of the given step.
func runShStepsWithout(call string) []string {
	return slices.DeleteFunc(slices.Clone(runShSteps), func(s string) bool { return s == call })
}

func TestRunShWithoutShellcheckWarnsAndGoesOn(t *testing.T) {
	t.Parallel()
	tree := newRunShTree(t)

	got := tree.run(t, []string{tree.path(t, "go", "claude", "govulncheck")})

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	if !strings.Contains(got.stderr, "shellcheck is not installed") {
		t.Errorf("stderr = %q, want a warning that shellcheck is not installed", got.stderr)
	}
	if want, calls := runShStepsWithout("plugins/ai-setup$ tests/shellcheck.sh"), tree.calls(t); !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}

func TestRunShWithoutGovulncheckSkipsIt(t *testing.T) {
	t.Parallel()
	tree := newRunShTree(t)

	got := tree.run(t, []string{tree.path(t, "go", "claude", "shellcheck")})

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	if !strings.Contains(got.stderr, "govulncheck is not installed") {
		t.Errorf("stderr = %q, want a note that govulncheck is not installed", got.stderr)
	}
	if want, calls := runShStepsWithout("plugins/ai-setup$ govulncheck ./..."), tree.calls(t); !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}

// withChecksums writes the plugin's release/checksums.json with content.
func (tree runShTree) withChecksums(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(tree.plugin, "release", "checksums.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// git makes the tree's root a git repository and returns a git running there.
func (tree runShTree) git(t *testing.T) func(args ...string) string {
	t.Helper()
	git := gitIn(t, tree.root, t.TempDir())
	git("init", "--quiet")
	return git
}

func commitAll(git func(args ...string) string) {
	git("add", "--all")
	git("commit", "--quiet", "--allow-empty", "-m", "change")
}

func markOriginMain(git func(args ...string) string) {
	git("update-ref", "refs/remotes/origin/main", "HEAD")
}

const releaseVerifyCall = "plugins/ai-setup$ scripts/release-build.sh verify"

// verifiedSteps is runShSteps with the checksum verify right after the build.
var verifiedSteps = slices.Insert(slices.Clone(runShSteps), 4, releaseVerifyCall)

func TestRunShVerifiesChecksumsOnlyWhenTheyChange(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, tree runShTree)
		want  []string
	}{
		{"no checksums file", func(t *testing.T, tree runShTree) {
			git := tree.git(t)
			commitAll(git)
			markOriginMain(git)
		}, runShSteps},
		{"same as origin/main", func(t *testing.T, tree runShTree) {
			git := tree.git(t)
			tree.withChecksums(t, "{}\n")
			commitAll(git)
			markOriginMain(git)
		}, runShSteps},
		{"edited since origin/main", func(t *testing.T, tree runShTree) {
			git := tree.git(t)
			tree.withChecksums(t, "{}\n")
			commitAll(git)
			markOriginMain(git)
			tree.withChecksums(t, "{\"version\": \"9.9.9\"}\n")
		}, verifiedSteps},
		{"added after origin/main", func(t *testing.T, tree runShTree) {
			git := tree.git(t)
			commitAll(git)
			markOriginMain(git)
			tree.withChecksums(t, "{}\n")
			commitAll(git)
		}, verifiedSteps},
		{"no origin/main", func(t *testing.T, tree runShTree) {
			git := tree.git(t)
			tree.withChecksums(t, "{}\n")
			commitAll(git)
		}, verifiedSteps},
		{"not a git repository", func(t *testing.T, tree runShTree) {
			tree.withChecksums(t, "{}\n")
		}, verifiedSteps},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tree := newRunShTree(t)
			tc.setup(t, tree)

			got := tree.run(t, nil)

			if got.exit != 0 {
				t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
			}
			if calls := tree.calls(t); !slices.Equal(calls, tc.want) {
				t.Errorf("calls = %q, want %q", calls, tc.want)
			}
		})
	}
}

func TestRunShReportsFailingVerify(t *testing.T) {
	t.Parallel()
	tree := newRunShTree(t)
	tree.withChecksums(t, "{}\n")

	got := tree.run(t, []string{"RUNSH_FAIL=scripts/release-build.sh verify"})

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	if !strings.Contains(got.stderr, "FAILED: release-build.sh verify\n") {
		t.Errorf("stderr = %q, want FAILED: release-build.sh verify", got.stderr)
	}
	if calls := tree.calls(t); !slices.Equal(calls, verifiedSteps[:5]) {
		t.Errorf("calls = %q, want it to stop at the verify: %q", calls, verifiedSteps[:5])
	}
}

const aiFlowSuiteCall = ".$ plugins/ai-flow/tests/run.sh"

func TestRunShWithAiFlowRunsItsSuiteLast(t *testing.T) {
	t.Parallel()
	tree := newRunShTree(t)

	got := tree.run(t, nil, "--with-ai-flow")

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", got.exit, got.stderr)
	}
	if want, calls := append(slices.Clone(runShSteps), aiFlowSuiteCall), tree.calls(t); !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}

func TestRunShReportsFailingAiFlowSuite(t *testing.T) {
	t.Parallel()
	tree := newRunShTree(t)

	got := tree.run(t, []string{"RUNSH_FAIL=plugins/ai-flow/tests/run.sh"}, "--with-ai-flow")

	if got.exit == 0 {
		t.Errorf("exit = 0, want != 0")
	}
	if !strings.Contains(got.stderr, "FAILED: plugins/ai-flow/tests/run.sh\n") {
		t.Errorf("stderr = %q, want FAILED: plugins/ai-flow/tests/run.sh", got.stderr)
	}
}

func TestRunShRejectsUnknownArguments(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--nope"}, {"--with-ai-flow", "extra"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			tree := newRunShTree(t)

			got := tree.run(t, nil, args...)

			if got.exit != 2 {
				t.Errorf("exit = %d, want 2", got.exit)
			}
			if !strings.Contains(got.stderr, "usage: tests/run.sh [--with-ai-flow]") {
				t.Errorf("stderr = %q, want the usage", got.stderr)
			}
			if calls := tree.calls(t); len(calls) != 0 {
				t.Errorf("calls = %q, want none", calls)
			}
		})
	}
}
