package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	agentInstructionsCheck = "core/agent-instructions-present"
	ratchetUsageLine       = "usage: ai-setup ratchet <repo>"
)

// instructedRepo is a repo whose only scoring check, agent instructions,
// passes.
func instructedRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	writeRepoFile(t, repo, "CLAUDE.md", "# Agent notes\n")
	return repo
}

// ratchet runs `ratchet repo args...` from an empty working directory.
func ratchet(t *testing.T, repo string, args ...string) result {
	t.Helper()
	return runIn(t, t.TempDir(), nil, append([]string{"ratchet", repo}, args...)...)
}

func TestRatchetCheckDropExits1(t *testing.T) {
	repo := instructedRepo(t)
	updateBaseline(t, repo, filepath.Join(repo, defaultBaseline), nil)
	if err := os.Remove(filepath.Join(repo, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}

	got := ratchet(t, repo)

	if got.exit != 1 {
		t.Errorf("exit = %d, want 1\nstderr: %s", got.exit, got.stderr)
	}
	if row := "| `" + agentInstructionsCheck + "` | 1.00 | 0.00 |"; !strings.Contains(got.stdout, row) {
		t.Errorf("stdout =\n%s\nwant the row %q", got.stdout, row)
	}
}

// assertRatchetRejected requires exit 2, an empty stdout, no panic and a
// stderr naming each want.
func assertRatchetRejected(t *testing.T, got result, want ...string) {
	t.Helper()
	if got.exit != 2 {
		t.Errorf("exit = %d, want 2\nstderr: %s", got.exit, got.stderr)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want nothing", got.stdout)
	}
	for _, w := range append([]string{"ai-setup"}, want...) {
		if !strings.Contains(got.stderr, w) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, w)
		}
	}
	if strings.Contains(got.stderr, "panic") {
		t.Errorf("stderr = %q, want no panic", got.stderr)
	}
}

func TestRatchetNoBaselineExits2(t *testing.T) {
	repo := instructedRepo(t)

	got := ratchet(t, repo)

	assertRatchetRejected(t, got, "baseline --update", defaultBaseline)
}

func TestRatchetUnknownSchemaVersionExits2(t *testing.T) {
	repo := instructedRepo(t)
	path := filepath.Join(repo, defaultBaseline)
	doc := updateBaseline(t, repo, path, nil)
	writeRepoFile(t, repo, defaultBaseline, strings.Replace(string(doc), `"schemaVersion": 1`, `"schemaVersion": 2`, 1))

	got := ratchet(t, repo)

	assertRatchetRejected(t, got, defaultBaseline, "baseline.v1", "schemaVersion")
}

func TestRatchetEqualExits0(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)
	updateBaseline(t, repo, filepath.Join(repo, defaultBaseline), nil)

	got := ratchet(t, repo)

	if got.exit != 0 {
		t.Errorf("exit = %d, want 0\nstdout: %s\nstderr: %s", got.exit, got.stdout, got.stderr)
	}
	if !strings.Contains(got.stdout, "No check went down since the baseline.") {
		t.Errorf("stdout =\n%s\nwant it to say nothing went down", got.stdout)
	}
}

func TestRatchetNeverWritesBaseline(t *testing.T) {
	repo := instructedRepo(t)
	path := filepath.Join(repo, defaultBaseline)
	before := updateBaseline(t, repo, path, nil)
	old := time.Unix(1_000_000_000, 0)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}

	got := ratchet(t, repo)

	if got.exit != 1 {
		t.Errorf("exit = %d, want 1\nstderr: %s", got.exit, got.stderr)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Errorf("baseline mtime = %v, want %v (untouched)", info.ModTime(), old)
	}
	if after := readFile(t, path); after != string(before) {
		t.Errorf("baseline =\n%s\nwant it unchanged\n%s", after, before)
	}
}

func TestRatchetUsesReportFlag(t *testing.T) {
	repo := instructedRepo(t)
	updateBaseline(t, repo, filepath.Join(repo, defaultBaseline), nil)
	saved := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(saved, auditRaw(t, t.TempDir()), 0o644); err != nil {
		t.Fatal(err)
	}

	got := ratchet(t, repo, "--report", saved)

	if got.exit != 1 {
		t.Errorf("exit = %d, want 1 (the saved report has no agent instructions)\nstderr: %s", got.exit, got.stderr)
	}
	if !strings.Contains(got.stdout, agentInstructionsCheck) {
		t.Errorf("stdout =\n%s\nwant the regression of %s from the saved report", got.stdout, agentInstructionsCheck)
	}
}

func TestRatchetUsageErrorsExit2(t *testing.T) {
	repo := t.TempDir()
	for name, args := range map[string][]string{
		"no arguments":   {},
		"unknown flag":   {repo, "--nope"},
		"extra argument": {repo, "other"},
	} {
		t.Run(name, func(t *testing.T) {
			got := runIn(t, t.TempDir(), nil, append([]string{"ratchet"}, args...)...)

			assertRatchetRejected(t, got, ratchetUsageLine)
		})
	}
}

func TestRatchetRepoMissingExits2(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-repo")

	assertRatchetRejected(t, ratchet(t, missing), "no-such-repo")
}

func TestRatchetInvalidConfigExits2(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "threshold": 11}`)

	assertRatchetRejected(t, ratchet(t, repo), "config", ".ai-setup.json")
}

func TestRatchetUnreadableBaselineExits2(t *testing.T) {
	repo := instructedRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, defaultBaseline), 0o755); err != nil {
		t.Fatal(err)
	}

	assertRatchetRejected(t, ratchet(t, repo), defaultBaseline, "is a directory")
}

func TestRatchetInvalidPacksDirExits2(t *testing.T) {
	repo := instructedRepo(t)
	updateBaseline(t, repo, filepath.Join(repo, defaultBaseline), nil)
	dir := absPath(t, filepath.Join(badPacks, "invalid-manifest"))

	assertRatchetRejected(t, ratchet(t, repo, "--packs-dir", dir), "loading packs", "pack.json")
}

func TestRatchetReportMissingExits2(t *testing.T) {
	repo := instructedRepo(t)
	updateBaseline(t, repo, filepath.Join(repo, defaultBaseline), nil)
	missing := filepath.Join(t.TempDir(), "r.json")

	assertRatchetRejected(t, ratchet(t, repo, "--report", missing), "r.json")
}

func TestRatchetBaselineFlag(t *testing.T) {
	repo := instructedRepo(t)
	path := filepath.Join(t.TempDir(), "baseline.json")
	updateBaseline(t, repo, path, nil, "--baseline", path)
	if err := os.Remove(filepath.Join(repo, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}

	got := ratchet(t, repo, "--baseline", path)

	if got.exit != 1 {
		t.Errorf("exit = %d, want 1 against the --baseline file\nstderr: %s", got.exit, got.stderr)
	}
}

func TestRatchetBaselineFromConfig(t *testing.T) {
	repo := instructedRepo(t)
	writeRepoFile(t, repo, ".ai-setup.json", configuredBaseline)
	updateBaseline(t, repo, filepath.Join(repo, "ci", "ai-setup-baseline.json"), nil)

	got := ratchet(t, repo)

	if got.exit != 0 {
		t.Errorf("exit = %d, want 0 against the config's baseline\nstderr: %s", got.exit, got.stderr)
	}
}
