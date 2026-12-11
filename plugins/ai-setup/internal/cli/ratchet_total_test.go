package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/version"
)

// halfCoveredRepo has agent instructions, which pass, and an .ai-flow.json
// without a QA map, which fails: agent-context scores 1 and
// post-deploy-verify 0, so the offline total is 5.00 at equal weights.
func halfCoveredRepo(t *testing.T) string {
	t.Helper()
	repo := instructedRepo(t)
	writeRepoFile(t, repo, ".ai-flow.json", `{}`)
	return repo
}

func TestTotalDropByWeightsExits1(t *testing.T) {
	repo := halfCoveredRepo(t)
	baselineNow(t, repo)
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "weights": {"layers": {"post-deploy-verify": 3}}}`)

	got := ratchet(t, repo)

	assertRatchet(t, got, 1, "| Offline total | 5.00 | 2.50 |")
}

// weightedTo42 weighs halfCoveredRepo's layers so its offline total is 4.20.
const weightedTo42 = `"weights": {"layers": {"agent-context": 21, "post-deploy-verify": 29}}`

func TestThresholdBelowExits1(t *testing.T) {
	repo := halfCoveredRepo(t)
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, `+weightedTo42+`, "threshold": 5}`)
	baselineNow(t, repo)

	got := ratchet(t, repo)

	assertRatchet(t, got, 1, "No check went down since the baseline.", "## Threshold\n\nThe offline total 4.20 is below the threshold 5.00.\n")
}

func TestNoThresholdNoGate(t *testing.T) {
	repo := halfCoveredRepo(t)
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, `+weightedTo42+`}`)
	baselineNow(t, repo)

	got := ratchet(t, repo)

	assertRatchet(t, got, 0, "No check went down since the baseline.")
	if strings.Contains(got.stdout, "threshold") {
		t.Errorf("stdout =\n%s\nwant no threshold without one in the config", got.stdout)
	}
}

func TestGeneratorVersionMismatchWarns(t *testing.T) {
	repo := instructedRepo(t)
	path := filepath.Join(repo, defaultBaseline)
	doc := updateBaseline(t, repo, path, nil)
	older := strings.Replace(string(doc), `"version": "`+version.Version+`"`, `"version": "0.0.9"`, 1)
	writeRepoFile(t, repo, defaultBaseline, older)

	got := ratchet(t, repo)

	assertRatchet(t, got, 0, "## Warnings\n\n- The baseline was written by ai-setup 0.0.9 and this audit by ai-setup "+version.Version+": a score change may come from the checks rather than from the repo.\n")
}

const noReviewersFixture = "../../packs/github-actions/checks/prod-environment-reviewers/fixtures/fail/no-reviewers"

// extendedReportWithoutReviewers saves an extended audit of repo, in which
// the reviewers check fails, and returns its path.
func extendedReportWithoutReviewers(t *testing.T, repo string) string {
	t.Helper()
	doc := auditWithEnv(t, repo, pathWith(t, absPath(t, ghStubDir)))
	if status := statusIn(t, decodeScores(t, doc), reviewersCheck); status != "fail" {
		t.Fatalf("%s = %s in the extended audit, want fail", reviewersCheck, status)
	}
	saved := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(saved, doc, 0o644); err != nil {
		t.Fatal(err)
	}
	return saved
}

func statusIn(t *testing.T, r scoreReport, id string) string {
	t.Helper()
	for _, c := range r.Checks {
		if c.ID == id {
			return c.Status
		}
	}
	t.Fatalf("no %s in the report", id)
	return ""
}

func TestExtendedDropIgnored(t *testing.T) {
	for name, reviewersInBaseline := range map[string]bool{
		"baseline without the check":     false,
		"baseline with the check passed": true,
	} {
		t.Run(name, func(t *testing.T) {
			repo := copyFixture(t, noReviewersFixture)
			doc := updateBaseline(t, repo, filepath.Join(repo, defaultBaseline), nil)
			if reviewersInBaseline {
				passed := "\"checks\": {\n    \"" + reviewersCheck + "\": {\"status\": \"pass\", \"score\": 1},\n"
				writeRepoFile(t, repo, defaultBaseline, strings.Replace(string(doc), "\"checks\": {\n", passed, 1))
			}

			got := ratchet(t, repo, "--report", extendedReportWithoutReviewers(t, repo))

			assertRatchet(t, got, 0, "No check went down since the baseline.")
		})
	}
}
