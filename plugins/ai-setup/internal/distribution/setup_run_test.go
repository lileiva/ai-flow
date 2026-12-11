package distribution_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	gateRecipe      = "gate-qa-deploy-on-ci"
	gateBranch      = "ai-setup/gate-qa-deploy-on-ci"
	secretRecipe    = "github-actions/secret-scanning"
	reviewersRecipe = "prod-environment-reviewers"
	checkFixtures   = "../../packs/github-actions/checks"
	gateFixture     = "qa-deploy-gated-on-ci/fixtures/fail/push-reusable-no-gate"
	noScanner       = "secret-scanning-in-ci/fixtures/fail/no-scanner"
	advisoryScanner = "secret-scanning-in-ci/fixtures/warn/advisory-continue-on-error"
	enforcedScanner = "secret-scanning-in-ci/fixtures/pass/gitleaks-cli-on-pr"
	openPRURL       = "https://github.com/example/repo/pull/1"
)

// setupSession is a Claude Code session in a user's repository for the setup
// skill: the repository is a clone of a local bare origin whose default
// branch is main, the launcher runs the binary under test, and gh is a stub
// that logs every call, is signed in, and knows no open pull request.
type setupSession struct {
	skillSession
	origin, ghLog, openPRs string
}

func newSetupSession(t *testing.T, fixture string) setupSession {
	t.Helper()
	bin, err := testBinary()
	if err != nil {
		t.Fatalf("building ai-setup: %v", err)
	}
	s := setupSession{skillSession: newSkillSession(t, absPath(t, "../.."), true), origin: t.TempDir()}
	s.ghLog = filepath.Join(s.home, "gh.log")
	s.openPRs = filepath.Join(s.home, "gh.prs")
	writeExecutable(t, filepath.Join(s.stubs, "gh"), `#!/bin/sh
printf '%s\037' "$@" >> "$STUB_GH_LOG"
echo >> "$STUB_GH_LOG"
case "$1 $2" in
'auth status') exit "${STUB_GH_AUTH:-0}" ;;
'repo view') echo main; exit 0 ;;
'pr list') cat "$STUB_GH_PRS" 2>/dev/null; exit 0 ;;
'pr create')
	while [ $# -gt 0 ]; do
		[ "$1" = --body-file ] && cp "$2" "$STUB_GH_LOG.body"
		shift
	done
	echo `+openPRURL+` | tee "$STUB_GH_PRS"
	exit 0 ;;
esac
echo "gh stub: unexpected call" >&2
exit 1
`)
	s.env = append(s.env,
		"AI_SETUP_BIN="+bin,
		"STUB_GH_LOG="+s.ghLog,
		"STUB_GH_PRS="+s.openPRs,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=dev", "GIT_AUTHOR_EMAIL=dev@example.com",
		"GIT_COMMITTER_NAME=dev", "GIT_COMMITTER_EMAIL=dev@example.com",
	)
	if err := os.CopyFS(s.repo, os.DirFS(filepath.Join(checkFixtures, fixture))); err != nil {
		t.Fatalf("copying fixture: %v", err)
	}
	gitIn(t, s.origin, s.home)("init", "--quiet", "--bare", "-b", "main")
	git := s.git(t)
	git("init", "--quiet", "-b", "main")
	git("add", "--all")
	git("commit", "--quiet", "-m", "initial")
	git("remote", "add", "origin", s.origin)
	git("push", "--quiet", "-u", "origin", "main")
	return s
}

func (s setupSession) git(t *testing.T) func(args ...string) string {
	t.Helper()
	return gitIn(t, s.repo, s.home)
}

// setupBlock returns the skill's one sh block that runs `setup.sh <subcommand>`.
func setupBlock(t *testing.T, subcommand string) string {
	t.Helper()
	var found []string
	for _, block := range shellBlocks(readSkill(t, setupSkill).body) {
		if strings.Contains(block, setupCall+" "+subcommand) {
			found = append(found, block)
		}
	}
	if len(found) != 1 {
		t.Fatalf("sh blocks running setup.sh %s = %d, want 1", subcommand, len(found))
	}
	return found[0]
}

// runBlock runs the skill's block for subcommand as the agent would after
// the user typed `/ai-setup:setup <arguments>`: Claude Code puts the
// arguments in place of $ARGUMENTS, and the agent fills in the placeholders.
func (s setupSession) runBlock(t *testing.T, shell, subcommand, arguments string, fill ...string) scriptRun {
	t.Helper()
	block := strings.ReplaceAll(setupBlock(t, subcommand), "$ARGUMENTS", arguments)
	block = strings.NewReplacer(fill...).Replace(block)
	return s.run(t, shell, block)
}

func (s setupSession) branches(t *testing.T) string {
	t.Helper()
	return s.git(t)("branch", "--format=%(refname:short)")
}

func (s setupSession) currentBranch(t *testing.T) string {
	t.Helper()
	return s.git(t)("symbolic-ref", "--short", "HEAD")
}

// ghCallsIn lists the gh calls in the stub's log, none when it is missing.
func (s setupSession) ghCallsIn(t *testing.T) []string {
	t.Helper()
	var calls []string
	for _, line := range strings.Split(strings.TrimSuffix(readLog(t, s.ghLog), "\n"), "\n") {
		if line != "" {
			calls = append(calls, strings.Join(strings.Split(strings.TrimSuffix(line, "\x1f"), "\x1f"), " "))
		}
	}
	return calls
}

// REQ-032 S3: without a signed-in gh the skill stops before it creates a
// branch, and says how to sign in.
func TestSetupStopsBeforeBranchWhenGhSignedOut(t *testing.T) {
	t.Parallel()
	s := newSetupSession(t, gateFixture)
	s.env = append(s.env, "STUB_GH_AUTH=1")

	got := s.runBlock(t, "sh", "start", gateRecipe)

	if got.exit == 0 {
		t.Errorf("exit = 0, want a stop")
	}
	if !strings.Contains(got.stderr, "gh auth login") {
		t.Errorf("stderr = %q, want it to say gh auth login", got.stderr)
	}
	if b := s.branches(t); b != "main" {
		t.Errorf("branches = %q, want only main", b)
	}
	if calls := s.ghCallsIn(t); strings.Join(calls, "|") != "auth status" {
		t.Errorf("gh calls = %q, want only auth status", calls)
	}
}

// The recipe's branch starts from the default branch, and the agent learns
// what to apply and what the check must report afterwards.
func TestSetupStartCreatesTheRecipeBranch(t *testing.T) {
	t.Parallel()
	for _, shell := range userShells(t) {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			s := newSetupSession(t, gateFixture)
			main := s.git(t)("rev-parse", "main")

			got := s.runBlock(t, shell, "start", gateRecipe)

			if got.exit != 0 {
				t.Fatalf("exit = %d, want 0; stderr:\n%s", got.exit, got.stderr)
			}
			if b := s.currentBranch(t); b != gateBranch {
				t.Errorf("current branch = %q, want %s", b, gateBranch)
			}
			if head := s.git(t)("rev-parse", "HEAD"); head != main {
				t.Errorf("branch starts at %s, want main's %s", head, main)
			}
			dir := filepath.Join(s.root, "packs", "github-actions", "recipes", gateRecipe)
			for _, want := range []string{
				"recipe: github-actions/" + gateRecipe,
				"instructions: " + filepath.Join(dir, "RECIPE.md"),
				"mode: enforce",
				"branch: " + gateBranch + " (from main)",
				"template: " + filepath.Join(dir, "templates", "ci-workflow-call.yml") + " -> .github/workflows/ci.yml",
				"github-actions/qa-deploy-gated-on-ci: fail, want pass",
			} {
				if !strings.Contains(got.stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, got.stdout)
				}
			}
			for _, call := range s.ghCallsIn(t) {
				if !strings.HasPrefix(call, "auth status") && !strings.HasPrefix(call, "repo view") && !strings.HasPrefix(call, "pr list") {
					t.Errorf("gh call %q, want only reads before the pull request", call)
				}
			}
		})
	}
}

// Each precondition the pull request needs stops the skill before it
// creates a branch.
func TestSetupPreflightRefuses(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		prepare func(t *testing.T, s *setupSession)
		args    string
		stderr  string
	}{
		"uncommitted changes": {
			prepare: func(t *testing.T, s *setupSession) {
				if err := os.WriteFile(filepath.Join(s.repo, "notes.txt"), []byte("wip\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			stderr: "uncommitted changes",
		},
		"not on the default branch": {
			prepare: func(t *testing.T, s *setupSession) { s.git(t)("switch", "--quiet", "-c", "feature") },
			stderr:  "switch to main",
		},
		"unpushed commits": {
			prepare: func(t *testing.T, s *setupSession) { s.git(t)("commit", "--quiet", "--allow-empty", "-m", "local") },
			stderr:  "not on origin",
		},
		"open pull request": {
			prepare: func(t *testing.T, s *setupSession) {
				if err := os.WriteFile(s.openPRs, []byte(openPRURL+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			stderr: openPRURL,
		},
		"branch exists": {
			prepare: func(t *testing.T, s *setupSession) { s.git(t)("branch", gateBranch) },
			stderr:  "already exists",
		},
		"not at the repository root": {
			prepare: func(t *testing.T, s *setupSession) { s.repo = filepath.Join(s.repo, ".github") },
			stderr:  "root of the repository",
		},
		"unknown recipe": {
			args:   "no-such-recipe",
			stderr: "unknown recipe",
		},
		"out-of-repository recipe": {
			args:   reviewersRecipe,
			stderr: "out of repository",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSetupSession(t, gateFixture)
			root := s.repo
			if tc.prepare != nil {
				tc.prepare(t, &s)
			}
			before, current := s.branches(t), s.currentBranch(t)
			args := tc.args
			if args == "" {
				args = gateRecipe
			}

			got := s.runBlock(t, "sh", "start", args)

			if got.exit == 0 {
				t.Errorf("exit = 0, want a stop")
			}
			if !strings.Contains(got.stderr, tc.stderr) {
				t.Errorf("stderr = %q, want it to say %q", got.stderr, tc.stderr)
			}
			s.repo = root
			if after := s.branches(t); after != before {
				t.Errorf("branches = %q, want %q unchanged", after, before)
			}
			if b := s.currentBranch(t); b != current {
				t.Errorf("current branch = %q, want %q", b, current)
			}
		})
	}
}

// start never fetches, so after the advisory pull request is merged on
// GitHub a local default branch that was not pulled still picks advisory and
// finds the old advisory branch. The refusal says to pull, and pulling is
// enough to go on to enforce.
func TestSetupStartTellsToPullWhenStale(t *testing.T) {
	t.Parallel()
	s := newSetupSession(t, noScanner)
	if got := s.runBlock(t, "sh", "start", secretRecipe); got.exit != 0 {
		t.Fatalf("first start: exit %d, stderr:\n%s", got.exit, got.stderr)
	}
	s.git(t)("switch", "--quiet", "main")
	merged := s
	merged.repo = filepath.Join(t.TempDir(), "merged")
	gitIn(t, s.home, s.home)("clone", "--quiet", s.origin, merged.repo)
	merged.applyRecipe(t, "secret-scanning", "advisory")
	mergedGit := gitIn(t, merged.repo, s.home)
	mergedGit("add", "--all")
	mergedGit("commit", "--quiet", "-m", "advisory secret scanning")
	mergedGit("push", "--quiet", "origin", "main")

	stale := s.runBlock(t, "sh", "start", secretRecipe)

	if stale.exit == 0 {
		t.Fatalf("start on a stale main: exit 0, want a stop; stdout:\n%s", stale.stdout)
	}
	for _, want := range []string{"already exists", "git pull", "git switch main && git pull"} {
		if !strings.Contains(stale.stderr, want) {
			t.Errorf("stderr = %q, want it to say %q", stale.stderr, want)
		}
	}
	assertSkillSays(t, setupSkill, "git pull", "never fetches")

	s.git(t)("pull", "--quiet")
	pulled := s.runBlock(t, "sh", "start", secretRecipe)

	if pulled.exit != 0 || !strings.Contains(pulled.stdout, "mode: enforce") {
		t.Errorf("start after git pull: exit %d, stdout:\n%s\nstderr:\n%s\nwant enforce mode", pulled.exit, pulled.stdout, pulled.stderr)
	}
}

// REQ-033: secret scanning goes in advisory first and becomes blocking only
// in a later pull request, on its own branch; enforce right away only when
// the user asks for it.
func TestSetupSkillAdvisoryThenEnforce(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		fixture, args, mode, status string
	}{
		"no scanner yet":         {noScanner, secretRecipe, "advisory", "fail, want warn"},
		"advisory merged":        {advisoryScanner, secretRecipe, "enforce", "warn, want pass"},
		"enforce on request":     {noScanner, secretRecipe + " --enforce", "enforce", "fail, want pass"},
		"flag before a short id": {noScanner, "--enforce secret-scanning", "enforce", "fail, want pass"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSetupSession(t, tc.fixture)

			got := s.runBlock(t, "sh", "start", tc.args)

			if got.exit != 0 {
				t.Fatalf("exit = %d, want 0; stderr:\n%s", got.exit, got.stderr)
			}
			branch := "ai-setup/secret-scanning-" + tc.mode
			if b := s.currentBranch(t); b != branch {
				t.Errorf("current branch = %q, want %s", b, branch)
			}
			for _, want := range []string{"mode: " + tc.mode, "github-actions/secret-scanning-in-ci: " + tc.status} {
				if !strings.Contains(got.stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, got.stdout)
				}
			}
		})
	}
	assertSkillSays(t, setupSkill, "advisory first", "separate pull request", "--enforce")
}

// A repository that already meets the recipe gets no branch.
func TestSetupNothingToDo(t *testing.T) {
	t.Parallel()
	s := newSetupSession(t, enforcedScanner)

	got := s.runBlock(t, "sh", "start", secretRecipe)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0; stderr:\n%s", got.exit, got.stderr)
	}
	if !strings.Contains(got.stdout, "nothing to do") {
		t.Errorf("stdout = %q, want it to say there is nothing to do", got.stdout)
	}
	if b := s.branches(t); b != "main" {
		t.Errorf("branches = %q, want only main", b)
	}
}

// show only reads: it names the recipe, its scope and its instructions, and
// touches neither git nor GitHub.
func TestSetupShowDescribesTheRecipe(t *testing.T) {
	t.Parallel()
	recipes := filepath.Join(absPath(t, "../.."), "packs", "github-actions", "recipes")
	for name, tc := range map[string]struct {
		args   string
		exit   int
		stdout []string
		stderr string
	}{
		"short id": {args: gateRecipe, stdout: []string{
			"recipe: github-actions/" + gateRecipe,
			"scope: in-repo",
			"modes: enforce",
			"fixes: github-actions/qa-deploy-gated-on-ci",
			"instructions: " + filepath.Join(recipes, gateRecipe, "RECIPE.md"),
		}},
		"full id, two modes": {args: secretRecipe, stdout: []string{
			"recipe: " + secretRecipe,
			"modes: advisory enforce",
		}},
		"out of repository": {args: reviewersRecipe, stdout: []string{
			"scope: out-of-repo",
			"instructions: " + filepath.Join(recipes, reviewersRecipe, "RECIPE.md"),
		}},
		"unknown":     {args: "nope", exit: 2, stderr: "unknown recipe nope; the recipes are: github-actions/gate-qa-deploy-on-ci github-actions/prod-environment-reviewers github-actions/secret-scanning"},
		"no recipe":   {args: "", exit: 2, stderr: "name a recipe"},
		"two recipes": {args: gateRecipe + " " + reviewersRecipe, exit: 2, stderr: "one recipe at a time"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSetupSession(t, gateFixture)

			got := s.runBlock(t, "sh", "show", tc.args)

			if got.exit != tc.exit {
				t.Fatalf("exit = %d, want %d; stderr:\n%s", got.exit, tc.exit, got.stderr)
			}
			for _, want := range tc.stdout {
				if !strings.Contains(got.stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, got.stdout)
				}
			}
			if !strings.Contains(got.stderr, tc.stderr) {
				t.Errorf("stderr = %q, want it to say %q", got.stderr, tc.stderr)
			}
			if calls := s.ghCallsIn(t); len(calls) != 0 {
				t.Errorf("gh calls = %q, want none", calls)
			}
			if b, st := s.branches(t), s.git(t)("status", "--porcelain"); b != "main" || st != "" {
				t.Errorf("branches %q, status %q, want main only and a clean tree", b, st)
			}
		})
	}
}

// REQ-036: the skill offers to run the recipe as an ai-flow change only in a
// repository set up for ai-flow, and works the same without it.
func TestSetupSkillAiFlowOptional(t *testing.T) {
	t.Parallel()
	s := newSetupSession(t, gateFixture)

	without := s.runBlock(t, "sh", "show", gateRecipe)
	if err := os.WriteFile(filepath.Join(s.repo, ".ai-flow.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	with := s.runBlock(t, "sh", "show", gateRecipe)

	if without.exit != 0 || strings.Contains(without.stdout, "\nai-flow:") {
		t.Errorf("show without .ai-flow.json: exit %d, stdout:\n%s\nwant no ai-flow line", without.exit, without.stdout)
	}
	if with.exit != 0 || !strings.Contains(with.stdout, "ai-flow: .ai-flow.json found") {
		t.Errorf("show with .ai-flow.json: exit %d, stdout:\n%s\nwant the ai-flow line", with.exit, with.stdout)
	}
	assertSkillSays(t, setupSkill,
		"ai-flow: .ai-flow.json found",
		"/ai-flow:flow-new",
		"without ai-flow",
	)
}

// applyRecipe does what the agent does for a repository laid out like the
// recipe's templates: it writes each template meant for mode over its
// target.
func (s setupSession) applyRecipe(t *testing.T, name, mode string) {
	t.Helper()
	dir := filepath.Join(s.root, "packs", "github-actions", "recipes", name)
	var manifest struct {
		Templates []struct{ Source, Target, Mode string }
	}
	if err := json.Unmarshal([]byte(readText(t, filepath.Join(dir, "recipe.json"))), &manifest); err != nil {
		t.Fatal(err)
	}
	for _, tmpl := range manifest.Templates {
		if tmpl.Mode == "" || tmpl.Mode == mode {
			copyFile(t, filepath.Join(dir, tmpl.Source), filepath.Join(s.repo, tmpl.Target), 0o644)
		}
	}
}

// check judges the recipe's branch by the mode its name carries, reads only,
// and shows the evidence when the checks do not report what the mode
// expects.
func TestSetupCheckJudgesTheBranch(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		fixture, args, recipe, mode string
		apply                       bool
		exit                        int
		stdout                      []string
	}{
		"gate applied": {gateFixture, gateRecipe, gateRecipe, "enforce", true, 0, []string{
			"github-actions/qa-deploy-gated-on-ci: pass, want pass",
			"check passed",
		}},
		"gate not applied": {gateFixture, gateRecipe, gateRecipe, "enforce", false, 1, []string{
			"github-actions/qa-deploy-gated-on-ci: fail, want pass",
			".github/workflows/deploy-staging.yml",
		}},
		"advisory scan added": {noScanner, secretRecipe, "secret-scanning", "advisory", true, 0, []string{
			"github-actions/secret-scanning-in-ci: warn, want warn",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSetupSession(t, tc.fixture)
			if got := s.runBlock(t, "sh", "start", tc.args); got.exit != 0 {
				t.Fatalf("start: exit %d, stderr:\n%s", got.exit, got.stderr)
			}
			if tc.apply {
				s.applyRecipe(t, tc.recipe, tc.mode)
			}
			status := s.git(t)("status", "--porcelain")
			calls := len(s.ghCallsIn(t))

			got := s.runBlock(t, "sh", "check", "")

			if got.exit != tc.exit {
				t.Errorf("exit = %d, want %d; stderr:\n%s", got.exit, tc.exit, got.stderr)
			}
			for _, want := range tc.stdout {
				if !strings.Contains(got.stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, got.stdout)
				}
			}
			if after := s.git(t)("status", "--porcelain"); after != status {
				t.Errorf("status after check = %q, want %q", after, status)
			}
			if after := s.ghCallsIn(t); len(after) != calls {
				t.Errorf("gh calls = %q, want none from check", after[calls:])
			}
		})
	}
}

// check refuses any branch but a recipe's, so it never judges the default
// branch by a recipe it does not carry.
func TestSetupCheckNeedsARecipeBranch(t *testing.T) {
	t.Parallel()
	s := newSetupSession(t, gateFixture)

	got := s.runBlock(t, "sh", "check", "")

	if got.exit == 0 || !strings.Contains(got.stderr, "not on a recipe branch") {
		t.Errorf("exit %d, stderr %q, want a stop that names the branch problem", got.exit, got.stderr)
	}
}

const (
	prTitle       = "ci: deploy to QA only after CI passes"
	prBody        = "Gates deploy-staging on CI.\n\nRollback: revert this pull request.\n"
	titleHolder   = "<pull request title>"
	bodyHolder    = "<pull request body>"
	createPRCall  = "pr create --base main --head " + gateBranch + " --title " + prTitle + " --body-file "
	gateCheckLine = "github-actions/qa-deploy-gated-on-ci: pass, want pass"
)

// publish runs the publish block with the title and body the agent
// wrote in place of the placeholders.
func (s setupSession) publish(t *testing.T, shell, title, body string) scriptRun {
	t.Helper()
	return s.runBlock(t, shell, "publish", "", titleHolder, title, bodyHolder+"\n", body)
}

func (s setupSession) prCreates(t *testing.T) []string {
	t.Helper()
	var creates []string
	for _, call := range s.ghCallsIn(t) {
		if strings.HasPrefix(call, "pr create") {
			creates = append(creates, call)
		}
	}
	return creates
}

func (s setupSession) originRef(t *testing.T, ref string) string {
	t.Helper()
	return gitIn(t, s.origin, s.home)("for-each-ref", "--format=%(objectname)", "refs/heads/"+ref)
}

// REQ-032 S1: one run of the skill gives one branch on origin and one pull
// request against the default branch, after the check passed and the user
// saw the diff; publishing again opens no second one.
func TestSetupSkillOpensExactlyOnePR(t *testing.T) {
	t.Parallel()
	for _, shell := range userShells(t) {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			s := newSetupSession(t, gateFixture)
			main := s.originRef(t, "main")
			for _, step := range []string{"show", "start"} {
				if got := s.runBlock(t, shell, step, gateRecipe); got.exit != 0 {
					t.Fatalf("%s: exit %d, stderr:\n%s", step, got.exit, got.stderr)
				}
			}
			s.applyRecipe(t, gateRecipe, "enforce")
			if got := s.runBlock(t, shell, "check", ""); got.exit != 0 {
				t.Fatalf("check: exit %d, stdout:\n%s", got.exit, got.stdout)
			}
			diff := s.runBlock(t, shell, "diff", "")
			if diff.exit != 0 || !strings.Contains(diff.stdout, "+    needs: [ci]") {
				t.Errorf("diff: exit %d, stdout:\n%s\nwant the recipe's change", diff.exit, diff.stdout)
			}

			got := s.publish(t, shell, prTitle, prBody)

			if got.exit != 0 {
				t.Fatalf("publish: exit %d, stderr:\n%s", got.exit, got.stderr)
			}
			if !strings.Contains(got.stdout, openPRURL) || !strings.Contains(got.stdout, gateCheckLine) {
				t.Errorf("publish stdout lacks the check and the pull request URL:\n%s", got.stdout)
			}
			creates := s.prCreates(t)
			if len(creates) != 1 || !strings.HasPrefix(creates[0], createPRCall) {
				t.Fatalf("gh pr create calls = %q, want one starting %q", creates, createPRCall)
			}
			if body := readText(t, s.ghLog+".body"); body != prBody {
				t.Errorf("pull request body = %q, want %q", body, prBody)
			}
			head := s.git(t)("rev-parse", "HEAD")
			if pushed := s.originRef(t, gateBranch); pushed != head {
				t.Errorf("origin %s = %q, want the local head %s", gateBranch, pushed, head)
			}
			if after := s.originRef(t, "main"); after != main {
				t.Errorf("origin main moved from %s to %s, want it untouched", main, after)
			}
			if msg := s.git(t)("log", "-1", "--format=%s"); msg != prTitle {
				t.Errorf("commit message = %q, want the title", msg)
			}
			if st := s.git(t)("status", "--porcelain"); st != "" {
				t.Errorf("status after publish = %q, want clean", st)
			}

			again := s.publish(t, shell, prTitle, prBody)

			if again.exit == 0 || !strings.Contains(again.stderr, openPRURL) {
				t.Errorf("second publish: exit %d, stderr %q, want a stop naming the open pull request", again.exit, again.stderr)
			}
			if creates := s.prCreates(t); len(creates) != 1 {
				t.Errorf("gh pr create calls = %d, want 1", len(creates))
			}
		})
	}
}

// REQ-032 S2: a branch whose checks do not pass is neither committed, pushed
// nor proposed.
func TestSetupPublishRefusesWhenCheckFails(t *testing.T) {
	t.Parallel()
	s := newSetupSession(t, gateFixture)
	if got := s.runBlock(t, "sh", "start", gateRecipe); got.exit != 0 {
		t.Fatalf("start: exit %d, stderr:\n%s", got.exit, got.stderr)
	}
	ci := filepath.Join(s.root, "packs", "github-actions", "recipes", gateRecipe, "templates", "ci-workflow-call.yml")
	copyFile(t, ci, filepath.Join(s.repo, ".github", "workflows", "ci.yml"), 0o644)

	got := s.publish(t, "sh", prTitle, prBody)

	if got.exit == 0 {
		t.Errorf("exit = 0, want a stop")
	}
	if !strings.Contains(got.stdout, "github-actions/qa-deploy-gated-on-ci: fail, want pass") || !strings.Contains(got.stderr, "no pull request") {
		t.Errorf("stdout:\n%s\nstderr:\n%s\nwant the failing check and no pull request", got.stdout, got.stderr)
	}
	if creates := s.prCreates(t); len(creates) != 0 {
		t.Errorf("gh pr create calls = %q, want none", creates)
	}
	if pushed := s.originRef(t, gateBranch); pushed != "" {
		t.Errorf("origin has %s at %s, want nothing pushed", gateBranch, pushed)
	}
	if head, main := s.git(t)("rev-parse", "HEAD"), s.git(t)("rev-parse", "main"); head != main {
		t.Errorf("HEAD = %s, want no commit over main %s", head, main)
	}
}

// The agent must have written the title and the body.
func TestSetupPublishNeedsTitleAndBody(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ title, body string }{
		"placeholder title": {titleHolder, prBody},
		"empty title":       {"", prBody},
		"placeholder body":  {prTitle, bodyHolder + "\n"},
		"empty body":        {prTitle, "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSetupSession(t, gateFixture)
			if got := s.runBlock(t, "sh", "start", gateRecipe); got.exit != 0 {
				t.Fatalf("start: exit %d, stderr:\n%s", got.exit, got.stderr)
			}
			s.applyRecipe(t, gateRecipe, "enforce")

			got := s.publish(t, "sh", tc.title, tc.body)

			if got.exit != 2 {
				t.Errorf("exit = %d, want 2; stderr:\n%s", got.exit, got.stderr)
			}
			if creates := s.prCreates(t); len(creates) != 0 {
				t.Errorf("gh pr create calls = %q, want none", creates)
			}
		})
	}
}

// diff shows the whole change, new files included, without staging it.
func TestSetupDiffShowsNewFiles(t *testing.T) {
	t.Parallel()
	s := newSetupSession(t, noScanner)
	if got := s.runBlock(t, "sh", "start", secretRecipe); got.exit != 0 {
		t.Fatalf("start: exit %d, stderr:\n%s", got.exit, got.stderr)
	}
	s.applyRecipe(t, "secret-scanning", "advisory")

	got := s.runBlock(t, "sh", "diff", "")

	if got.exit != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", got.exit, got.stderr)
	}
	for _, want := range []string{"+++ b/.github/workflows/secret-scan.yml", "+      - name: Install the pinned gitleaks"} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
	if st := s.git(t)("status", "--porcelain"); st != "?? .github/workflows/secret-scan.yml" {
		t.Errorf("status = %q, want the new file still untracked", st)
	}
}

// REQ-034 S1: an out-of-repository recipe is shown, never applied: no gh
// call, no branch.
func TestSetupOutOfRepoNoWrites(t *testing.T) {
	t.Parallel()
	s := newSetupSession(t, gateFixture)

	show := s.runBlock(t, "sh", "show", reviewersRecipe)
	start := s.runBlock(t, "sh", "start", reviewersRecipe)

	if show.exit != 0 || !strings.Contains(show.stdout, "scope: out-of-repo") {
		t.Errorf("show: exit %d, stdout:\n%s", show.exit, show.stdout)
	}
	if start.exit != 2 || !strings.Contains(start.stderr, "for a human") {
		t.Errorf("start: exit %d, stderr %q, want 2 and the instructions are for a human", start.exit, start.stderr)
	}
	if calls := s.ghCallsIn(t); len(calls) != 0 {
		t.Errorf("gh calls = %q, want none", calls)
	}
	if b := s.branches(t); b != "main" {
		t.Errorf("branches = %q, want only main", b)
	}
}

// A launcher that cannot provide a verified binary (here: a plugin without
// release/checksums.json) stops the skill with the launcher's message, and
// the skill leaves AI_SETUP_BIN, which skips the verification, to the user.
func TestSetupSurfacesLauncherErrors(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, script := range []string{"ai-setup", "setup.sh"} {
		copyFile(t, filepath.Join("../../scripts", script), filepath.Join(root, "scripts", script), 0o755)
	}
	if err := os.CopyFS(filepath.Join(root, "packs"), os.DirFS("../../packs")); err != nil {
		t.Fatal(err)
	}
	s := newSetupSession(t, gateFixture)
	s.root = root
	s.env = append(s.env, "AI_SETUP_BIN=")

	got := s.runBlock(t, "sh", "show", gateRecipe)

	if got.exit == 0 || !strings.Contains(got.stderr, "no release yet; set AI_SETUP_BIN") {
		t.Errorf("exit %d, stderr %q, want the launcher's failure", got.exit, got.stderr)
	}
	assertSkillSays(t, setupSkill, "no release yet", "checksum mismatch", "AI_SETUP_BIN", "skips the checksum verification")
	for _, block := range shellBlocks(readSkill(t, setupSkill).body) {
		if strings.Contains(block, "AI_SETUP_BIN") {
			t.Errorf("sh block sets AI_SETUP_BIN, want only the user to choose it:\n%s", block)
		}
	}
}
