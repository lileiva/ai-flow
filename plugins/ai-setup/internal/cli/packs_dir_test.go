package cli_test

import (
	"os"
	"path/filepath"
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
