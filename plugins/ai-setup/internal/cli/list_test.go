package cli_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type listing struct {
	Packs []struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Source  string `json:"source"`
		Checks  []struct {
			ID            string   `json:"id"`
			Layer         string   `json:"layer"`
			Requires      []string `json:"requires"`
			Offline       bool     `json:"offline"`
			Enabled       bool     `json:"enabled"`
			Justification string   `json:"justification"`
		} `json:"checks"`
	} `json:"packs"`
}

// listJSON runs `list <repo> --json` and returns the decoded listing.
func listJSON(t *testing.T, repo string, args ...string) listing {
	t.Helper()
	got := runIn(t, t.TempDir(), nil, append([]string{"list", repo, "--json"}, args...)...)
	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	var l listing
	if err := json.Unmarshal([]byte(got.stdout), &l); err != nil {
		t.Fatalf("stdout = %q, want a JSON listing: %v", got.stdout, err)
	}
	return l
}

func packNames(l listing) []string {
	names := []string{}
	for _, p := range l.Packs {
		names = append(names, p.Name)
	}
	return names
}

const (
	ciWorkflowFile = ".github/workflows/ci.yml"
	ciWorkflowYAML = "on: pull_request\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: npm test\n"
	tsPackageJSON  = `{"name":"app","devDependencies":{"typescript":"^5"}}`
)

func TestListTSRepoExcludesNx(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ciWorkflowFile, ciWorkflowYAML)
	writeRepoFile(t, repo, "package.json", tsPackageJSON)
	writeRepoFile(t, repo, "tsconfig.json", "{}")

	got := packNames(listJSON(t, repo))

	want := []string{"core", "github-actions", "typescript-node"}
	if !slices.Equal(got, want) {
		t.Errorf("packs = %v, want %v (no nx-monorepo without nx.json)", got, want)
	}
}

func TestListMarkersTable(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"no marker", map[string]string{"README.md": "# App\n"}, []string{"core"}},
		{"workflows", map[string]string{ciWorkflowFile: ciWorkflowYAML}, []string{"core", "github-actions"}},
		{"typescript", map[string]string{"package.json": tsPackageJSON, "tsconfig.json": "{}"}, []string{"core", "typescript-node"}},
		{"nx", map[string]string{"nx.json": "{}"}, []string{"core", "nx-monorepo"}},
		{"every marker", map[string]string{
			ciWorkflowFile:  ciWorkflowYAML,
			"package.json":  tsPackageJSON,
			"tsconfig.json": "{}",
			"nx.json":       "{}",
		}, []string{"core", "github-actions", "nx-monorepo", "typescript-node"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			for name, content := range tc.files {
				writeRepoFile(t, repo, name, content)
			}

			got := packNames(listJSON(t, repo))

			if !slices.Equal(got, tc.want) {
				t.Errorf("packs = %v, want %v", got, tc.want)
			}
		})
	}
}

type listedCheck struct {
	Layer         string
	Requires      []string
	Offline       bool
	Enabled       bool
	Justification string
}

func checkOf(t *testing.T, l listing, id string) listedCheck {
	t.Helper()
	for _, p := range l.Packs {
		for _, c := range p.Checks {
			if c.ID == id {
				return listedCheck{c.Layer, c.Requires, c.Offline, c.Enabled, c.Justification}
			}
		}
	}
	t.Fatalf("listing %+v, want an entry for %s", l, id)
	return listedCheck{}
}

const disableSecretScanning = `{"schemaVersion":1,"disable":[{"check":"github-actions/secret-scanning-in-ci","justification":"scanned outside CI"}]}`

func TestListCheckFields(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ciWorkflowFile, ciWorkflowYAML)
	writeRepoFile(t, repo, ".ai-setup.json", disableSecretScanning)

	l := listJSON(t, repo)

	for id, want := range map[string]listedCheck{
		"core/agent-instructions-present":           {Layer: "agent-context", Requires: []string{}, Offline: true, Enabled: true},
		"github-actions/prod-environment-reviewers": {Layer: "prod-protection", Requires: []string{"gh", "network"}, Offline: false, Enabled: true},
		"github-actions/secret-scanning-in-ci":      {Layer: "secrets", Requires: []string{}, Offline: true, Enabled: false, Justification: "scanned outside CI"},
	} {
		got := checkOf(t, l, id)
		if got.Layer != want.Layer || !slices.Equal(got.Requires, want.Requires) || got.Requires == nil ||
			got.Offline != want.Offline || got.Enabled != want.Enabled || got.Justification != want.Justification {
			t.Errorf("%s = %+v, want %+v", id, got, want)
		}
	}
}

func TestListPacksDirSortedByName(t *testing.T) {
	l := listJSON(t, t.TempDir(), "--packs-dir", absPath(t, "testdata/packs"))

	if got, want := packNames(l), []string{"broken", "core"}; !slices.Equal(got, want) {
		t.Fatalf("packs = %v, want %v (sorted by name)", got, want)
	}
	if got := l.Packs[0].Source; got != "packs-dir" {
		t.Errorf("broken source = %q, want %q", got, "packs-dir")
	}
	if got := l.Packs[1].Source; got != "embedded" {
		t.Errorf("core source = %q, want %q", got, "embedded")
	}
}

func TestListChecksSortedByID(t *testing.T) {
	packsRoot := t.TempDir()
	writeRepoFile(t, packsRoot, "unsorted/pack.json",
		`{"schemaVersion":1,"name":"unsorted","version":"0.1.0","description":"d","detect":{"always":true},"checks":["zeta","alpha"],"recipes":[]}`)
	for _, name := range []string{"zeta", "alpha"} {
		writeRepoFile(t, packsRoot, "unsorted/checks/"+name+"/check.json",
			`{"schemaVersion":1,"id":"unsorted/`+name+`","title":"t","description":"d","layer":"ci","run":["sh","check.sh"]}`)
	}

	l := listJSON(t, t.TempDir(), "--packs-dir", packsRoot)

	var got []string
	for _, c := range l.Packs[1].Checks {
		got = append(got, c.ID)
	}
	if want := []string{"unsorted/alpha", "unsorted/zeta"}; !slices.Equal(got, want) {
		t.Errorf("checks = %v, want %v (sorted by id)", got, want)
	}
}

const coreOnlyListing = `{
  "packs": [
    {
      "name": "core",
      "version": "0.1.0",
      "source": "embedded",
      "checks": [
        {
          "id": "core/agent-instructions-present",
          "layer": "agent-context",
          "requires": [],
          "offline": true,
          "enabled": true
        },
        {
          "id": "core/qa-verify-map-present",
          "layer": "post-deploy-verify",
          "requires": [],
          "offline": true,
          "enabled": true
        }
      ]
    }
  ]
}
`

func TestListJSON(t *testing.T) {
	repo := t.TempDir()

	first := runIn(t, t.TempDir(), nil, "list", repo, "--json")
	second := runIn(t, t.TempDir(), nil, "list", repo, "--json")

	if first.exit != 0 || first.stdout != coreOnlyListing {
		t.Errorf("exit = %d, stdout = %s, want 0 and\n%s", first.exit, first.stdout, coreOnlyListing)
	}
	if second.stdout != first.stdout {
		t.Errorf("second run = %q, want the same bytes as the first %q", second.stdout, first.stdout)
	}
}

const coreOnlyText = "core 0.1.0 (embedded)\n" +
	"  core/agent-instructions-present  agent-context       offline  enabled\n" +
	"  core/qa-verify-map-present       post-deploy-verify  offline  enabled\n"

func TestListTextByDefault(t *testing.T) {
	got := runIn(t, t.TempDir(), nil, "list", t.TempDir())

	if got.exit != 0 || got.stdout != coreOnlyText {
		t.Errorf("exit = %d, stdout =\n%s\nwant 0 and\n%s", got.exit, got.stdout, coreOnlyText)
	}
}

func TestListTextShowsRequirementsAndDisabled(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ciWorkflowFile, ciWorkflowYAML)
	writeRepoFile(t, repo, ".ai-setup.json", disableSecretScanning)

	got := runIn(t, t.TempDir(), nil, "list", repo)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	for id, want := range map[string]string{
		"github-actions/prod-environment-reviewers": "prod-protection extended (requires gh, network) enabled",
		"github-actions/secret-scanning-in-ci":      "secrets offline disabled: scanned outside CI",
	} {
		line := lineWith(got.stdout, id)
		if words := strings.Join(strings.Fields(line), " "); words != id+" "+want {
			t.Errorf("line for %s = %q, want the words %q", id, line, id+" "+want)
		}
	}
	if !strings.Contains(got.stdout, "github-actions 0.1.0 (embedded)\n") {
		t.Errorf("stdout =\n%s\nwant a github-actions pack header", got.stdout)
	}
}

func lineWith(text, substr string) string {
	for line := range strings.Lines(text) {
		if strings.Contains(line, substr) {
			return strings.TrimSuffix(line, "\n")
		}
	}
	return ""
}

const listUsageLine = "usage: ai-setup list <repo>"

func assertListRejected(t *testing.T, got result, want ...string) {
	t.Helper()
	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want nothing", got.stdout)
	}
	for _, w := range append(want, "ai-setup") {
		if !strings.Contains(got.stderr, w) {
			t.Errorf("stderr = %q, want it to contain %q", got.stderr, w)
		}
	}
	if strings.Contains(got.stderr, "panic") {
		t.Errorf("stderr = %q, want no panic", got.stderr)
	}
}

func TestListRepoMissingExits2(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")

	assertListRejected(t, runIn(t, t.TempDir(), nil, "list", missing), missing)
}

func TestListRepoNotADirectoryExits2(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	writeRepoFile(t, filepath.Dir(file), "file", "x")

	assertListRejected(t, runIn(t, t.TempDir(), nil, "list", file), file+": not a directory")
}

func TestListWithoutRepoExits2WithUsage(t *testing.T) {
	assertListRejected(t, runIn(t, t.TempDir(), nil, "list"), listUsageLine)
}

func TestListUnknownFlagExits2(t *testing.T) {
	assertListRejected(t, runIn(t, t.TempDir(), nil, "list", t.TempDir(), "--bogus"), "bogus", listUsageLine)
}

func TestListExtraArgumentExits2(t *testing.T) {
	assertListRejected(t, runIn(t, t.TempDir(), nil, "list", t.TempDir(), "other"), `"other"`, listUsageLine)
}

func TestListInvalidConfigExits2(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, ".ai-setup.json", `{"schemaVersion":1,"weights":{"layers":{"ci":-1}}}`)

	assertListRejected(t, runIn(t, t.TempDir(), nil, "list", repo), ".ai-setup.json", "/weights/layers/ci")
}

func TestListInvalidPacksDirExits2(t *testing.T) {
	dir := absPath(t, badPacks+"/invalid-manifest")

	assertListRejected(t, runIn(t, t.TempDir(), nil, "list", t.TempDir(), "--packs-dir", dir), "loading packs", "pack.json")
}
