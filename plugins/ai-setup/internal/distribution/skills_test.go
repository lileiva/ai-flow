package distribution_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	auditSkill = "../../skills/audit/SKILL.md"
	// Claude Code substitutes both variables inline in a skill's body; neither
	// reaches the Bash tool's environment, so the skill writes them out.
	launcherCall = `CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/ai-setup"`
)

var absolutePath = regexp.MustCompile("(^|[\\s\"'=(`])(/(Users|home|root|opt|usr|var|private|tmp|etc|Volumes)/|~/|[A-Za-z]:\\\\)")

type skill struct {
	front map[string]any
	body  string
}

// readSkill splits a SKILL.md into its YAML frontmatter and its body; a file
// without frontmatter has a nil front.
func readSkill(t *testing.T, path string) skill {
	t.Helper()
	text := readText(t, path)
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return skill{body: text}
	}
	header, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return skill{body: text}
	}
	var front map[string]any
	if err := yaml.Unmarshal([]byte(header), &front); err != nil {
		t.Fatalf("%s frontmatter: %v", path, err)
	}
	return skill{front: front, body: body}
}

func TestAbsolutePathPatternSparesSlashCommands(t *testing.T) {
	// Split so the plugin's privacy scan for the macOS home prefix finds
	// nothing in this file.
	macHome := "/" + "Users/someone/ai-setup"
	for line, want := range map[string]bool{
		"run " + macHome:                                true,
		`sh "/opt/ai-setup/scripts/ai-setup"`:           true,
		"cache in ~/.cache/ai-setup":                    true,
		`AI_SETUP_BIN=C:\tools\ai-setup.exe`:            true,
		"`/home/dev/bin/ai-setup`":                      true,
		"apply it with `/ai-setup:setup <recipe-id>`":   false,
		`sh "${CLAUDE_PLUGIN_ROOT}/scripts/ai-setup"`:   false,
		`--json "$tmp/report.json"`:                     false,
		"commit `.ai-setup/baseline.json` and the file": false,
	} {
		if got := absolutePath.MatchString(line); got != want {
			t.Errorf("absolutePath matches %q = %v, want %v", line, got, want)
		}
	}
}

// Claude Code loads the skill as /ai-setup:audit and lets the model invoke it
// from its description, so the description must say when to use it.
func TestAuditSkillFrontmatter(t *testing.T) {
	s := readSkill(t, auditSkill)

	if s.front["name"] != "audit" {
		t.Errorf("name = %v, want audit", s.front["name"])
	}
	description, _ := s.front["description"].(string)
	for _, want := range []string{"audit", "score"} {
		if !strings.Contains(strings.ToLower(description), want) {
			t.Errorf("description = %q, want it to mention %q", description, want)
		}
	}
	if disabled, _ := s.front["disable-model-invocation"].(bool); disabled {
		t.Errorf("disable-model-invocation = true, want the audit skill model-invocable")
	}
}

// The binary is reached only through the plugin's launcher, which verifies it
// against the plugin's committed checksums, wherever the plugin is installed.
func TestAuditSkillUsesLauncherViaPluginRoot(t *testing.T) {
	text := readText(t, auditSkill)

	if !strings.Contains(text, launcherCall) {
		t.Errorf("SKILL.md missing launcher reference %s", launcherCall)
	}
	if n, viaRoot := strings.Count(text, "scripts/ai-setup"), strings.Count(text, `"${CLAUDE_PLUGIN_ROOT}/scripts/ai-setup"`); n != viaRoot {
		t.Errorf("scripts/ai-setup appears %d times, %d of them as \"${CLAUDE_PLUGIN_ROOT}/scripts/ai-setup\"; want every one through the plugin root", n, viaRoot)
	}
	for i, line := range strings.Split(text, "\n") {
		if absolutePath.MatchString(line) {
			t.Errorf("line %d has an absolute path: %s", i+1, line)
		}
	}
}

// assertSkillSays checks that the skill's body contains each phrase, with
// runs of whitespace (line wraps) read as one space.
func assertSkillSays(t *testing.T, path string, phrases ...string) {
	t.Helper()
	body := strings.Join(strings.Fields(readSkill(t, path).body), " ")
	for _, phrase := range phrases {
		if !strings.Contains(body, phrase) {
			t.Errorf("%s does not say %q", filepath.Base(filepath.Dir(path))+"/SKILL.md", phrase)
		}
	}
}

// writingCommand matches commands that change the repository, its remote or
// GitHub settings.
var writingCommand = regexp.MustCompile(`baseline --update|\bgit (add|commit|push|switch|checkout|reset|stash)\b|\bgh (pr|api|issue|release|repo)\b|\b(rm|mv|cp|tee|touch|mkdir)\s|sed -i|>>|>\s*[^/&\s]`)

// usesRef matches the `uses:` lines of a workflow snippet.
var usesRef = regexp.MustCompile(`uses:\s*([^@\s]+)@([^\n#]+)`)

// The audit only reads: adopting the ratchet (a baseline and the pinned
// action) is offered to the user, never done by this skill.
func TestAuditSkillReadOnlyAndAdoption(t *testing.T) {
	s := readSkill(t, auditSkill)

	assertSkillSays(t, auditSkill,
		"never writes",
		".ai-setup/baseline.json",
		"baseline --update",
		"lileiva/ai-flow/plugins/ai-setup@",
	)
	for _, block := range shellBlocks(s.body) {
		if w := writingCommand.FindString(block); w != "" {
			t.Errorf("sh block runs %q, want only reads:\n%s", w, block)
		}
		for _, call := range strings.Split(block, launcherCall)[1:] {
			if !strings.HasPrefix(call, " audit ") {
				t.Errorf("sh block runs the launcher with%s, want only audit", strings.SplitN(call, "\n", 2)[0])
			}
		}
	}
	for _, m := range usesRef.FindAllStringSubmatch(s.body, -1) {
		if !regexp.MustCompile(`^([0-9a-f]{40}|<commit sha\b)`).MatchString(m[2]) {
			t.Errorf("snippet uses %s@%s, want it pinned to a commit sha", m[1], m[2])
		}
	}
}

func TestWritingCommandSparesTheAuditBlock(t *testing.T) {
	for line, want := range map[string]bool{
		`CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/ai-setup" baseline --update "$PWD"`: true,
		"git commit -m baseline":                      true,
		"gh pr create --fill":                         true,
		"gh api -X PUT repos/o/r/environments/prod":   true,
		`cat "$tmp/report.md" > report.md`:            true,
		"echo x >> CLAUDE.md":                         true,
		"rm -rf .ai-setup":                            true,
		"tmp=$(mktemp -d)":                            false,
		"if gh auth status >/dev/null 2>&1; then":     false,
		`cat "$tmp/report.md"`:                        false,
		`echo "JSON report: $tmp/report.json" &&`:     false,
		`audit "$PWD" "$@" --json "$tmp/report.json"`: false,
	} {
		if got := writingCommand.MatchString(line); got != want {
			t.Errorf("writingCommand matches %q = %v, want %v", line, got, want)
		}
	}
}

// REQ-035: the user sees the offline score, the extended one when gh could
// run, the layer coverage and the recipe that closes each gap.
func TestAuditSkillPresentsScoresCoverageRecipes(t *testing.T) {
	assertSkillSays(t, auditSkill,
		"offline total",
		"extended total",
		"coverage",
		"/ai-setup:setup <recipe-id>",
		"Unavailable",
		"missing requirement",
	)
}

// When the launcher cannot provide a verified binary the skill shows why and
// tells the user about AI_SETUP_BIN, which skips the verification, so only
// the user may choose it.
func TestAuditSkillAISetupBinFallback(t *testing.T) {
	assertSkillSays(t, auditSkill,
		"no release yet",
		"checksum mismatch",
		"AI_SETUP_BIN",
		"skips the checksum verification",
	)
	for _, block := range shellBlocks(readSkill(t, auditSkill).body) {
		if strings.Contains(block, "AI_SETUP_BIN") {
			t.Errorf("sh block sets AI_SETUP_BIN, want only the user to choose it:\n%s", block)
		}
	}
}

const (
	setupSkill  = "../../skills/setup/SKILL.md"
	setupScript = "../../scripts/setup.sh"
	// The setup skill reaches git, gh and the launcher only through this
	// script, which holds the checks that keep the skill's writes on a recipe
	// branch.
	setupCall = `CLAUDE_PLUGIN_DATA="${CLAUDE_PLUGIN_DATA}" sh "${CLAUDE_PLUGIN_ROOT}/scripts/setup.sh"`
)

// The setup skill opens pull requests, so only the user may start it, with
// the recipe to apply.
func TestSetupSkillFrontmatter(t *testing.T) {
	s := readSkill(t, setupSkill)

	if s.front["name"] != "setup" {
		t.Errorf("name = %v, want setup", s.front["name"])
	}
	if disabled, _ := s.front["disable-model-invocation"].(bool); !disabled {
		t.Errorf("disable-model-invocation = %v, want true", s.front["disable-model-invocation"])
	}
	if hint := s.front["argument-hint"]; hint != "<recipe-id> [--enforce]" {
		t.Errorf("argument-hint = %v, want <recipe-id> [--enforce]", hint)
	}
	description, _ := s.front["description"].(string)
	for _, want := range []string{"recipe", "pull request"} {
		if !strings.Contains(strings.ToLower(description), want) {
			t.Errorf("description = %q, want it to mention %q", description, want)
		}
	}
}

// REQ-032 S3: gh must be signed in, and the repository ready for a pull
// request, before the skill creates the recipe's branch.
func TestSetupSkillPreflightBeforeBranch(t *testing.T) {
	script := readText(t, setupScript)
	branch := strings.Index(script, "git switch -c")
	for _, check := range []string{"gh auth status", "git status --porcelain", "defaultBranchRef", "gh pr list", "git show-ref"} {
		if i := strings.Index(script, check); i < 0 || branch < 0 || i > branch {
			t.Errorf("setup.sh: %q not before %q", check, "git switch -c")
		}
	}
	assertSkillSays(t, setupSkill, "before it creates a branch", "gh auth login")
}

// REQ-032 S2, design D16: the agent applies the recipe and lets its checks
// judge the result, at most three times; a branch that never passes gets no
// pull request.
func TestSetupSkillCheckLoopMaxThree(t *testing.T) {
	script := readText(t, setupScript)
	if !strings.Contains(script, `launcher audit "$PWD" --offline "$@"`) || !strings.Contains(script, `--check "$fix"`) {
		t.Errorf("setup.sh does not judge the recipe with an offline audit of its checks")
	}
	assertSkillSays(t, setupSkill,
		"at most three times",
		"no pull request",
		"check passed",
	)
}

// setupSubcommand matches each sh block of the setup skill: one call of the
// script through the plugin root, with the subcommand that block runs.
var setupSubcommand = regexp.MustCompile(`^` + regexp.QuoteMeta(setupCall) + ` (show|start|check|diff|publish)\b`)

// Claude Code replaces $ARGUMENTS, and $0 to $9 as shorthands for single
// arguments, anywhere in a skill, so the sh blocks use no positional
// parameter and take the arguments only where the user's recipe is wanted.
func TestSetupSkillRunsTheScriptViaPluginRoot(t *testing.T) {
	s := readSkill(t, setupSkill)
	seen := map[string]bool{}
	for _, block := range shellBlocks(s.body) {
		m := setupSubcommand.FindStringSubmatch(block)
		if m == nil || strings.Count(block, "scripts/") != 1 {
			t.Errorf("sh block is not one call of %s <subcommand>:\n%s", setupCall, block)
			continue
		}
		seen[m[1]] = true
		if p := regexp.MustCompile(`\$[0-9]`).FindString(block); p != "" {
			t.Errorf("sh block uses %s, which Claude Code would replace with an argument:\n%s", p, block)
		}
		if takesArgs := m[1] == "show" || m[1] == "start"; takesArgs != strings.Contains(block, "$ARGUMENTS") {
			t.Errorf("sh block for %s: $ARGUMENTS present = %v, want %v", m[1], !takesArgs, takesArgs)
		}
	}
	for _, sub := range []string{"show", "start", "check", "diff", "publish"} {
		if !seen[sub] {
			t.Errorf("no sh block runs setup.sh %s", sub)
		}
	}
	for i, line := range strings.Split(readText(t, setupSkill), "\n") {
		if absolutePath.MatchString(line) {
			t.Errorf("line %d has an absolute path: %s", i+1, line)
		}
	}
}

// REQ-032 S1: the skill opens one pull request, after the user confirmed the
// diff; it never merges, and it pushes nothing but the recipe's branch.
func TestSetupSkillExactlyOnePRAfterDiffConfirmation(t *testing.T) {
	body := readSkill(t, setupSkill).body
	diff, publish := strings.Index(body, setupCall+" diff"), strings.Index(body, setupCall+" publish")
	if diff < 0 || publish < 0 || diff > publish {
		t.Errorf("diff block at %d, publish block at %d, want the diff shown first", diff, publish)
	}
	assertSkillSays(t, setupSkill, "Ask the user to confirm", "only after the user confirms")

	script := readText(t, setupScript)
	if n := strings.Count(script, "gh pr create"); n != 1 {
		t.Errorf("setup.sh runs gh pr create %d times, want 1", n)
	}
	for _, forbidden := range []string{"gh pr merge", "--force", "--admin", "git merge", "git rebase"} {
		if strings.Contains(script, forbidden) || strings.Contains(body, forbidden) {
			t.Errorf("setup skill or script contains %q", forbidden)
		}
	}
	pushes := regexp.MustCompile(`git push\b.*`).FindAllString(script, -1)
	if len(pushes) != 1 || !strings.HasSuffix(pushes[0], `origin "refs/heads/$branch"`) {
		t.Errorf("setup.sh pushes %q, want only the recipe branch to origin", pushes)
	}
	_, publishFunc, _ := strings.Cut(script, "\nrun_publish() {\n")
	publishFunc, _, _ = strings.Cut(publishFunc, "\n}\n")
	if judged, push := strings.Index(publishFunc, "judge ||"), strings.Index(publishFunc, "git push"); judged < 0 || push < 0 || judged > push {
		t.Errorf("run_publish checks the recipe at %d and pushes at %d, want the check first", judged, push)
	}
}

// githubWrite matches gh and curl calls that change GitHub settings, secrets
// or environments.
var githubWrite = regexp.MustCompile(`\bgh (api|secret|variable|ruleset|repo edit|environment)\b|-X\s*(PUT|POST|PATCH|DELETE)|--method|\bcurl\b`)

// REQ-034: settings outside the repository are for a human to apply; the
// skill shows how and changes none of them.
func TestSetupSkillOutOfRepoNoWrites(t *testing.T) {
	for _, src := range append(shellBlocks(readSkill(t, setupSkill).body), readText(t, setupScript)) {
		if w := githubWrite.FindString(src); w != "" {
			t.Errorf("setup runs %q:\n%s", w, src)
		}
	}
	assertSkillSays(t, setupSkill,
		"scope: out-of-repo",
		"for a human",
		"never run",
		"gh issue create",
		"only if the user asks",
	)
}

func TestGithubWriteSparesTheSetupScript(t *testing.T) {
	for line, want := range map[string]bool{
		"gh api -X PUT repos/o/r/environments/production": true,
		"gh secret set TOKEN":                             true,
		"curl -X PATCH https://api.github.com/x":          true,
		"gh auth status >/dev/null 2>&1":                  false,
		"gh pr list --head b --state open --json url":     false,
		"gh repo view --json defaultBranchRef":            false,
	} {
		if got := githubWrite.MatchString(line); got != want {
			t.Errorf("githubWrite matches %q = %v, want %v", line, got, want)
		}
	}
}
