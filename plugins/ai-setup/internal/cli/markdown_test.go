package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditMDWritesFile(t *testing.T) {
	md := filepath.Join(t.TempDir(), "r.md")

	got := runIn(t, t.TempDir(), nil, "audit", copyFixture(t, failFixtureRepo), "--offline", "--md", md)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	b, err := os.ReadFile(md)
	if err != nil {
		t.Fatalf("r.md missing: %v", err)
	}
	if len(b) == 0 {
		t.Errorf("r.md is empty, want a Markdown report")
	}
}

func TestAuditMDWithoutJSONPrintsNoJSON(t *testing.T) {
	md := filepath.Join(t.TempDir(), "r.md")

	got := runIn(t, t.TempDir(), nil, "audit", copyFixture(t, failFixtureRepo), "--offline", "--md", md)

	if got.exit != 0 || got.stdout != "" {
		t.Errorf("exit = %d, stdout = %q, want 0 and no JSON on stdout when only --md is given", got.exit, got.stdout)
	}
}

func TestAuditMDIntoMissingDirExits2(t *testing.T) {
	md := filepath.Join(t.TempDir(), "missing", "r.md")

	got := runIn(t, t.TempDir(), nil, "audit", copyFixture(t, failFixtureRepo), "--offline", "--json", filepath.Join(t.TempDir(), "r.json"), "--md", md)

	if got.exit != 2 || !strings.Contains(got.stderr, md) {
		t.Errorf("exit = %d, stderr = %q, want 2 naming %s", got.exit, got.stderr, md)
	}
}

const reportUsage = "usage: ai-setup report <report.json>"

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(b)
}

// auditJSONAndMD runs an offline audit of repo writing both reports and
// returns their paths.
func auditJSONAndMD(t *testing.T, repo string) (jsonPath, mdPath string) {
	t.Helper()
	dir := t.TempDir()
	jsonPath, mdPath = filepath.Join(dir, "r.json"), filepath.Join(dir, "r.md")
	got := runIn(t, t.TempDir(), nil, "audit", repo, "--offline", "--json", jsonPath, "--md", mdPath)
	if got.exit != 0 {
		t.Fatalf("audit exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	return jsonPath, mdPath
}

func TestAuditMDShowsDisabledJustification(t *testing.T) {
	repo := repoWithUnclassifiedDeploy(t)
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "disable": [
		{"check": "`+secretScanningCheck+`", "justification": "scanned outside CI"}
	]}`)

	_, md := auditJSONAndMD(t, repo)

	if want := "- `" + secretScanningCheck + "` (secrets): scanned outside CI\n"; !strings.Contains(readFile(t, md), want) {
		t.Errorf("r.md = %q, want it to contain %q", readFile(t, md), want)
	}
}

func TestReportSubcommandEqualsAuditMD(t *testing.T) {
	jsonPath, mdPath := auditJSONAndMD(t, copyFixture(t, failFixtureRepo))

	got := run(t, "report", jsonPath)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	if want := readFile(t, mdPath); got.stdout != want {
		t.Errorf("report stdout =\n%s\nwant the audit's Markdown\n%s", got.stdout, want)
	}
}

func TestReportMDToFile(t *testing.T) {
	jsonPath, mdPath := auditJSONAndMD(t, copyFixture(t, failFixtureRepo))
	out := filepath.Join(t.TempDir(), "again.md")

	got := run(t, "report", jsonPath, "--md", out)

	if got.exit != 0 || got.stdout != "" {
		t.Fatalf("exit = %d, stdout = %q, want 0 and nothing on stdout\nstderr: %s", got.exit, got.stdout, got.stderr)
	}
	if readFile(t, out) != readFile(t, mdPath) {
		t.Errorf("%s differs from the audit's Markdown", out)
	}
}

func TestReportMDIntoMissingDirExits2(t *testing.T) {
	jsonPath, _ := auditJSONAndMD(t, copyFixture(t, failFixtureRepo))
	out := filepath.Join(t.TempDir(), "missing", "r.md")

	assertExit2(t, run(t, "report", jsonPath, "--md", out), out)
}

func TestReportUnknownSchemaVersionExits2(t *testing.T) {
	jsonPath, _ := auditJSONAndMD(t, copyFixture(t, failFixtureRepo))
	doc := strings.Replace(readFile(t, jsonPath), `"schemaVersion": 1`, `"schemaVersion": 2`, 1)

	assertExit2(t, run(t, "report", writeFile(t, "v2.json", doc)), "schemaVersion")
}

func TestReportInvalidJSONExits2(t *testing.T) {
	file := writeFile(t, "broken.json", "{")

	assertExit2(t, run(t, "report", file), "broken.json")
}

func TestReportMissingFileExits2(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")

	assertExit2(t, run(t, "report", missing), "missing.json")
}

func TestReportUsageErrorsExit2(t *testing.T) {
	for name, args := range map[string][]string{
		"no file":      {"report"},
		"two files":    {"report", "a.json", "b.json"},
		"unknown flag": {"report", "a.json", "--nope"},
	} {
		t.Run(name, func(t *testing.T) {
			assertExit2(t, run(t, args...), reportUsage)
		})
	}
}

const goldenMarkdown = "testdata/golden/report.md"

func TestGoldenMarkdown(t *testing.T) {
	got := runIn(t, t.TempDir(), []string{sourceDateEpoch + "=0"}, "audit", copyFixture(t, goldenRepo), "--offline", "--md", "-")
	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}

	if *update {
		if err := os.WriteFile(goldenMarkdown, []byte(got.stdout), 0o644); err != nil {
			t.Fatalf("updating %s: %v", goldenMarkdown, err)
		}
	}
	if want := readFile(t, goldenMarkdown); got.stdout != want {
		t.Errorf("Markdown of %s differs from %s (run with -update after reviewing):\n%s", goldenRepo, goldenMarkdown, got.stdout)
	}
}
