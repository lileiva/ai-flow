package conformance_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/conformance"
)

const officialPacks = "../../packs"

func TestCasesEmptyRoot(t *testing.T) {
	cases, err := conformance.Cases(t.TempDir())
	if err != nil {
		t.Fatalf("Cases(empty) error = %v, want nil", err)
	}
	if len(cases) != 0 {
		t.Errorf("len(cases) = %d, want 0", len(cases))
	}
}

func TestCasesFindsTracerFixtures(t *testing.T) {
	cases, err := conformance.Cases(officialPacks)
	if err != nil {
		t.Fatalf("Cases(%s) error = %v, want nil", officialPacks, err)
	}
	if len(cases) < 4 {
		t.Fatalf("len(cases) = %d, want >= 4", len(cases))
	}
	for _, c := range cases {
		if got := filepath.Base(filepath.Dir(c.Dir)); got != c.Status {
			t.Errorf("%s: Status = %q, want the fixture dir %q", c.Dir, c.Status, got)
		}
		if got := filepath.Base(c.Dir); got != c.Name {
			t.Errorf("%s: Name = %q, want %q", c.Dir, c.Name, got)
		}
	}

	fail := findCase(t, cases, "github-actions/qa-deploy-gated-on-ci", "fail", "push-reusable-no-gate")
	if fail.Pack != "github-actions" {
		t.Errorf("Pack = %q, want %q", fail.Pack, "github-actions")
	}
	want := []string{".github/workflows/deploy-staging.yml"}
	if !slices.Equal(fail.Expect.EvidencePaths, want) {
		t.Errorf("Expect.EvidencePaths = %v, want %v", fail.Expect.EvidencePaths, want)
	}
	for _, name := range []string{"needs-ci-workflow-call", "workflow-run-success"} {
		findCase(t, cases, "github-actions/qa-deploy-gated-on-ci", "pass", name)
	}
	findCase(t, cases, "github-actions/qa-deploy-gated-on-ci", "skip", "no-qa-deploy")
}

func TestCasesIgnoresDirsOutsideTheFixtureLayout(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{
		"p/checks/c/fixtures/pass/ok/nested/deeper",
		"p/checks/c/fixtures/other/x",
		"p/notchecks/c/fixtures/pass/x",
		"p/checks/c/notfixtures/pass/x",
	} {
		mkdirAll(t, filepath.Join(root, dir))
	}
	writeFile(t, filepath.Join(root, "p/checks/c/fixtures/pass/stray-file"), "")

	cases, err := conformance.Cases(root)
	if err != nil {
		t.Fatalf("Cases error = %v, want nil", err)
	}
	if len(cases) != 1 || cases[0].CheckID != "p/c" || cases[0].Name != "ok" {
		t.Fatalf("cases = %+v, want only p/c pass/ok", cases)
	}
	if cases[0].Expect.EvidencePaths != nil {
		t.Errorf("Expect.EvidencePaths = %v, want nil without an expect file", cases[0].Expect.EvidencePaths)
	}
}

func TestCasesMissingRootErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	if _, err := conformance.Cases(missing); err == nil {
		t.Errorf("Cases(%s) error = nil, want error", missing)
	}
}

func TestCasesInvalidExpectErrors(t *testing.T) {
	root := t.TempDir()
	mkdirAll(t, filepath.Join(root, "p/checks/c/fixtures/fail/x"))
	writeFile(t, filepath.Join(root, "p/checks/c/fixtures/fail/x.expect.json"), `{"evidencePath": []}`)

	_, err := conformance.Cases(root)
	if err == nil || !strings.Contains(err.Error(), "x.expect.json") {
		t.Errorf("Cases error = %v, want an error naming x.expect.json", err)
	}
}

func TestCasesUnreadableExpectErrors(t *testing.T) {
	root := t.TempDir()
	mkdirAll(t, filepath.Join(root, "p/checks/c/fixtures/fail/x"))
	mkdirAll(t, filepath.Join(root, "p/checks/c/fixtures/fail/x.expect.json"))

	if _, err := conformance.Cases(root); err == nil {
		t.Errorf("Cases error = nil, want error for an unreadable expect file")
	}
}

func mkdirAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func findCase(t *testing.T, cases []conformance.Case, checkID, status, name string) conformance.Case {
	t.Helper()
	for _, c := range cases {
		if c.CheckID == checkID && c.Status == status && c.Name == name {
			return c
		}
	}
	t.Fatalf("case %s/%s/%s not found in %d cases", checkID, status, name, len(cases))
	return conformance.Case{}
}
