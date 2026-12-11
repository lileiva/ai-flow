package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const auditUsageLine = "usage: ai-setup audit <repo>"

type auditReport struct {
	Checks []struct {
		ID            string   `json:"id"`
		Status        string   `json:"status"`
		Score         *float64 `json:"score"`
		Summary       string   `json:"summary"`
		Justification string   `json:"justification"`
	} `json:"checks"`
	Warnings []string `json:"warnings"`
}

func decodeReport(t *testing.T, b []byte) auditReport {
	t.Helper()
	var report auditReport
	if err := json.Unmarshal(b, &report); err != nil {
		t.Fatalf("report = %q, want a JSON report: %v", b, err)
	}
	return report
}

// statusOf returns the status of the check id in report, failing the test when
// the report has no entry for it.
func statusOf(t *testing.T, report auditReport, id string) string {
	t.Helper()
	for _, c := range report.Checks {
		if c.ID == id {
			return c.Status
		}
	}
	t.Fatalf("checks = %+v, want an entry for %s", report.Checks, id)
	return ""
}

// auditToFile runs audit on repo with --json into a temporary file and
// returns the decoded report.
func auditToFile(t *testing.T, repo string, args ...string) auditReport {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.json")
	got := runIn(t, t.TempDir(), nil, append([]string{"audit", repo, "--offline", "--json", out}, args...)...)
	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("reading report: %v", err)
	}
	return decodeReport(t, b)
}

func TestAuditWritesJSON(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)
	out := filepath.Join(t.TempDir(), "r.json")

	got := runIn(t, t.TempDir(), nil, "audit", repo, "--offline", "--json", out)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("reading report: %v", err)
	}
	var report map[string]any
	if err := json.Unmarshal(b, &report); err != nil {
		t.Errorf("report = %q, want a JSON object: %v", b, err)
	}
}

func TestAuditFailFixtureReportsFail(t *testing.T) {
	report := auditToFile(t, copyFixture(t, failFixtureRepo))

	if got := statusOf(t, report, qaDeployCheck); got != "fail" {
		t.Errorf("status = %q, want %q", got, "fail")
	}
}

func TestAuditCheckFilterUnknownIDYieldsNoChecks(t *testing.T) {
	report := auditToFile(t, copyFixture(t, failFixtureRepo), "--check", "nope/x")

	if len(report.Checks) != 0 {
		t.Errorf("len(checks) = %d, want 0 (checks: %+v)", len(report.Checks), report.Checks)
	}
}

func TestAuditJSONDashToStdout(t *testing.T) {
	cwd := t.TempDir()

	got := runIn(t, cwd, nil, "audit", copyFixture(t, failFixtureRepo), "--offline", "--json", "-")

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	report := decodeReport(t, []byte(got.stdout))
	if got := statusOf(t, report, qaDeployCheck); got != "fail" {
		t.Errorf("%s status = %q, want %q on stdout", qaDeployCheck, got, "fail")
	}
	if _, err := os.Stat(filepath.Join(cwd, "-")); err == nil {
		t.Errorf("audit created a file named \"-\", want the report on stdout only")
	}
}

func TestAuditRunsOnlyDetectedPacks(t *testing.T) {
	report := auditToFile(t, t.TempDir())

	for _, c := range report.Checks {
		if !strings.HasPrefix(c.ID, "core/") {
			t.Errorf("check %s ran in a repo without workflows, want only the always-detected core pack (checks: %+v)", c.ID, report.Checks)
		}
	}
	if got := statusOf(t, report, "core/agent-instructions-present"); got != "fail" {
		t.Errorf("core/agent-instructions-present status = %q, want %q", got, "fail")
	}
}

func TestAuditWithoutNxJSONOmitsNxPack(t *testing.T) {
	repo := t.TempDir()
	for name, content := range map[string]string{
		"package.json":          `{"name":"app","devDependencies":{"typescript":"^5"}}`,
		"eslint.config.mjs":     "export default [];\n",
		"apps/api/project.json": `{"name":"api"}`,
	} {
		writeRepoFile(t, repo, name, content)
	}

	report := auditToFile(t, repo)

	for _, c := range report.Checks {
		if strings.HasPrefix(c.ID, "nx-monorepo/") {
			t.Errorf("check %s ran in a repo without nx.json, want no nx-monorepo checks", c.ID)
		}
	}
	statusOf(t, report, "typescript-node/escape-hatch-count")
}

func writeRepoFile(t *testing.T, repo, name, content string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAuditWithoutRepoExits2WithUsage(t *testing.T) {
	got := runIn(t, t.TempDir(), nil, "audit")

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if !strings.Contains(got.stderr, auditUsageLine) || strings.Contains(got.stderr, "panic") {
		t.Errorf("stderr = %q, want audit usage without a panic", got.stderr)
	}
}

func TestAuditMissingRepoExits2(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no", "existe")

	assertExit2(t, runIn(t, t.TempDir(), nil, "audit", missing), "ai-setup: repository not found: "+missing)
}

func TestAuditRepoIsFileExits2(t *testing.T) {
	dir := t.TempDir()
	writeRepoFile(t, dir, "file", "x")
	file := filepath.Join(dir, "file")

	assertExit2(t, runIn(t, t.TempDir(), nil, "audit", file), "ai-setup: "+file+": not a directory")
}

func TestAuditRepoBelowFileExits2(t *testing.T) {
	dir := t.TempDir()
	writeRepoFile(t, dir, "file", "x")
	below := filepath.Join(dir, "file", "repo")

	assertExit2(t, runIn(t, t.TempDir(), nil, "audit", below), "ai-setup: stat "+below+": not a directory")
}

func TestAuditUnknownFlagExits2(t *testing.T) {
	out := filepath.Join(t.TempDir(), "r.json")

	got := runIn(t, t.TempDir(), nil, "audit", copyFixture(t, failFixtureRepo), "--bogus", "--json", out)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if !strings.Contains(got.stderr, "bogus") || !strings.Contains(got.stderr, auditUsageLine) {
		t.Errorf("stderr = %q, want the unknown flag and audit usage", got.stderr)
	}
	if _, err := os.Stat(out); err == nil {
		t.Errorf("audit wrote %s, want no report after a usage error", out)
	}
}

func TestAuditExtraArgumentExits2(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)

	got := runIn(t, t.TempDir(), nil, "audit", repo, "--offline", "other")

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if !strings.Contains(got.stderr, auditUsageLine) || strings.Contains(got.stdout, "{") {
		t.Errorf("stderr = %q, stdout = %q, want audit usage and no report", got.stderr, got.stdout)
	}
}

func TestAuditJSONIntoMissingDirExits2(t *testing.T) {
	out := filepath.Join(t.TempDir(), "missing", "r.json")

	got := runIn(t, t.TempDir(), nil, "audit", copyFixture(t, failFixtureRepo), "--offline", "--json", out)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if !strings.Contains(got.stderr, out) {
		t.Errorf("stderr = %q, want it to name %s", got.stderr, out)
	}
}

func TestAuditJSONOverDirectoryExits2LeavingNoTempFile(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "r.json")
	if err := os.MkdirAll(filepath.Join(out, "occupied"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := runIn(t, t.TempDir(), nil, "audit", copyFixture(t, failFixtureRepo), "--offline", "--json", out)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("entries in %s = %v, want only r.json (no temporary file left behind)", parent, entries)
	}
}

func TestAuditNeverExits1OnFindings(t *testing.T) {
	repo := copyFixture(t, goldenRepo)

	got := runIn(t, t.TempDir(), nil, "audit", repo, "--offline", "--md", "-", "--packs-dir", absPath(t, "testdata/packs"))

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0 whatever the checks find\nstderr: %s", got.exit, got.stderr)
	}
	for _, finding := range []string{"### fail:", "### warn:", "### error:", "## Unavailable"} {
		if !strings.Contains(got.stdout, finding) {
			t.Errorf("Markdown report has no %q, want an audit with every kind of finding", finding)
		}
	}
}

func TestStdoutDashForJSONAndMD(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)
	env := []string{sourceDateEpoch + "=0"}
	jsonPath := filepath.Join(t.TempDir(), "r.json")
	mdPath := filepath.Join(t.TempDir(), "r.md")
	toFiles := runIn(t, t.TempDir(), env, "audit", repo, "--offline", "--json", jsonPath, "--md", mdPath)
	if toFiles.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", toFiles.exit, toFiles.stderr)
	}

	got := runIn(t, t.TempDir(), env, "audit", repo, "--offline", "--json", "-", "--md", "-")

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	if want := readFile(t, jsonPath) + readFile(t, mdPath); got.stdout != want {
		t.Errorf("stdout = %q, want the JSON report followed by the Markdown report %q", got.stdout, want)
	}
}
