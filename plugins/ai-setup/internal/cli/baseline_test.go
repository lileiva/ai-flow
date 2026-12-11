package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
)

// defaultBaseline is where `baseline --update` writes inside the repo.
const defaultBaseline = ".ai-setup/baseline.json"

const baselineUsageLine = "usage: ai-setup baseline --update <repo>"

func TestBaselineUpdateCreatesFile(t *testing.T) {
	repo := t.TempDir()

	got := runIn(t, t.TempDir(), nil, "baseline", "--update", repo)

	if got.exit != 0 {
		t.Errorf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	if _, err := os.Stat(filepath.Join(repo, defaultBaseline)); err != nil {
		t.Fatalf("baseline file missing: %v", err)
	}
}

// updateBaseline runs `baseline --update repo args...` from an empty working
// directory, requires exit 0 and returns the bytes written at path.
func updateBaseline(t *testing.T, repo, path string, env []string, args ...string) []byte {
	t.Helper()
	got := runIn(t, t.TempDir(), env, append([]string{"baseline", "--update", repo}, args...)...)
	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	return []byte(readFile(t, path))
}

// baselineDoc is the part of baseline.v1 these tests read.
type baselineDoc struct {
	Total  json.RawMessage `json:"total"`
	Checks map[string]struct {
		Status string   `json:"status"`
		Score  *float64 `json:"score"`
	} `json:"checks"`
}

func TestBaselineValidatesSchema(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)

	doc := updateBaseline(t, repo, filepath.Join(repo, defaultBaseline), nil)

	if err := contracts.Validate(contracts.BaselineV1, doc); err != nil {
		t.Fatalf("baseline.v1 validation: %v\n%s", err, doc)
	}
	var b baselineDoc
	if err := json.Unmarshal(doc, &b); err != nil {
		t.Fatal(err)
	}
	report := decodeScores(t, auditRaw(t, repo))
	if got, want := compact(t, b.Total), compact(t, report.Score.Offline); !strings.Contains(want, `"total":`+got) {
		t.Errorf("total = %s, want the audit's offline total in %s", got, want)
	}
	gate := b.Checks[qaDeployCheck]
	if gate.Status != "fail" || gate.Score == nil || *gate.Score != 0 {
		t.Errorf("%s = %+v, want status fail with score 0", qaDeployCheck, gate)
	}
}

func TestBaselineIdempotentBytes(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)
	path := filepath.Join(repo, defaultBaseline)

	first := updateBaseline(t, repo, path, nil)
	second := updateBaseline(t, repo, path, nil)

	if string(first) != string(second) {
		t.Errorf("second update =\n%s\nwant the same bytes as the first\n%s", second, first)
	}
}

func TestBaselineNoTimestamp(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)
	path := filepath.Join(repo, defaultBaseline)

	early := updateBaseline(t, repo, path, []string{sourceDateEpoch + "=0"})
	late := updateBaseline(t, repo, path, []string{sourceDateEpoch + "=2000000000"})

	if string(early) != string(late) {
		t.Errorf("baseline changes with the time:\n%s\nvs\n%s", early, late)
	}
	for _, field := range []string{"generatedAt", "1970", "2033"} {
		if strings.Contains(string(early), field) {
			t.Errorf("baseline contains %q, want no timestamp:\n%s", field, early)
		}
	}
}

func TestBaselineFromReportFlag(t *testing.T) {
	extended := filepath.Join(t.TempDir(), "extended.json")
	report := auditWithEnv(t, copyFixture(t, reviewersFixture), pathWith(t, absPath(t, ghStubDir)))
	if err := os.WriteFile(extended, report, 0o644); err != nil {
		t.Fatal(err)
	}
	fromReport := copyFixture(t, reviewersFixture)
	audited := copyFixture(t, reviewersFixture)

	got := updateBaseline(t, fromReport, filepath.Join(fromReport, defaultBaseline), nil, "--report", extended)
	want := updateBaseline(t, audited, filepath.Join(audited, defaultBaseline), nil)

	if string(got) != string(want) {
		t.Errorf("baseline from the extended report =\n%s\nwant the offline audit's baseline\n%s", got, want)
	}
	if strings.Contains(string(got), reviewersCheck) {
		t.Errorf("baseline lists %s, want only offline checks:\n%s", reviewersCheck, got)
	}
}

func TestBaselineCustomPathFlag(t *testing.T) {
	repo := t.TempDir()
	path := filepath.Join(t.TempDir(), "nested", "baseline.json")

	doc := updateBaseline(t, repo, path, nil, "--baseline", path)

	if err := contracts.Validate(contracts.BaselineV1, doc); err != nil {
		t.Errorf("baseline.v1 validation: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, defaultBaseline)); err == nil {
		t.Errorf("%s exists, want only --baseline written", defaultBaseline)
	}
}

const configuredBaseline = `{"schemaVersion": 1, "baseline": "ci/ai-setup-baseline.json"}`

func TestBaselineCustomPathFromConfig(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", configuredBaseline)

	updateBaseline(t, repo, filepath.Join(repo, "ci", "ai-setup-baseline.json"), nil)
}

func TestBaselineFlagWinsOverConfig(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", configuredBaseline)
	path := filepath.Join(t.TempDir(), "baseline.json")

	updateBaseline(t, repo, path, nil, "--baseline", path)

	if _, err := os.Stat(filepath.Join(repo, "ci", "ai-setup-baseline.json")); err == nil {
		t.Errorf("config baseline path written, want --baseline to win")
	}
}

func TestBaselineConfigFlag(t *testing.T) {
	repo := t.TempDir()
	cfg := filepath.Join(t.TempDir(), "team.json")
	if err := os.WriteFile(cfg, []byte(configuredBaseline), 0o644); err != nil {
		t.Fatal(err)
	}

	updateBaseline(t, repo, filepath.Join(repo, "ci", "ai-setup-baseline.json"), nil, "--config", cfg)
}

func TestBaselinePacksDirFlag(t *testing.T) {
	repo := t.TempDir()
	path := filepath.Join(repo, defaultBaseline)

	doc := updateBaseline(t, repo, path, nil, "--packs-dir", absPath(t, examplePacks))

	if !strings.Contains(string(doc), readmeCheck) {
		t.Errorf("baseline =\n%s\nwant the third-party check %s", doc, readmeCheck)
	}
}

// assertBaselineRejected runs baseline with args and requires exit 2, a
// stderr naming each want, and no baseline in repo.
func assertBaselineRejected(t *testing.T, repo string, args []string, want ...string) {
	t.Helper()
	got := runIn(t, t.TempDir(), nil, append([]string{"baseline"}, args...)...)
	if got.exit != 2 {
		t.Errorf("exit = %d, want 2\nstderr: %s", got.exit, got.stderr)
	}
	for _, w := range append([]string{"ai-setup"}, want...) {
		if !strings.Contains(got.stderr, w) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, w)
		}
	}
	if strings.Contains(got.stderr, "panic") {
		t.Errorf("stderr = %q, want no panic", got.stderr)
	}
	if _, err := os.Stat(filepath.Join(repo, defaultBaseline)); err == nil {
		t.Errorf("%s written, want no baseline", defaultBaseline)
	}
}

func TestBaselineWithoutUpdateFlagExits2(t *testing.T) {
	repo := t.TempDir()

	assertBaselineRejected(t, repo, []string{repo}, "--update", baselineUsageLine)
}

func TestBaselineUsageErrorsExit2(t *testing.T) {
	repo := t.TempDir()
	for name, args := range map[string][]string{
		"no arguments":     {},
		"no repo":          {"--update"},
		"unknown flag":     {"--update", repo, "--nope"},
		"extra argument":   {"--update", repo, "other"},
		"flag before repo": {"--nope", repo},
	} {
		t.Run(name, func(t *testing.T) {
			assertBaselineRejected(t, repo, args, baselineUsageLine)
		})
	}
}

func TestBaselineUpdateAfterRepo(t *testing.T) {
	repo := t.TempDir()
	path := filepath.Join(repo, defaultBaseline)

	got := runIn(t, t.TempDir(), nil, "baseline", repo, "--update")

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	if err := contracts.Validate(contracts.BaselineV1, []byte(readFile(t, path))); err != nil {
		t.Errorf("baseline.v1 validation: %v", err)
	}
}

func TestBaselineRepoMissingExits2(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-repo")

	assertBaselineRejected(t, missing, []string{"--update", missing}, "no-such-repo")
	if _, err := os.Stat(missing); err == nil {
		t.Errorf("%s created, want the missing repo left alone", missing)
	}
}

func TestBaselineInvalidConfigExits2(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "threshold": 11}`)

	assertBaselineRejected(t, repo, []string{"--update", repo}, "config", ".ai-setup.json")
}

func TestBaselineInvalidPacksDirExits2(t *testing.T) {
	repo := t.TempDir()
	dir := absPath(t, filepath.Join(badPacks, "invalid-manifest"))

	assertBaselineRejected(t, repo, []string{"--update", repo, "--packs-dir", dir}, "loading packs", "pack.json")
}

func TestBaselineReportMissingExits2(t *testing.T) {
	repo := t.TempDir()
	missing := filepath.Join(t.TempDir(), "r.json")

	assertBaselineRejected(t, repo, []string{"--update", repo, "--report", missing}, "r.json")
}

func TestBaselineReportInvalidExits2(t *testing.T) {
	repo := t.TempDir()
	invalid := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(invalid, []byte(`{"schemaVersion": 2}`), 0o644); err != nil {
		t.Fatal(err)
	}

	assertBaselineRejected(t, repo, []string{"--update", repo, "--report", invalid}, "r.json", "report.v1")
}

func TestBaselineUnderAFileExits2(t *testing.T) {
	repo := t.TempDir()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	assertBaselineRejected(t, repo, []string{"--update", repo, "--baseline", filepath.Join(file, "baseline.json")}, "writing baseline")
}

func TestBaselineOverADirectoryExits2(t *testing.T) {
	repo := t.TempDir()
	dir := t.TempDir()

	assertBaselineRejected(t, repo, []string{"--update", repo, "--baseline", dir}, "writing baseline")
}
