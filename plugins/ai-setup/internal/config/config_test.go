package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/config"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/scoring"
)

const configName = "team/.ai-setup.json"

const allLayersZero = `{"schemaVersion": 1, "weights": {"layers": {
	"ci": 0, "coverage": 0, "escapes": 0, "secrets": 0,
	"qa-deploy": 0, "prod-protection": 0, "post-deploy-verify": 0, "agent-context": 0
}}}`

// repoWithConfig returns a repo directory whose root holds content as
// .ai-setup.json.
func repoWithConfig(t *testing.T, content string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, config.FileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func assertRejected(t *testing.T, src string, want ...string) {
	t.Helper()
	_, err := config.Parse(configName, []byte(src))
	if err == nil {
		t.Fatalf("Parse(%s) = nil error, want an error containing %q", src, want)
	}
	for _, w := range append([]string{configName}, want...) {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("Parse error = %q, want it to contain %q", err, w)
		}
	}
}

func parse(t *testing.T, src string) config.Config {
	t.Helper()
	cfg, err := config.Parse(configName, []byte(src))
	if err != nil {
		t.Fatalf("Parse(%s): %v", src, err)
	}
	return cfg
}

func TestNoConfigDefaults(t *testing.T) {
	cfg, err := config.Load(t.TempDir(), "")
	if err != nil {
		t.Fatalf("Load without .ai-setup.json: %v", err)
	}

	if cfg.Threshold != nil {
		t.Errorf("threshold = %v, want none", *cfg.Threshold)
	}
	for _, l := range scoring.Compute(nil, cfg.Weights).Layers {
		if l.Weight != 1 {
			t.Errorf("layer %s weight = %d, want 1", l.ID, l.Weight)
		}
	}
	if len(cfg.Weights.Checks) != 0 {
		t.Errorf("check weights = %v, want none", cfg.Weights.Checks)
	}
}

func TestParseReadsWeightsAndThreshold(t *testing.T) {
	cfg := parse(t, `{
		"schemaVersion": 1,
		"weights": {"layers": {"ci": 3, "secrets": 0}, "checks": {"github-actions/ci-on-pull-request": 2}},
		"threshold": 4.5
	}`)

	if got := cfg.Weights.Layers[model.LayerCI]; got != 3 {
		t.Errorf("ci weight = %d, want 3", got)
	}
	if got, ok := cfg.Weights.Layers[model.LayerSecrets]; !ok || got != 0 {
		t.Errorf("secrets weight = (%d, %v), want (0, true)", got, ok)
	}
	if got := cfg.Weights.Checks["github-actions/ci-on-pull-request"]; got != 2 {
		t.Errorf("check weight = %d, want 2", got)
	}
	if cfg.Threshold == nil || *cfg.Threshold != 4.5 {
		t.Errorf("threshold = %v, want 4.5", cfg.Threshold)
	}
}

func TestParseIntegralFloatWeight(t *testing.T) {
	cfg := parse(t, `{"schemaVersion": 1, "weights": {"layers": {"ci": 3.0}, "checks": {"core/x": 2.0}}}`)

	if got := cfg.Weights.Layers[model.LayerCI]; got != 3 {
		t.Errorf("ci weight = %d, want 3", got)
	}
	if got := cfg.Weights.Checks["core/x"]; got != 2 {
		t.Errorf("core/x weight = %d, want 2", got)
	}
}

func TestNegativeWeightRejected(t *testing.T) {
	assertRejected(t, `{"schemaVersion": 1, "weights": {"layers": {"ci": -1}}}`, "/weights/layers/ci")
}

func TestUnknownLayerRejected(t *testing.T) {
	assertRejected(t, `{"schemaVersion": 1, "weights": {"layers": {"foo": 1}}}`, "/weights/layers", "foo")
}

func TestInvalidJSONRejected(t *testing.T) {
	assertRejected(t, `{"schemaVersion": 1,`, "invalid JSON")
}

func TestAllLayersZeroRejected(t *testing.T) {
	assertRejected(t, allLayersZero, "/weights/layers", "every layer weighs 0")
}

func TestOneLayerLeftAtDefaultAccepted(t *testing.T) {
	cfg := parse(t, strings.Replace(allLayersZero, `"agent-context": 0`, `"agent-context": 2`, 1))

	if got := cfg.Weights.Layers[model.LayerAgentContext]; got != 2 {
		t.Errorf("agent-context weight = %d, want 2", got)
	}
	parse(t, strings.Replace(allLayersZero, `, "agent-context": 0`, ``, 1))
}

func TestConfigAtRepoRootUsedByDefault(t *testing.T) {
	repo := repoWithConfig(t, `{"schemaVersion": 1, "threshold": 7}`)

	cfg, err := config.Load(repo, "")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Threshold == nil || *cfg.Threshold != 7 {
		t.Errorf("threshold = %v, want 7 from the repo-root .ai-setup.json", cfg.Threshold)
	}
}

func TestConfigFlagWinsOverRepoRoot(t *testing.T) {
	repo := repoWithConfig(t, `{"schemaVersion": 1, "threshold": 7}`)
	flagged := filepath.Join(t.TempDir(), "ci.json")
	if err := os.WriteFile(flagged, []byte(`{"schemaVersion": 1, "threshold": 3}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(repo, flagged)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Threshold == nil || *cfg.Threshold != 3 {
		t.Errorf("threshold = %v, want 3 from --config", cfg.Threshold)
	}
}

func TestRepoRootConfigInvalidNamesFile(t *testing.T) {
	repo := repoWithConfig(t, `{"schemaVersion": 2}`)

	_, err := config.Load(repo, "")

	if err == nil || !strings.Contains(err.Error(), filepath.Join(repo, config.FileName)) {
		t.Errorf("Load error = %v, want it to name %s", err, filepath.Join(repo, config.FileName))
	}
}

func TestConfigUnreadable(t *testing.T) {
	repo := repoWithConfig(t, `{"schemaVersion": 1}`)
	path := filepath.Join(repo, config.FileName)
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}

	_, err := config.Load(repo, "")

	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Load error = %v, want a read error naming %s", err, path)
	}
}

func TestParseReadsDisableJustification(t *testing.T) {
	cfg := parse(t, `{"schemaVersion": 1, "disable": [
		{"check": "github-actions/secret-scanning-in-ci", "justification": "scanned outside CI"}
	]}`)

	got, ok := cfg.Justification("github-actions/secret-scanning-in-ci")
	if !ok || got != "scanned outside CI" {
		t.Errorf("Justification(secret-scanning-in-ci) = (%q, %v), want (%q, true)", got, ok, "scanned outside CI")
	}
	if got, ok := cfg.Justification("core/agent-instructions-present"); ok {
		t.Errorf("Justification(agent-instructions-present) = (%q, true), want not disabled", got)
	}
}

func TestDisableBlankJustificationRejected(t *testing.T) {
	assertRejected(t, `{"schemaVersion": 1, "disable": [{"check": "core/x", "justification": "  "}]}`,
		"/disable/0/justification")
}

func TestDisableWithoutJustificationRejected(t *testing.T) {
	assertRejected(t, `{"schemaVersion": 1, "disable": [{"check": "core/x"}]}`, "/disable/0", "justification")
}

const packAndCheckOptions = `{"schemaVersion": 1, "options": {
	"github-actions": {"qaDeployWorkflows": [".github/workflows/ship.yml"], "prodEnvironments": ["live"]},
	"github-actions/qa-deploy-gated-on-ci": {"qaDeployWorkflows": []}
}}`

func assertOptions(t *testing.T, cfg config.Config, id, want string) {
	t.Helper()
	if got := string(cfg.OptionsFor(id)); got != want {
		t.Errorf("OptionsFor(%s) = %s, want %s", id, got, want)
	}
}

func TestOptionsForMergesCheckOverPack(t *testing.T) {
	cfg := parse(t, packAndCheckOptions)

	assertOptions(t, cfg, "github-actions/qa-deploy-gated-on-ci",
		`{"prodEnvironments":["live"],"qaDeployWorkflows":[]}`)
}

func TestOptionsForOtherCheckGetsPackOptions(t *testing.T) {
	cfg := parse(t, packAndCheckOptions)

	assertOptions(t, cfg, "github-actions/post-deploy-smoke",
		`{"prodEnvironments":["live"],"qaDeployWorkflows":[".github/workflows/ship.yml"]}`)
}

func TestOptionsForCheckOnlyOptions(t *testing.T) {
	cfg := parse(t, `{"schemaVersion": 1, "options": {"typescript-node/escape-hatch-count": {"halfScoreAt": 10}}}`)

	assertOptions(t, cfg, "typescript-node/escape-hatch-count", `{"halfScoreAt":10}`)
}

func TestOptionsForWithoutOptionsIsEmpty(t *testing.T) {
	cfg := parse(t, packAndCheckOptions)

	if got := cfg.OptionsFor("core/agent-instructions-present"); got != nil {
		t.Errorf("OptionsFor(core/agent-instructions-present) = %s, want nil (the runner then passes {})", got)
	}
}

func TestWarningsNameUnknownIDs(t *testing.T) {
	cfg := parse(t, `{"schemaVersion": 1,
		"weights": {"checks": {"core/agent-instructions-present": 2, "core/gone": 1}},
		"disable": [
			{"check": "nope/x", "justification": "typo"},
			{"check": "github-actions/secret-scanning-in-ci", "justification": "scanned outside CI"}
		],
		"options": {"github-actions": {}, "core/agent-instructions-present": {}, "rust": {}, "core/missing": {}}
	}`)

	got := cfg.Warnings(
		[]string{"core", "github-actions"},
		[]string{"core/agent-instructions-present", "github-actions/secret-scanning-in-ci"},
	)

	want := []string{
		`config: disable: unknown check "nope/x"`,
		`config: options: unknown check "core/missing"`,
		`config: options: unknown pack "rust"`,
		`config: weights.checks: unknown check "core/gone"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Warnings = %q\nwant %q", got, want)
	}
}

func TestWarningsNoneWhenEveryIDIsKnown(t *testing.T) {
	cfg := parse(t, packAndCheckOptions)

	if got := cfg.Warnings([]string{"github-actions"}, []string{"github-actions/qa-deploy-gated-on-ci"}); len(got) != 0 {
		t.Errorf("Warnings = %q, want none", got)
	}
}

func TestParseBaselinePath(t *testing.T) {
	cfg := parse(t, `{"schemaVersion": 1, "baseline": "ci/ai-setup-baseline.json"}`)

	if want := "ci/ai-setup-baseline.json"; cfg.Baseline != want {
		t.Errorf("Baseline = %q, want %q", cfg.Baseline, want)
	}
}

func TestBaselinePathUnsetByDefault(t *testing.T) {
	if cfg := parse(t, `{"schemaVersion": 1}`); cfg.Baseline != "" {
		t.Errorf("Baseline = %q, want empty: the caller applies the default path", cfg.Baseline)
	}
}
