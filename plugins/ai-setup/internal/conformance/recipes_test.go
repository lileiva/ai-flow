package conformance_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/conformance"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
)

const (
	recipesDir           = officialPacks + "/github-actions/recipes"
	secretScanningCheck  = "github-actions/secret-scanning-in-ci"
	qaDeployGatedCheck   = "github-actions/qa-deploy-gated-on-ci"
	secretScanWorkflow   = ".github/workflows/secret-scan.yml"
	advisoryLine         = "continue-on-error: true"
	enforceInstruction   = "delete the line `" + advisoryLine + "`"
	modeAdvisory         = "advisory"
	modeEnforce          = "enforce"
	reviewersWriteCall   = "gh api -X PUT repos/<owner>/<repo>/environments/production"
	reviewersNotExecuted = "the skill shows it and does not run it"
)

// recipe is the part of a recipe.json that says how to apply it and what
// the checks it fixes report afterwards.
type recipe struct {
	Expect    map[string]map[string]string `json:"expect"`
	Templates []struct {
		Source string `json:"source"`
		Target string `json:"target"`
		Mode   string `json:"mode"`
	} `json:"templates"`
}

func readRecipe(t *testing.T, name string) (dir string, r recipe) {
	t.Helper()
	dir = filepath.Join(recipesDir, name)
	if err := json.Unmarshal([]byte(readText(t, filepath.Join(dir, "recipe.json"))), &r); err != nil {
		t.Fatalf("decoding %s/recipe.json: %v", dir, err)
	}
	return dir, r
}

func readText(t *testing.T, path string) string {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

// fixtureRepo copies a fixture case of checkID to a temporary repository.
func fixtureRepo(t *testing.T, checkID, status, name string) string {
	t.Helper()
	pack, check, _ := strings.Cut(checkID, "/")
	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(filepath.Join(officialPacks, pack, "checks", check, "fixtures", status, name))); err != nil {
		t.Fatalf("copying fixture: %v", err)
	}
	return repo
}

// applyTemplates writes each template of the recipe meant for mode over its
// target in repo: the end state RECIPE.md describes for a repository laid
// out like the templates.
func applyTemplates(t *testing.T, repo, dir string, r recipe, mode string) {
	t.Helper()
	for _, tmpl := range r.Templates {
		if tmpl.Mode != "" && tmpl.Mode != mode {
			continue
		}
		target := filepath.Join(repo, filepath.FromSlash(tmpl.Target))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(readText(t, filepath.Join(dir, filepath.FromSlash(tmpl.Source)))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// assertAuditReports audits repo offline for checkID and requires status.
func assertAuditReports(t *testing.T, repo, checkID, status string) {
	t.Helper()
	stdout, stderr, exit := runAudit(t, repo, checkID, false)
	if exit != 0 {
		t.Fatalf("audit exit = %d, want 0\nstderr: %s", exit, stderr)
	}
	applied := conformance.Case{CheckID: checkID, Status: status, Name: "recipe applied"}
	for _, msg := range conformance.Verify(applied, stdout, repo) {
		t.Error(msg)
	}
}

// The first pull request adds a scan that reports without blocking.
func TestSecretScanTemplateAdvisoryIsWarn(t *testing.T) {
	dir, r := readRecipe(t, "secret-scanning")
	if got := r.Expect[modeAdvisory][secretScanningCheck]; got != "warn" {
		t.Errorf("expect.advisory[%s] = %q, want warn", secretScanningCheck, got)
	}
	repo := fixtureRepo(t, secretScanningCheck, "fail", "no-scanner")

	applyTemplates(t, repo, dir, r, modeAdvisory)

	assertAuditReports(t, repo, secretScanningCheck, "warn")
}

// The enforce pull request deletes the advisory line, as RECIPE.md says,
// and the scan then blocks.
func TestSecretScanTemplateEnforceIsPass(t *testing.T) {
	dir, r := readRecipe(t, "secret-scanning")
	if got := r.Expect[modeEnforce][secretScanningCheck]; got != "pass" {
		t.Errorf("expect.enforce[%s] = %q, want pass", secretScanningCheck, got)
	}
	if instructions := strings.Join(strings.Fields(readText(t, filepath.Join(dir, "RECIPE.md"))), " "); !strings.Contains(instructions, enforceInstruction) {
		t.Errorf("RECIPE.md does not say to %s", enforceInstruction)
	}
	repo := fixtureRepo(t, secretScanningCheck, "fail", "no-scanner")
	applyTemplates(t, repo, dir, r, modeEnforce)

	if removed := deleteAdvisoryLines(t, filepath.Join(repo, secretScanWorkflow)); removed != 1 {
		t.Errorf("deleted %d %q lines from %s, want 1", removed, advisoryLine, secretScanWorkflow)
	}

	assertAuditReports(t, repo, secretScanningCheck, "pass")
}

// deleteAdvisoryLines removes the lines that only say advisoryLine from the
// workflow, if it exists, and returns how many it removed.
func deleteAdvisoryLines(t *testing.T, workflow string) int {
	t.Helper()
	src, err := os.ReadFile(workflow)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(src), "\n")
	kept := slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return strings.TrimSpace(line) == advisoryLine })
	if err := os.WriteFile(workflow, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	return len(lines) - len(kept)
}

// Applied to the tracer's failing repository, the gate templates give the
// layout of its passing fixture: the deploy needs a job that calls CI.
func TestGateRecipeVariantMatchesPassFixture(t *testing.T) {
	dir, r := readRecipe(t, "gate-qa-deploy-on-ci")
	if got := r.Expect[modeEnforce][qaDeployGatedCheck]; got != "pass" {
		t.Errorf("expect.enforce[%s] = %q, want pass", qaDeployGatedCheck, got)
	}
	repo := fixtureRepo(t, qaDeployGatedCheck, "fail", "push-reusable-no-gate")

	applyTemplates(t, repo, dir, r, modeEnforce)

	assertAuditReports(t, repo, qaDeployGatedCheck, "pass")
}

// Every template is a workflow the checks can read.
func TestRecipeTemplatesParseAsWorkflows(t *testing.T) {
	templates, err := filepath.Glob(filepath.Join(officialPacks, "*", "recipes", "*", "templates", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(templates) == 0 {
		t.Fatalf("templates = none, want the recipes' templates")
	}
	for _, path := range templates {
		wf, err := gha.Parse(path, []byte(readText(t, path)))
		if err != nil {
			t.Errorf("gha.Parse(%s) error = %v, want nil", path, err)
			continue
		}
		if len(wf.Jobs) == 0 || len(wf.On.Events) == 0 {
			t.Errorf("%s: jobs = %d, events = %q, want a workflow with triggers and jobs", path, len(wf.Jobs), wf.On.Events)
		}
	}
}

// An out-of-repo recipe changes GitHub settings, so its instructions show
// the API call for an admin and never make it.
func TestProdReviewersRecipeShowsTheWriteCallWithoutMakingIt(t *testing.T) {
	instructions := strings.Join(strings.Fields(readText(t, filepath.Join(recipesDir, "prod-environment-reviewers", "RECIPE.md"))), " ")

	for _, want := range []string{reviewersWriteCall, reviewersNotExecuted} {
		if !strings.Contains(instructions, want) {
			t.Errorf("RECIPE.md does not contain %q", want)
		}
	}
}
