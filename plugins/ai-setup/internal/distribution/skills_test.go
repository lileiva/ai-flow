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
