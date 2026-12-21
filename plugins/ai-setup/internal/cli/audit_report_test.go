package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
)

// auditRaw runs audit on repo with --json into a temporary file and returns
// the report bytes.
func auditRaw(t *testing.T, repo string, args ...string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.json")
	got := runIn(t, t.TempDir(), nil, append([]string{"audit", repo, "--offline", "--json", out}, args...)...)
	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("reading report: %v", err)
	}
	return b
}

func TestAuditReportHasScore(t *testing.T) {
	var report struct {
		Score *struct {
			Offline *struct {
				Total json.RawMessage `json:"total"`
			} `json:"offline"`
		} `json:"score"`
	}
	b := auditRaw(t, copyFixture(t, failFixtureRepo))
	if err := json.Unmarshal(b, &report); err != nil {
		t.Fatalf("report = %q, want JSON: %v", b, err)
	}

	if report.Score == nil || report.Score.Offline == nil || report.Score.Offline.Total == nil {
		t.Fatalf("score missing from report:\n%s", b)
	}
}

// fullReport is the part of report.v1 the report tests look at.
type fullReport struct {
	Mode  string `json:"mode"`
	Packs []struct {
		Name     string `json:"name"`
		Version  string `json:"version"`
		Detected bool   `json:"detected"`
		Source   string `json:"source"`
	} `json:"packs"`
	Layers []fullLayer `json:"layers"`
	Checks []struct {
		ID      string `json:"id"`
		Pack    string `json:"pack"`
		Layer   string `json:"layer"`
		Weight  int    `json:"weight"`
		Offline bool   `json:"offline"`
		Status  string `json:"status"`
		Summary string `json:"summary"`
	} `json:"checks"`
}

type fullLayer struct {
	ID      string `json:"id"`
	Weight  int    `json:"weight"`
	Offline struct {
		Score   json.RawMessage `json:"score"`
		Covered bool            `json:"covered"`
	} `json:"offline"`
	Checks []string `json:"checks"`
}

func decodeFull(t *testing.T, b []byte) fullReport {
	t.Helper()
	var r fullReport
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatalf("report = %q, want JSON: %v", b, err)
	}
	return r
}

// layerOf returns the layer id of report, failing the test when the report
// has no such layer.
func layerOf(t *testing.T, report fullReport, id string) fullLayer {
	t.Helper()
	for _, l := range report.Layers {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("layers = %+v, want an entry for %s", report.Layers, id)
	return fullLayer{}
}

func TestAuditReportValidatesReportV1(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "disable": [{"check": "`+secretScanningCheck+`", "justification": "scanned outside CI"}]}`)

	b := auditRaw(t, repo, "--packs-dir", absPath(t, "testdata/requires-packs"))

	if err := contracts.Validate(contracts.ReportV1, b); err != nil {
		t.Errorf("report.v1 validation: %v\n%s", err, b)
	}
}

func TestAuditModeFollowsOfflineFlag(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--offline"}, "offline"},
		{nil, "extended"},
	} {
		out := filepath.Join(t.TempDir(), "r.json")
		got := runIn(t, t.TempDir(), nil, append([]string{"audit", t.TempDir(), "--json", out}, tc.args...)...)
		if got.exit != 0 {
			t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if mode := decodeFull(t, b).Mode; mode != tc.want {
			t.Errorf("audit %v: mode = %q, want %q", tc.args, mode, tc.want)
		}
	}
}

func TestAuditUnavailableListedWithRequirement(t *testing.T) {
	report := decodeFull(t, auditRaw(t, t.TempDir(), "--packs-dir", absPath(t, "testdata/requires-packs")))

	for _, c := range report.Checks {
		if c.ID == "needs/missing-tool" && (c.Status != "unavailable" || c.Summary != "missing requirement: ai-setup-definitely-missing") {
			t.Errorf("needs/missing-tool = %s %q, want unavailable naming the requirement", c.Status, c.Summary)
		}
	}
	ci := layerOf(t, report, "ci")
	if want := []string{"needs/missing-tool", "needs/online"}; !slices.Equal(ci.Checks, want) {
		t.Errorf("ci checks = %v, want %v", ci.Checks, want)
	}
	if ci.Offline.Covered || string(ci.Offline.Score) != "null" {
		t.Errorf("ci offline = %s covered %v, want null and uncovered: unavailable checks do not score", ci.Offline.Score, ci.Offline.Covered)
	}
}

func TestReportNoAbsolutePathsOrHostname(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)
	real, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}

	b := string(auditRaw(t, repo, "--packs-dir", absPath(t, "testdata/packs")))

	for _, leak := range []string{repo, real, host} {
		if strings.Contains(b, leak) {
			t.Errorf("report contains %q, want no absolute path or hostname:\n%s", leak, b)
		}
	}
}

func TestReportChecksSortedByID(t *testing.T) {
	report := decodeFull(t, auditRaw(t, t.TempDir(), "--packs-dir", absPath(t, "testdata/packs")))

	var ids []string
	for _, c := range report.Checks {
		ids = append(ids, c.ID)
	}
	if !slices.Contains(ids, "broken/garbage") || !slices.IsSorted(ids) {
		t.Errorf("check ids = %v, want them sorted, broken/* included", ids)
	}
}

func TestReportLayersCanonicalOrder(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "weights": {"layers": {"agent-context": 3}}}`)

	report := decodeFull(t, auditRaw(t, repo))

	var ids []string
	for _, l := range report.Layers {
		ids = append(ids, l.ID)
	}
	want := []string{"ci", "coverage", "escapes", "secrets", "qa-deploy", "prod-protection", "post-deploy-verify", "agent-context"}
	if !slices.Equal(ids, want) {
		t.Fatalf("layer ids = %v, want %v", ids, want)
	}
	agent := report.Layers[7]
	if agent.Weight != 3 || !agent.Offline.Covered || string(agent.Offline.Score) != "0.00" {
		t.Errorf("agent-context = weight %d, score %s, covered %v; want weight 3, score 0.00, covered", agent.Weight, agent.Offline.Score, agent.Offline.Covered)
	}
	if !slices.Equal(agent.Checks, []string{"core/agent-instructions-present"}) {
		t.Errorf("agent-context checks = %v, want [core/agent-instructions-present]", agent.Checks)
	}
}

func TestReportPacksWithSource(t *testing.T) {
	report := decodeFull(t, auditRaw(t, t.TempDir(), "--packs-dir", absPath(t, examplePacks)))

	type pack struct {
		version, source string
		detected        bool
	}
	got := map[string]pack{}
	var names []string
	for _, p := range report.Packs {
		got[p.Name] = pack{p.Version, p.Source, p.Detected}
		names = append(names, p.Name)
	}
	for name, want := range map[string]pack{
		"core":           {"0.1.0", "embedded", true},
		"github-actions": {"0.1.1", "embedded", false},
		"example-sh":     {"0.1.0", "packs-dir", true},
	} {
		if got[name] != want {
			t.Errorf("pack %s = %+v, want %+v", name, got[name], want)
		}
	}
	if !slices.IsSorted(names) {
		t.Errorf("pack names = %v, want them sorted", names)
	}
}

func TestReportCheckEntriesCarryPackLayerWeightOffline(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion": 1, "weights": {"checks": {"needs/missing-tool": 4}}}`)

	report := decodeFull(t, auditRaw(t, repo, "--packs-dir", absPath(t, "testdata/requires-packs")))

	type entry struct {
		pack, layer string
		weight      int
		offline     bool
	}
	got := map[string]entry{}
	for _, c := range report.Checks {
		got[c.ID] = entry{c.Pack, c.Layer, c.Weight, c.Offline}
	}
	for id, want := range map[string]entry{
		"needs/missing-tool":              {"needs", "ci", 4, true},
		"needs/online":                    {"needs", "ci", 1, false},
		"core/agent-instructions-present": {"core", "agent-context", 1, true},
	} {
		if got[id] != want {
			t.Errorf("%s = %+v, want %+v", id, got[id], want)
		}
	}
}
