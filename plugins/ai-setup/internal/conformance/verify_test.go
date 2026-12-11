package conformance_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/conformance"
)

const (
	tracerCheck = "github-actions/qa-deploy-gated-on-ci"
	fixtureTmp  = "/tmp/conformance-case-123"
)

var tracerFailCase = conformance.Case{
	Pack:    "github-actions",
	CheckID: tracerCheck,
	Status:  "fail",
	Name:    "push-reusable-no-gate",
}

func TestVerifyStatusMismatchCitesCheckAndCase(t *testing.T) {
	report := `{"checks":[{"id":"` + tracerCheck + `","status":"pass","evidence":[]}]}`

	got := conformance.Verify(tracerFailCase, []byte(report), fixtureTmp)

	assertOneMessage(t, got, tracerCheck, "fail/push-reusable-no-gate", `status "pass"`)
}

func TestVerifyMatchingCaseHasNoMessages(t *testing.T) {
	report := `{"checks":[{"id":"other/x","status":"pass"},{"id":"` + tracerCheck + `","status":"fail","evidence":[{"path":".github/workflows/deploy-staging.yml","message":"ungated"}]}]}`

	got := conformance.Verify(tracerFailCase, []byte(report), fixtureTmp)

	if len(got) != 0 {
		t.Errorf("Verify(...) = %q, want no messages", got)
	}
}

func TestVerifyMissingEntryCitesCase(t *testing.T) {
	got := conformance.Verify(tracerFailCase, []byte(`{"checks":[]}`), fixtureTmp)

	assertOneMessage(t, got, tracerCheck, "fail/push-reusable-no-gate", "no entry")
}

func TestVerifyUnparseableReport(t *testing.T) {
	got := conformance.Verify(tracerFailCase, []byte("not json"), fixtureTmp)

	assertOneMessage(t, got, tracerCheck, "fail/push-reusable-no-gate", "not a report")
}

func TestVerifyEvidenceWithTempDirFails(t *testing.T) {
	report := `{"checks":[{"id":"` + tracerCheck + `","status":"fail","evidence":[
		{"path":"` + fixtureTmp + `/a.yml","message":"ungated"},
		{"path":"b.yml","message":"see ` + fixtureTmp + `/b.yml"}]}]}`

	got := conformance.Verify(tracerFailCase, []byte(report), fixtureTmp)

	if len(got) != 2 {
		t.Fatalf("Verify(...) = %q, want 2 messages (path and message)", got)
	}
	for _, msg := range got {
		assertContains(t, msg, tracerCheck, "fail/push-reusable-no-gate", fixtureTmp)
	}
}

func TestVerifyExpectEvidencePathsAndMetrics(t *testing.T) {
	c := tracerFailCase
	c.Status = "warn"
	c.Expect = conformance.Expect{
		EvidencePaths: []string{"present.yml", "absent.yml"},
		Metrics:       map[string]int64{"count": 3, "eslint-disable": 1, "missing": 0},
	}
	report := `{"checks":[{"id":"` + tracerCheck + `","status":"warn","score":0.5,
		"evidence":[{"path":"present.yml","message":"m"}],
		"metrics":{"count":{"value":2,"better":"lower"},"eslint-disable":{"value":1,"better":"lower"}}}]}`

	got := conformance.Verify(c, []byte(report), fixtureTmp)

	if len(got) != 3 {
		t.Fatalf("Verify(...) = %q, want 3 messages (absent.yml, count, missing)", got)
	}
	assertContains(t, got[0], tracerCheck, "warn/push-reusable-no-gate", `"absent.yml"`)
	assertContains(t, got[1], "metric count", "= 2", "want 3")
	assertContains(t, got[2], "metric missing", "absent")
}

func assertOneMessage(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("messages = %q, want exactly 1 containing %q", got, want)
	}
	assertContains(t, got[0], want...)
}

func assertContains(t *testing.T, msg string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(msg, w) {
			t.Errorf("message %q, want it to contain %q", msg, w)
		}
	}
}

func TestMissingFixturesReportsCheckWithoutFail(t *testing.T) {
	cases := []conformance.Case{
		{CheckID: "p/complete", Status: "pass"},
		{CheckID: "p/complete", Status: "fail"},
		{CheckID: "p/pass-only", Status: "pass"},
		{CheckID: "p/pass-only", Status: "skip"},
	}

	got := conformance.MissingFixtures(cases, []string{"p/complete", "p/pass-only", "p/none"})

	want := []string{
		"p/pass-only: no fail fixture",
		"p/none: no pass fixture",
		"p/none: no fail fixture",
	}
	if !slices.Equal(got, want) {
		t.Errorf("MissingFixtures(...) = %q, want %q", got, want)
	}
}

func TestMissingFixturesEscapeHatchCountNeedsWarnInsteadOfFail(t *testing.T) {
	const escapes = "typescript-node/escape-hatch-count"
	passOnly := []conformance.Case{{CheckID: escapes, Status: "pass"}}
	passAndWarn := append(passOnly, conformance.Case{CheckID: escapes, Status: "warn"})

	if got := conformance.MissingFixtures(passAndWarn, []string{escapes}); len(got) != 0 {
		t.Errorf("MissingFixtures(pass+warn) = %q, want none", got)
	}
	want := []string{escapes + ": no warn fixture"}
	if got := conformance.MissingFixtures(passOnly, []string{escapes}); !slices.Equal(got, want) {
		t.Errorf("MissingFixtures(pass only) = %q, want %q", got, want)
	}
}

func TestValidateTreeReportsInvalidManifestAndDirMismatch(t *testing.T) {
	const root = "testdata/bad-tree"

	got := conformance.ValidateTree(root)

	want := [][]string{
		{"bad-check/checks/w/check.json", "no such file"},
		{"bad-check/checks/x/check.json", "check-manifest.v1", "/layer"},
		{"bad-check/checks/y/check.json", `id "bad-check/z", want "bad-check/y"`},
		{"checks-file/checks", "not a directory"},
		{"invalid-manifest/pack.json", "pack-manifest.v1", "version"},
		{"mismatch/pack.json", "checks [listed]", "check dirs [unlisted]"},
		{"no-manifest/pack.json", "no such file"},
	}
	if len(got) != len(want) {
		t.Fatalf("ValidateTree(%s) = %q, want %d messages", root, got, len(want))
	}
	for i, w := range want {
		assertContains(t, got[i], append([]string{root + "/"}, w...)...)
	}
	for _, msg := range got {
		if strings.Contains(msg, "NOTES.md") {
			t.Errorf("message %q names a file under checks/, want files there ignored", msg)
		}
	}
}

func TestValidateTreeReportsRecipeProblems(t *testing.T) {
	const root = "testdata/bad-recipes"

	got := conformance.ValidateTree(root)

	want := [][]string{
		{"bad-manifest/recipes/x/recipe.json", "recipe-manifest.v1", "scope"},
		{"dirs/pack.json", "recipes [listed]", "recipe dirs [unlisted]"},
		{"files/recipes/fix/RECIPE.md", "no such file"},
		{"files/recipes/fix/templates/absent.yml", "no such file"},
		{"id/recipes/fix/recipe.json", `id "id/other", want "id/fix"`},
		{"modes/recipes/fix/recipe.json", "expect covers modes [advisory enforce], want [advisory]"},
		{"modes/recipes/fix/recipe.json", `expect advisory names "modes/d", which the recipe does not fix`},
		{"modes/recipes/fix/recipe.json", "template templates/t.yml is for mode enforce, not one of [advisory]"},
		{"recipes-file/recipes", "not a directory"},
		{"refs/checks/c/check.json", `check refs/c references missing recipe "refs/missing"`},
		{"refs/recipes/fix/recipe.json", `recipe refs/fix fixes missing check "refs/gone"`},
	}
	if len(got) != len(want) {
		t.Fatalf("ValidateTree(%s) = %q, want %d messages", root, got, len(want))
	}
	for i, w := range want {
		assertContains(t, got[i], append([]string{root + "/"}, w...)...)
	}
	for _, msg := range got {
		if strings.Contains(msg, "NOTES.md") {
			t.Errorf("message %q names a file under recipes/, want files there ignored", msg)
		}
	}
}

func TestValidateTreeMissingRoot(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")

	got := conformance.ValidateTree(missing)

	assertOneMessage(t, got, missing, "no such file")
}
