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

const secretScanningCheck = "github-actions/secret-scanning-in-ci"

func TestDisabledCheckReportedDisabled(t *testing.T) {
	repo := repoWithUnclassifiedDeploy(t)
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "disable": [
		{"check": "`+secretScanningCheck+`", "justification": "scanned outside CI"}
	]}`)

	report := auditToFile(t, repo)

	for _, c := range report.Checks {
		if c.ID != secretScanningCheck {
			continue
		}
		if c.Status != "disabled" || c.Justification != "scanned outside CI" || c.Score != nil {
			t.Errorf("%s = status %q, justification %q, score %v; want disabled, %q, null",
				c.ID, c.Status, c.Justification, c.Score, "scanned outside CI")
		}
		return
	}
	t.Fatalf("checks = %+v, want an entry for %s", report.Checks, secretScanningCheck)
}

func TestDisabledCheckIsNotRun(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "disable": [
		{"check": "marker/touch", "justification": "covered elsewhere"}
	]}`)

	report := auditToFile(t, repo, "--packs-dir", absPath(t, "testdata/marker-packs"))

	assertCheckStatus(t, report, "marker/touch", "disabled")
	if _, err := os.Stat(filepath.Join(repo, "ran.marker")); err == nil {
		t.Errorf("marker/touch left ran.marker, want a disabled check not to run")
	}
}

func TestDisableBlankJustificationExits2(t *testing.T) {
	got := auditWithRepoConfig(t, `{"schemaVersion": 1, "disable": [
		{"check": "`+secretScanningCheck+`", "justification": "  "}
	]}`)

	assertConfigRejected(t, got, "/disable/0/justification")
}

func assertWarning(t *testing.T, report auditReport, want string) {
	t.Helper()
	for _, w := range report.Warnings {
		if strings.Contains(w, want) {
			return
		}
	}
	t.Errorf("warnings = %q, want one naming %q", report.Warnings, want)
}

func TestDisableUnknownIDWarns(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "disable": [{"check": "nope/x", "justification": "typo"}]}`)

	assertWarning(t, auditToFile(t, repo), `"nope/x"`)
}

func TestUnknownWeightCheckWarns(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "weights": {"checks": {"core/gone": 2}}}`)

	assertWarning(t, auditToFile(t, repo), `"core/gone"`)
}

func TestUnknownOptionsPackWarns(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "options": {"rust": {}}}`)

	assertWarning(t, auditToFile(t, repo), `"rust"`)
}

func TestKnownIDsOfUndetectedPacksDoNotWarn(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1,
		"disable": [{"check": "nx-monorepo/module-boundaries-effective", "justification": "no nx yet"}],
		"options": {"typescript-node": {"min": 70}}}`)

	if got := auditToFile(t, repo).Warnings; len(got) != 0 {
		t.Errorf("warnings = %q, want none for ids of loaded but undetected packs", got)
	}
}

func TestOptionsReachCheck(t *testing.T) {
	repo := repoWithUnclassifiedDeploy(t)
	before := statusOf(t, auditToFile(t, repo), qaDeployCheck)
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "options": {"github-actions": `+shipAsQADeploy+`}}`)

	after := statusOf(t, auditToFile(t, repo), qaDeployCheck)

	if before != "skip" || after != "fail" {
		t.Errorf("%s status = %q without options and %q with them, want skip then fail", qaDeployCheck, before, after)
	}
}

func TestCheckOptionsOverridePackOptions(t *testing.T) {
	repo := repoWithUnclassifiedDeploy(t)
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "options": {
		"github-actions": `+shipAsQADeploy+`,
		"`+qaDeployCheck+`": {"qaDeployWorkflows": []}
	}}`)

	if got := statusOf(t, auditToFile(t, repo), qaDeployCheck); got != "skip" {
		t.Errorf("%s status = %q, want skip: the check's empty qaDeployWorkflows replaces the pack's list", qaDeployCheck, got)
	}
}
