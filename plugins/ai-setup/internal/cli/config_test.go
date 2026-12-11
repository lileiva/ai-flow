package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditConfigFlagIsRead(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	writeRepoFile(t, filepath.Dir(config), filepath.Base(config), "{not json")

	got := runIn(t, t.TempDir(), nil, "audit", t.TempDir(), "--offline", "--config", config)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2\nstderr: %s", got.exit, got.stderr)
	}
	if !strings.Contains(got.stderr, config) {
		t.Errorf("stderr = %q, want it to name the config file %s", got.stderr, config)
	}
}

func TestAuditConfigFlagMissingFileExits2(t *testing.T) {
	config := filepath.Join(t.TempDir(), "missing.json")

	got := runIn(t, t.TempDir(), nil, "audit", t.TempDir(), "--offline", "--config", config)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2\nstderr: %s", got.exit, got.stderr)
	}
	if !strings.Contains(got.stderr, config) {
		t.Errorf("stderr = %q, want it to name the missing config file %s", got.stderr, config)
	}
}

func TestAuditConfigFlagValidRuns(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	writeRepoFile(t, filepath.Dir(config), filepath.Base(config), `{"schemaVersion": 1}`)

	got := runIn(t, t.TempDir(), nil, "audit", t.TempDir(), "--offline", "--config", config)

	if got.exit != 0 {
		t.Errorf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
}

// auditWithRepoConfig audits a repo whose root .ai-setup.json holds content.
func auditWithRepoConfig(t *testing.T, content string) result {
	t.Helper()
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", content)
	return runIn(t, t.TempDir(), nil, "audit", repo, "--offline", "--json", filepath.Join(t.TempDir(), "r.json"))
}

func assertConfigRejected(t *testing.T, got result, want ...string) {
	t.Helper()
	if got.exit != 2 {
		t.Errorf("exit = %d, want 2\nstderr: %s", got.exit, got.stderr)
	}
	for _, w := range append([]string{".ai-setup.json"}, want...) {
		if !strings.Contains(got.stderr, w) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, w)
		}
	}
}

func TestNegativeWeightExits2(t *testing.T) {
	got := auditWithRepoConfig(t, `{"schemaVersion": 1, "weights": {"layers": {"ci": -1}}}`)

	assertConfigRejected(t, got, "/weights/layers/ci")
}

func TestUnknownLayerExits2(t *testing.T) {
	got := auditWithRepoConfig(t, `{"schemaVersion": 1, "weights": {"layers": {"foo": 1}}}`)

	assertConfigRejected(t, got, "/weights/layers", "foo")
}

func TestAllLayersZeroExits2(t *testing.T) {
	got := auditWithRepoConfig(t, `{"schemaVersion": 1, "weights": {"layers": {
		"ci": 0, "coverage": 0, "escapes": 0, "secrets": 0,
		"qa-deploy": 0, "prod-protection": 0, "post-deploy-verify": 0, "agent-context": 0
	}}}`)

	assertConfigRejected(t, got, "every layer weighs 0")
}

func TestConfigAtRepoRootUsedByDefault(t *testing.T) {
	got := auditWithRepoConfig(t, `{"schemaVersion": 2}`)

	assertConfigRejected(t, got, "/schemaVersion")
}

func TestConfigUnreadableExits2(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1}`)
	if err := os.Chmod(filepath.Join(repo, ".ai-setup.json"), 0); err != nil {
		t.Fatal(err)
	}

	got := runIn(t, t.TempDir(), nil, "audit", repo, "--offline")

	assertConfigRejected(t, got, "permission denied")
}

func TestNoAiFlowJSONRequired(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "weights": {"layers": {"ci": 3}}}`)

	report := auditToFile(t, repo)

	if got := statusOf(t, report, "core/qa-verify-map-present"); got != "skip" {
		t.Errorf("core/qa-verify-map-present status = %q, want %q without .ai-flow.json", got, "skip")
	}
}
