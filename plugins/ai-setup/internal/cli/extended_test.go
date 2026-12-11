package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
)

const (
	reviewersCheck   = "github-actions/prod-environment-reviewers"
	reviewersFixture = "../../packs/github-actions/checks/prod-environment-reviewers/fixtures/pass/reviewers-configured"
	ghStubDir        = "../conformance/testdata/bin"
)

// scoreReport is the part of report.v1 that tells the offline score from
// the extended one.
type scoreReport struct {
	Mode   string `json:"mode"`
	Layers []struct {
		ID       string          `json:"id"`
		Offline  json.RawMessage `json:"offline"`
		Extended json.RawMessage `json:"extended"`
	} `json:"layers"`
	Checks []struct {
		ID      string `json:"id"`
		Offline bool   `json:"offline"`
		Status  string `json:"status"`
		Summary string `json:"summary"`
	} `json:"checks"`
	Score struct {
		Offline  json.RawMessage `json:"offline"`
		Extended json.RawMessage `json:"extended"`
	} `json:"score"`
}

// pathWith puts dir first on the PATH of the audited ai-setup process, so
// its requirement lookups and the checks it runs find the stubs there.
func pathWith(t *testing.T, dir string) []string {
	t.Helper()
	return []string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH")}
}

// auditWithEnv runs audit on repo with env and args and returns the raw
// report.
func auditWithEnv(t *testing.T, repo string, env []string, args ...string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.json")
	got := runIn(t, t.TempDir(), env, append([]string{"audit", repo, "--json", out}, args...)...)
	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("reading report: %v", err)
	}
	return b
}

func decodeScores(t *testing.T, b []byte) scoreReport {
	t.Helper()
	var r scoreReport
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatalf("report = %q, want JSON: %v", b, err)
	}
	return r
}

// layerScores returns the offline and extended scores of layer id.
func layerScores(t *testing.T, r scoreReport, id string) (offline, extended string) {
	t.Helper()
	for _, l := range r.Layers {
		if l.ID == id {
			return compact(t, l.Offline), compact(t, l.Extended)
		}
	}
	t.Fatalf("layers = %+v, want an entry for %s", r.Layers, id)
	return "", ""
}

func compact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		t.Fatalf("compacting %s: %v", raw, err)
	}
	return b.String()
}

func TestAuditExtendedIncludesReviewers(t *testing.T) {
	b := auditWithEnv(t, copyFixture(t, reviewersFixture), pathWith(t, absPath(t, ghStubDir)))

	r := decodeScores(t, b)
	if r.Mode != "extended" {
		t.Errorf("mode = %q, want extended", r.Mode)
	}
	if string(r.Score.Extended) == "null" {
		t.Fatalf("score.extended = null, want object\n%s", b)
	}
	offline, extended := layerScores(t, r, "prod-protection")
	if want := `{"score":0.67,"covered":true}`; extended != want {
		t.Errorf("prod-protection extended = %s, want %s: the passing reviewers check counts", extended, want)
	}
	if want := `{"score":0.50,"covered":true}`; offline != want {
		t.Errorf("prod-protection offline = %s, want %s: the reviewers check needs gh", offline, want)
	}
	if err := contracts.Validate(contracts.ReportV1, b); err != nil {
		t.Errorf("report.v1 validation: %v", err)
	}
}

func TestOfflinePartIdenticalAcrossModes(t *testing.T) {
	env := pathWith(t, absPath(t, ghStubDir))
	extended := decodeScores(t, auditWithEnv(t, copyFixture(t, reviewersFixture), env))
	offline := decodeScores(t, auditWithEnv(t, copyFixture(t, reviewersFixture), env, "--offline"))

	if got, want := compact(t, extended.Score.Offline), compact(t, offline.Score.Offline); got != want {
		t.Errorf("score.offline extended = %s, want %s as with --offline", got, want)
	}
	for _, l := range offline.Layers {
		got, _ := layerScores(t, extended, l.ID)
		if want := compact(t, l.Offline); got != want {
			t.Errorf("layer %s offline extended = %s, want %s as with --offline", l.ID, got, want)
		}
	}
}

// recordingStubs writes gh and curl stand-ins into a new directory; each
// appends its name and arguments to the returned log and fails.
func recordingStubs(t *testing.T) (dir, log string) {
	t.Helper()
	dir = t.TempDir()
	log = filepath.Join(t.TempDir(), "calls.log")
	for _, name := range []string{"gh", "curl"} {
		script := "#!/bin/sh\nprintf '%s %s\\n' " + name + " \"$*\" >> '" + log + "'\nexit 1\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir, log
}

func TestAuditOfflineNeverCallsGhOrCurl(t *testing.T) {
	stubs, log := recordingStubs(t)

	b := auditWithEnv(t, copyFixture(t, reviewersFixture), pathWith(t, stubs), "--offline")

	if calls, err := os.ReadFile(log); !os.IsNotExist(err) {
		t.Errorf("calls = %q (err %v), want no gh or curl call", calls, err)
	}
	r := decodeScores(t, b)
	if string(r.Score.Extended) != "null" {
		t.Errorf("score.extended = %s, want null with --offline", r.Score.Extended)
	}
	for _, l := range r.Layers {
		if string(l.Extended) != "null" {
			t.Errorf("layer %s extended = %s, want null with --offline", l.ID, l.Extended)
		}
	}
	for _, c := range r.Checks {
		if c.ID == reviewersCheck && (c.Status != "unavailable" || c.Summary != "missing requirement: gh") {
			t.Errorf("%s = %s %q, want unavailable for a missing gh", c.ID, c.Status, c.Summary)
		}
	}
}

func TestOfflineFieldPerCheck(t *testing.T) {
	r := decodeScores(t, auditWithEnv(t, copyFixture(t, reviewersFixture), pathWith(t, absPath(t, ghStubDir))))

	offline := map[string]bool{}
	for _, c := range r.Checks {
		offline[c.ID] = c.Offline
	}
	for id, want := range map[string]bool{
		reviewersCheck: false,
		"github-actions/prod-deploy-uses-environment": true,
		"core/agent-instructions-present":             true,
	} {
		if got, ok := offline[id]; !ok || got != want {
			t.Errorf("%s offline = %v (reported %v), want %v", id, got, ok, want)
		}
	}
}
