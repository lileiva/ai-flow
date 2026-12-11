package cli_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	qaVerifyMapCheck = "core/qa-verify-map-present"
	qaVerifyMap      = `{"qaVerify": {"map": "qa/map.yaml"}}`
)

// baselineNow writes the repo's default baseline from its current state.
func baselineNow(t *testing.T, repo string) {
	t.Helper()
	updateBaseline(t, repo, filepath.Join(repo, defaultBaseline), nil)
}

func removeRepoPath(t *testing.T, repo, name string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(repo, filepath.FromSlash(name))); err != nil {
		t.Fatal(err)
	}
}

// assertRatchet requires exit want and a stdout containing each line.
func assertRatchet(t *testing.T, got result, want int, lines ...string) {
	t.Helper()
	if got.exit != want {
		t.Errorf("exit = %d, want %d\nstdout: %s\nstderr: %s", got.exit, want, got.stdout, got.stderr)
	}
	for _, l := range lines {
		if !strings.Contains(got.stdout, l) {
			t.Errorf("stdout =\n%s\nwant it to contain %q", got.stdout, l)
		}
	}
}

func TestRatchetImprovementSuggestsUpdate(t *testing.T) {
	repo := instructedRepo(t)
	writeRepoFile(t, repo, ".ai-flow.json", `{}`)
	baselineNow(t, repo)
	writeRepoFile(t, repo, ".ai-flow.json", qaVerifyMap)
	writeRepoFile(t, repo, "qa/map.yaml", "title: smoke\n")

	got := ratchet(t, repo)

	assertRatchet(t, got, 0, "| `"+qaVerifyMapCheck+"` | 0.00 | 1.00 |", "baseline --update")
}

func TestRatchetNewCheckIsNoteNotRegression(t *testing.T) {
	repo := instructedRepo(t)
	writeRepoFile(t, repo, "README.md", "# App\n")
	baselineNow(t, repo)

	got := ratchet(t, repo, "--packs-dir", absPath(t, examplePacks))

	assertRatchet(t, got, 0, "- `"+readmeCheck+"`: new check, not in the baseline")
}

func TestRatchetDisabledWithJustificationIsNote(t *testing.T) {
	repo := instructedRepo(t)
	writeRepoFile(t, repo, ".ai-flow.json", qaVerifyMap)
	writeRepoFile(t, repo, "qa/map.yaml", "title: smoke\n")
	baselineNow(t, repo)
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "disable": [{"check": "`+qaVerifyMapCheck+`", "justification": "verified by the platform team"}]}`)

	got := ratchet(t, repo)

	assertRatchet(t, got, 0, "- `"+qaVerifyMapCheck+"`: disabled since baseline")
}

func TestRatchetDisappearedCheckIsRegression(t *testing.T) {
	t.Run("skipped now", func(t *testing.T) {
		repo := instructedRepo(t)
		writeRepoFile(t, repo, ".ai-flow.json", qaVerifyMap)
		writeRepoFile(t, repo, "qa/map.yaml", "title: smoke\n")
		baselineNow(t, repo)
		removeRepoPath(t, repo, ".ai-flow.json")

		got := ratchet(t, repo)

		assertRatchet(t, got, 1, "| `"+qaVerifyMapCheck+"` | 1.00 | no longer scored (status skip) |")
	})
	t.Run("pack no longer detected", func(t *testing.T) {
		repo := instructedRepo(t)
		writeRepoFile(t, repo, ".github/workflows/ci.yml", "on: pull_request\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: npm test\n")
		baselineNow(t, repo)
		removeRepoPath(t, repo, ".github")

		got := ratchet(t, repo)

		assertRatchet(t, got, 1, "| `github-actions/ci-on-pull-request` | 1.00 | no longer scored (not in the audit) |")
	})
}

// nxRepo is an Nx workspace enforcing module boundaries with n untagged
// projects, so module-boundaries-effective fails with untaggedProjects n.
func nxRepo(t *testing.T, untagged int) string {
	t.Helper()
	repo := t.TempDir()
	writeRepoFile(t, repo, "nx.json", "{}\n")
	writeRepoFile(t, repo, "eslint.config.mjs", "export default [{ rules: { '@nx/enforce-module-boundaries': ['error', {}] } }];\n")
	for i := range untagged {
		addUntaggedProject(t, repo, i)
	}
	return repo
}

func addUntaggedProject(t *testing.T, repo string, i int) {
	t.Helper()
	writeRepoFile(t, repo, filepath.Join("libs", "lib"+strconv.Itoa(i), "project.json"), "{}\n")
}

func TestRatchetMetricWorsenIsRegression(t *testing.T) {
	repo := nxRepo(t, 14)
	baselineNow(t, repo)
	addUntaggedProject(t, repo, 14)

	got := ratchet(t, repo)

	assertRatchet(t, got, 1, "| `nx-monorepo/module-boundaries-effective` metric `untaggedProjects` (lower is better) | 14 | 15 |")
}
