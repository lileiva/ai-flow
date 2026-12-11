package distribution_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const actionFile = "../../action.yml"

type action struct {
	Name        string                  `yaml:"name"`
	Description string                  `yaml:"description"`
	Inputs      map[string]actionInput  `yaml:"inputs"`
	Outputs     map[string]actionOutput `yaml:"outputs"`
	Runs        struct {
		Using string       `yaml:"using"`
		Steps []actionStep `yaml:"steps"`
	} `yaml:"runs"`
}

type actionInput struct {
	Description string `yaml:"description"`
	Default     string `yaml:"default"`
}

type actionOutput struct {
	Description string `yaml:"description"`
	Value       string `yaml:"value"`
}

type actionStep struct {
	ID    string            `yaml:"id"`
	If    string            `yaml:"if"`
	Uses  string            `yaml:"uses"`
	Name  string            `yaml:"name"`
	Shell string            `yaml:"shell"`
	Run   string            `yaml:"run"`
	Env   map[string]string `yaml:"env"`
	With  map[string]string `yaml:"with"`
}

func readAction(t *testing.T) action {
	t.Helper()
	src, err := os.ReadFile(actionFile)
	if err != nil {
		t.Fatalf("reading action: %v", err)
	}
	var a action
	if err := yaml.Unmarshal(src, &a); err != nil {
		t.Fatalf("parsing %s: %v", actionFile, err)
	}
	return a
}

// launcherStep returns the step that runs the launcher with subcommand.
func launcherStep(t *testing.T, a action, subcommand string) actionStep {
	t.Helper()
	call := `sh "$GITHUB_ACTION_PATH/scripts/ai-setup" ` + subcommand + " "
	for _, s := range a.Runs.Steps {
		if strings.Contains(s.Run, call) {
			return s
		}
	}
	t.Fatalf("no step invokes scripts/ai-setup %s (want a run containing %q)", subcommand, call)
	return actionStep{}
}

const toolCache = "${{ runner.tool_cache }}/ai-setup"

func TestActionInvokesLauncherWithCacheDir(t *testing.T) {
	a := readAction(t)

	step := launcherStep(t, a, "audit")

	if !strings.Contains(step.Run, "--offline") {
		t.Errorf("audit step run = %q, want --offline", step.Run)
	}
	if got := step.Env["AI_SETUP_CACHE_DIR"]; got != toolCache {
		t.Errorf("audit step AI_SETUP_CACHE_DIR = %q, want %q", got, toolCache)
	}
	if step.Shell != "bash" {
		t.Errorf("audit step shell = %q, want bash", step.Shell)
	}
}

// stepIndex returns the position of the first step that matches.
func stepIndex(a action, matches func(actionStep) bool) int {
	return firstStep(a.Runs.Steps, matches)
}

// firstStep returns the position of the first step that matches, or -1.
func firstStep(steps []actionStep, matches func(actionStep) bool) int {
	for i, s := range steps {
		if matches(s) {
			return i
		}
	}
	return -1
}

func usesAction(name string) func(actionStep) bool {
	return func(s actionStep) bool { return strings.HasPrefix(s.Uses, name+"@") }
}

func withID(id string) func(actionStep) bool {
	return func(s actionStep) bool { return s.ID == id }
}

func TestActionCacheKeyVersionOSArch(t *testing.T) {
	a := readAction(t)

	cache := stepIndex(a, usesAction("actions/cache"))
	if cache < 0 {
		t.Fatalf("no actions/cache step")
	}
	step := a.Runs.Steps[cache]
	if got := step.With["path"]; got != toolCache {
		t.Errorf("cache path = %q, want %q", got, toolCache)
	}
	const key = "ai-setup-${{ steps.version.outputs.version }}-${{ runner.os }}-${{ runner.arch }}"
	if got := step.With["key"]; got != key {
		t.Errorf("cache key = %q, want %q", got, key)
	}
	if version := stepIndex(a, withID("version")); version < 0 || version > cache {
		t.Errorf("version step at %d, want one before the cache step at %d", version, cache)
	}
	if audit := stepIndex(a, withID("audit")); audit < cache {
		t.Errorf("audit step at %d, want it after the cache step at %d", audit, cache)
	}
}

// pinnedUses matches owner/repo[/path]@<full commit sha>: a tag or branch can
// be moved to other code after review, a commit cannot.
var pinnedUses = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(/[A-Za-z0-9_./-]+)?@[0-9a-f]{40}$`)

func TestPinnedUsesRejectsMovableRefs(t *testing.T) {
	for _, uses := range []string{
		"actions/cache@v6.1.0",
		"actions/cache@main",
		"actions/cache@55cc834",
		"actions/cache@55CC8345863C7CC4C66A329AEC7E433D2D1C52A9",
		"actions/cache",
		"./local-action",
		"docker://alpine@sha256:0000000000000000000000000000000000000000000000000000000000000000",
	} {
		if pinnedUses.MatchString(uses) {
			t.Errorf("%q counts as pinned, want it rejected", uses)
		}
	}
	if !pinnedUses.MatchString("actions/attest-build-provenance/predicate@0123456789abcdef0123456789abcdef01234567") {
		t.Errorf("a pinned action in a subdirectory is rejected, want it accepted")
	}
}

func TestActionUsesPinnedSHA(t *testing.T) {
	a := readAction(t)

	if a.Runs.Using != "composite" {
		t.Errorf("runs.using = %q, want composite", a.Runs.Using)
	}
	for _, s := range a.Runs.Steps {
		if s.Uses != "" && !pinnedUses.MatchString(s.Uses) {
			t.Errorf("uses = %q, want owner/repo@<40 hex commit sha>", s.Uses)
		}
	}
}

func TestActionInputsViaEnvOnly(t *testing.T) {
	a := readAction(t)

	want := map[string]string{"working-directory": ".", "baseline": "", "ratchet": "true"}
	if len(a.Inputs) != len(want) {
		t.Errorf("inputs = %v, want exactly %v", a.Inputs, want)
	}
	for name, def := range want {
		input, ok := a.Inputs[name]
		if !ok {
			t.Errorf("input %q missing", name)
			continue
		}
		if input.Default != def {
			t.Errorf("input %q default = %q, want %q", name, input.Default, def)
		}
	}
	for _, s := range a.Runs.Steps {
		// An expression in a script is pasted in before the shell parses
		// it, so an input could inject commands; env values are not parsed.
		if strings.Contains(s.Run, "${{") {
			t.Errorf("step %q run contains an expression, want inputs passed through env:\n%s", s.ID, s.Run)
		}
		for name, value := range s.Env {
			for _, m := range expression.FindAllStringSubmatch(value, -1) {
				input, ok := strings.CutPrefix(m[1], "inputs.")
				if _, declared := a.Inputs[input]; ok && !declared {
					t.Errorf("step %q env %s uses undeclared input %q", s.ID, name, input)
				}
			}
		}
	}
}

func TestActionOutputs(t *testing.T) {
	a := readAction(t)

	want := map[string]string{
		"total":      "${{ steps.audit.outputs.total }}",
		"coverage":   "${{ steps.audit.outputs.coverage }}",
		"regression": "${{ steps.ratchet.outputs.regression }}",
	}
	if len(a.Outputs) != len(want) {
		t.Errorf("outputs = %v, want exactly %v", a.Outputs, want)
	}
	for name, value := range want {
		if got := a.Outputs[name].Value; got != value {
			t.Errorf("output %q value = %q, want %q", name, got, value)
		}
	}
}

func TestActionRatchetUsesReport(t *testing.T) {
	a := readAction(t)

	step := launcherStep(t, a, "ratchet")

	if step.ID != "ratchet" {
		t.Errorf("ratchet step id = %q, want ratchet (outputs read steps.ratchet)", step.ID)
	}
	if !strings.Contains(step.Run, `--report "$RUNNER_TEMP/ai-setup.json"`) {
		t.Errorf("ratchet step run = %q, want it to reuse the audit's report", step.Run)
	}
	if step.If != "inputs.ratchet == 'true'" {
		t.Errorf("ratchet step if = %q, want %q", step.If, "inputs.ratchet == 'true'")
	}
	if got := step.Env["AI_SETUP_CACHE_DIR"]; got != toolCache {
		t.Errorf("ratchet step AI_SETUP_CACHE_DIR = %q, want %q", got, toolCache)
	}
	if ratchet, summary := stepIndex(a, withID("ratchet")), stepIndex(a, func(s actionStep) bool { return s.If == "always()" }); ratchet < summary {
		t.Errorf("ratchet step at %d, want it after the summary step at %d so the report comes first", ratchet, summary)
	}
}

// GitHub rejects an action whose metadata has no name or description.
func TestActionMetadataDescribesItself(t *testing.T) {
	a := readAction(t)

	if a.Name == "" || a.Description == "" {
		t.Errorf("name = %q, description = %q, want both set", a.Name, a.Description)
	}
	for name, input := range a.Inputs {
		if input.Description == "" {
			t.Errorf("input %q has no description", name)
		}
	}
	for name, output := range a.Outputs {
		if output.Description == "" {
			t.Errorf("output %q has no description", name)
		}
	}
}
