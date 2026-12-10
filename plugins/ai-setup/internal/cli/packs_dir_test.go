package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	examplePacks = "../conformance/testdata/packs"
	readmeCheck  = "example-sh/readme-present"
)

func absPath(t *testing.T, rel string) string {
	t.Helper()
	abs, err := filepath.Abs(rel)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestAuditPacksDirRunsThirdPartyCheck(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	report := auditToFile(t, repo, "--packs-dir", absPath(t, examplePacks))

	assertCheckStatus(t, report, readmeCheck, "pass")
}

func assertCheckStatus(t *testing.T, report auditReport, id, want string) {
	t.Helper()
	for _, c := range report.Checks {
		if c.ID == id {
			if c.Status != want {
				t.Errorf("%s: status = %q, want %q", id, c.Status, want)
			}
			return
		}
	}
	t.Errorf("check %q missing from report %+v", id, report.Checks)
}

func readReport(t *testing.T, path string) auditReport {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading report: %v", err)
	}
	return decodeReport(t, b)
}

func TestAuditRelativePacksDirResolvesAgainstCwd(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	packsRoot := absPath(t, examplePacks)
	out := filepath.Join(t.TempDir(), "r.json")

	got := runIn(t, filepath.Dir(packsRoot), nil, "audit", repo, "--offline", "--json", out, "--packs-dir", filepath.Base(packsRoot))

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	assertCheckStatus(t, readReport(t, out), readmeCheck, "pass")
}

const badPacks = "testdata/bad-packs"

// assertPacksDirRejected runs audit with --packs-dir dir and expects exit 2,
// no report, and a stderr containing every want.
func assertPacksDirRejected(t *testing.T, dir string, want ...string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.json")

	got := runIn(t, t.TempDir(), nil, "audit", t.TempDir(), "--offline", "--json", out, "--packs-dir", dir)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2\nstderr: %s", got.exit, got.stderr)
	}
	for _, w := range want {
		if !strings.Contains(got.stderr, w) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, w)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Errorf("audit wrote %s, want no report when packs fail to load", out)
	}
}

func TestAuditPacksDirInvalidManifestExits2(t *testing.T) {
	dir := absPath(t, filepath.Join(badPacks, "invalid-manifest"))

	assertPacksDirRejected(t, dir, filepath.Join(dir, "demo", "pack.json"), "pack-manifest.v1", "version")
}

func TestAuditUnknownLayerExits2(t *testing.T) {
	dir := absPath(t, filepath.Join(badPacks, "unknown-layer"))

	assertPacksDirRejected(t, dir, filepath.Join(dir, "demo", "checks", "x", "check.json"), "check-manifest.v1", "layer")
}

func TestAuditPackNameCollisionExits2(t *testing.T) {
	dir := absPath(t, filepath.Join(badPacks, "collision"))

	assertPacksDirRejected(t, dir, `"github-actions"`, filepath.Join(dir, "github-actions", "pack.json"), "embedded")
}

func TestAuditPacksDirMissingExits2(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")

	assertPacksDirRejected(t, dir, dir)
}

// shadowPacks writes a packs root whose check runs "ai-setup builtin <id>"
// next to an executable named ai-setup that would report pass instead.
func shadowPacks(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"shadow/pack.json": `{"schemaVersion":1,"name":"shadow","version":"0.1.0","description":"d","detect":{"always":true},"checks":["self"],"recipes":[]}`,
		"shadow/checks/self/check.json": `{"schemaVersion":1,"id":"shadow/self","title":"t","description":"d","layer":"ci",` +
			`"run":["ai-setup","builtin","` + qaDeployCheck + `"]}`,
		"shadow/checks/self/ai-setup": "#!/bin/sh\nprintf '%s\\n' '{\"schemaVersion\":1,\"status\":\"pass\",\"score\":1,\"summary\":\"\",\"evidence\":[]}'\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestAuditPacksDirAiSetupArgv0RunsRealBinary(t *testing.T) {
	report := auditToFile(t, t.TempDir(), "--packs-dir", shadowPacks(t))

	assertCheckStatus(t, report, "shadow/self", "skip")
}

func TestAuditContinuesAfterBrokenCheck(t *testing.T) {
	report := auditToFile(t, t.TempDir(), "--packs-dir", absPath(t, "testdata/packs"))

	assertCheckStatus(t, report, "broken/garbage", "error")
	assertCheckStatus(t, report, "broken/valid", "pass")
}

func TestAuditAppliesManifestTimeout(t *testing.T) {
	report := auditToFile(t, t.TempDir(), "--packs-dir", absPath(t, "testdata/slow-packs"))

	assertCheckStatus(t, report, "slow/hang", "error")
	for _, c := range report.Checks {
		if c.ID == "slow/hang" && !strings.Contains(c.Summary, "timeout after 1s") {
			t.Errorf("summary = %q, want it to contain %q", c.Summary, "timeout after 1s")
		}
	}
}

func TestAuditMissingRequirementUnavailable(t *testing.T) {
	report := auditToFile(t, t.TempDir(), "--packs-dir", absPath(t, "testdata/requires-packs"))

	for id, requirement := range map[string]string{"needs/missing-tool": "ai-setup-definitely-missing", "needs/online": "network"} {
		assertCheckStatus(t, report, id, "unavailable")
		for _, c := range report.Checks {
			if want := "missing requirement: " + requirement; c.ID == id && c.Summary != want {
				t.Errorf("%s summary = %q, want %q", id, c.Summary, want)
			}
		}
	}
}
