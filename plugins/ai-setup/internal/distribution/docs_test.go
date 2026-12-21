package distribution_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/version"
)

const (
	readme          = "../../README.md"
	rootMarketplace = "../../../../.claude-plugin/marketplace.json"
)

// readmeSays checks that the README contains each phrase, with runs of
// whitespace (line wraps) read as one space.
func readmeSays(t *testing.T, phrases ...string) {
	t.Helper()
	text := strings.Join(strings.Fields(readText(t, readme)), " ")
	for _, phrase := range phrases {
		if !strings.Contains(text, phrase) {
			t.Errorf("README.md does not say %q", phrase)
		}
	}
}

// The plugin is listed in the repository's own marketplace, so the README
// installs it from there: in one step on current Claude Code, or by adding
// the marketplace first and naming the plugin after it.
func TestReadmeInstallsFromTheMarketplace(t *testing.T) {
	var marketplace struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(readText(t, rootMarketplace)), &marketplace); err != nil {
		t.Fatalf("decoding marketplace.json: %v", err)
	}

	readmeSays(t,
		"/plugin install ai-setup --marketplace lileiva/ai-flow",
		"/plugin marketplace add lileiva/ai-flow",
		"/plugin install ai-setup@"+marketplace.Name,
	)
}

// The release workflow publishes the plugin changelog's section for the tag
// as the release notes, so the changelog has a section for the current
// version, and the notes are that section alone.
func TestReleaseNotesFromThePluginChangelog(t *testing.T) {
	notes := jobStep(t, readWorkflow(t, releaseWorkflowFile).Jobs["publish"], "notes")
	changelog := readText(t, "../../CHANGELOG.md")
	r := newJobRun(t)
	r.write(t, "CHANGELOG.md", changelog)

	got := r.step(t, notes)

	if got.exit != 0 {
		t.Fatalf("notes step exit = %d, want 0 (output %q)", got.exit, r.output(got))
	}
	written := readText(t, filepath.Join(r.temp, releaseNotes))
	heading := regexp.MustCompile(`(?m)^## \[` + regexp.QuoteMeta(version.Version) + `\] - \d{4}-\d{2}-\d{2}\n`).FindStringIndex(changelog)
	if heading == nil {
		t.Fatalf("CHANGELOG.md has no dated heading ## [%s] - YYYY-MM-DD", version.Version)
	}
	if !strings.HasPrefix(changelog[heading[1]:], written) || strings.Contains(written, "## [") {
		t.Errorf("release notes = %q, want the whole CHANGELOG.md section under ## [%s] and nothing else", written, version.Version)
	}
}

// qaVerificationDoc is ai-flow's single source for the qa-verify map schema,
// the deploy status contract and the deploy recipe.
const qaVerificationDoc = "plugins/ai-flow/skills/_shared/qa-verification.md"

// The same signatures ai-flow's single-source test looks for in its own
// files: three map schema keys in one block, the statusCommand exit
// contract, or both markers of the deploy recipe.
var (
	qaSchemaBlockKeys     = []string{"baseUrls", "allowedHosts", "denyPatterns", "statusCommand", "versionProbe", "requireChecks", "testDataPrefix", "timeoutMinutes"}
	statusExitContract    = regexp.MustCompile(`(?i)exit (code )?2[^.\n]*(pending|not found)`)
	qaDeployRecipeMarkers = []string{"merge-base --is-ancestor", "mergeCommit"}
)

// markdownBlocks splits text into blank-line paragraphs, keeping each fenced
// block whole.
func markdownBlocks(text string) []string {
	var blocks, current []string
	inFence := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
		}
		if !inFence && strings.TrimSpace(line) == "" {
			if len(current) > 0 {
				blocks = append(blocks, strings.Join(current, "\n"))
			}
			current = nil
			continue
		}
		current = append(current, line)
	}
	if len(current) > 0 {
		blocks = append(blocks, strings.Join(current, "\n"))
	}
	return blocks
}

// qaDuplicates names what of qa-verification.md the text restates.
func qaDuplicates(text string) []string {
	var problems []string
	for _, block := range markdownBlocks(text) {
		keys := 0
		for _, key := range qaSchemaBlockKeys {
			if regexp.MustCompile(`\b` + key + `\b`).MatchString(block) {
				keys++
			}
		}
		if keys >= 3 {
			problems = append(problems, fmt.Sprintf("names %d map schema keys in one block", keys))
			break
		}
	}
	if statusExitContract.MatchString(text) {
		problems = append(problems, "restates the statusCommand exit contract")
	}
	if strings.Contains(text, qaDeployRecipeMarkers[0]) && strings.Contains(text, qaDeployRecipeMarkers[1]) {
		problems = append(problems, "restates the deploy recipe")
	}
	return problems
}

func TestQADuplicatesFindsCopies(t *testing.T) {
	for name, tc := range map[string]struct {
		text string
		want []string
	}{
		"a reference":  {"See `" + qaVerificationDoc + "` for the map schema.\n", nil},
		"one key":      {"Name the deploy script in `statusCommand`.\n", nil},
		"schema block": {"```yaml\nbaseUrls: {}\nallowedHosts: []\nstatusCommand: x\n```\n", []string{"names 3 map schema keys in one block"}},
		"keys apart":   {"baseUrls\n\nallowedHosts\n\nstatusCommand\n", nil},
		"exit table":   {"| exit 2 | pending or not found |\n", []string{"restates the statusCommand exit contract"}},
		"recipe":       {"Use git merge-base --is-ancestor, then gh pr view --json mergeCommit.\n", []string{"restates the deploy recipe"}},
	} {
		if got := qaDuplicates(tc.text); !slices.Equal(got, tc.want) {
			t.Errorf("%s: qaDuplicates = %q, want %q", name, got, tc.want)
		}
	}
}

// ai-flow's single-source test covers only ai-flow's own files, so the same
// rule is kept here for every Markdown file of this plugin: the README points
// at the qa-verify contract and nothing restates it.
func TestDocsReferenceQAVerificationWithoutCopyingIt(t *testing.T) {
	readmeSays(t, qaVerificationDoc)

	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "dist" {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		for _, problem := range qaDuplicates(readText(t, path)) {
			t.Errorf("%s %s; point at %s instead", path, problem, qaVerificationDoc)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

type manifest struct {
	ID     string   `json:"id"`
	Layer  string   `json:"layer"`
	Branch string   `json:"branch"`
	Modes  []string `json:"modes"`
}

// officialManifests decodes every check or recipe manifest that pattern
// matches inside the plugin's packs.
func officialManifests(t *testing.T, pattern string) []manifest {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("../../packs", pattern))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no manifest matches %s (%v)", pattern, err)
	}
	manifests := make([]manifest, len(paths))
	for i, path := range paths {
		if err := json.Unmarshal([]byte(readText(t, path)), &manifests[i]); err != nil {
			t.Fatalf("decoding %s: %v", path, err)
		}
	}
	return manifests
}

// The README's layer table lists every official check in its layer's row,
// so a new check or a moved one cannot go undocumented.
func TestReadmeListsEveryCheckInItsLayer(t *testing.T) {
	rows := map[string]string{}
	for _, line := range strings.Split(readText(t, readme), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) == 4 {
			rows[strings.TrimSpace(cells[1])] = cells[2]
		}
	}

	checks := officialManifests(t, "*/checks/*/check.json")
	for _, c := range checks {
		if !strings.Contains(rows[c.Layer], "`"+c.ID+"`") {
			t.Errorf("README.md layer row %q does not list `%s`", c.Layer, c.ID)
		}
	}
	readmeSays(t, fmt.Sprintf("%d checks", len(checks)))
}

// The README tells what each skill does before the user runs it: which
// recipes exist, what setup checks before it touches git, and which branch
// each mode of a recipe gets.
func TestReadmeDocumentsTheSkills(t *testing.T) {
	readmeSays(t,
		"/ai-setup:audit",
		"/ai-setup:setup <recipe-id> [--enforce]",
		"gh auth status",
		"before it creates a branch",
		"at most three times",
		"exactly one pull request",
		"`<branch>-<mode>`",
	)
	for _, r := range officialManifests(t, "*/recipes/*/recipe.json") {
		readmeSays(t, "`"+r.ID+"`")
		if len(r.Modes) < 2 {
			continue
		}
		for _, mode := range r.Modes {
			readmeSays(t, "`"+r.Branch+"-"+mode+"`")
		}
	}
}

// The launcher's overrides change where the binary comes from and whether
// it is verified, so the README names each one and what it gives up.
func TestReadmeDocumentsTheLauncher(t *testing.T) {
	readmeSays(t,
		"release/checksums.json",
		"sha256sum", "shasum",
		"AI_SETUP_BIN", "skips the checksum verification",
		"AI_SETUP_DOWNLOAD_BASE",
		"AI_SETUP_CACHE_DIR",
		"immutable releases",
	)
	readmeSays(t, supportedTargets...)
}

// Between a version's merge and its published release the download fails, so
// the README names that message next to the other launcher stops.
func TestReadmeDocumentsTheDownloadFailure(t *testing.T) {
	readmeSays(t, "cannot download ai-setup <version> from <url>", "may not be published yet")
}

// titledFence matches the opening line of a README code block that tests
// read by its title, e.g. "```json title=.ai-setup.json".
var titledFence = regexp.MustCompile("^```[a-z]+ title=(\\S+)$")

// readmeBlocks returns the README's titled code blocks by title.
func readmeBlocks(t *testing.T) map[string]string {
	t.Helper()
	blocks := map[string]string{}
	title := ""
	var lines []string
	for _, line := range strings.Split(readText(t, readme), "\n") {
		switch m := titledFence.FindStringSubmatch(line); {
		case m != nil:
			title, lines = m[1], nil
		case title != "" && line == "```":
			blocks[title] = strings.Join(lines, "\n") + "\n"
			title = ""
		case title != "":
			lines = append(lines, line)
		}
	}
	return blocks
}

// auditWith runs the binary under test on repo with args after --offline
// and returns its JSON report.
func auditWith(t *testing.T, repo string, args ...string) map[string]any {
	t.Helper()
	bin, err := testBinary()
	if err != nil {
		t.Fatalf("building ai-setup: %v", err)
	}
	cmd := exec.Command(bin, append([]string{"audit", repo, "--offline", "--json", "-"}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("audit %q: %v\n%s", args, err, stderr.String())
	}
	var report map[string]any
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("decoding the report: %v", err)
	}
	return report
}

// The README's .ai-setup.json example shows every key of config.v1, and the
// binary accepts it without a warning, so every id it names exists.
func TestReadmeConfigExampleIsAccepted(t *testing.T) {
	example, ok := readmeBlocks(t)[".ai-setup.json"]
	if !ok {
		t.Fatal("README.md has no ```json title=.ai-setup.json block")
	}
	var schema struct {
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal([]byte(readText(t, "../../contracts/config.v1.schema.json")), &schema); err != nil {
		t.Fatal(err)
	}
	var keys map[string]any
	if err := json.Unmarshal([]byte(example), &keys); err != nil {
		t.Fatalf("decoding the example: %v", err)
	}
	for key := range schema.Properties {
		if _, ok := keys[key]; !ok {
			t.Errorf("the .ai-setup.json example has no %q", key)
		}
	}

	repo := t.TempDir()
	config := filepath.Join(t.TempDir(), ".ai-setup.json")
	if err := os.WriteFile(config, []byte(example), 0o644); err != nil {
		t.Fatal(err)
	}
	report := auditWith(t, repo, "--config", config)

	if warnings, _ := report["warnings"].([]any); len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

// The README's command reference is the binary's own usage line of every
// subcommand, so a new flag cannot go undocumented.
func TestReadmeShowsEveryUsageLine(t *testing.T) {
	bin, err := testBinary()
	if err != nil {
		t.Fatalf("building ai-setup: %v", err)
	}
	reference, ok := readmeBlocks(t)["commands"]
	if !ok {
		t.Fatal("README.md has no ```text title=commands block")
	}
	for _, subcommand := range []string{"audit", "report", "ratchet", "baseline", "list", "builtin", "yaml2json", "query"} {
		out, _ := exec.Command(bin, subcommand).CombinedOutput()
		_, after, found := strings.Cut(string(out), "usage: ")
		usage, _, _ := strings.Cut(after, "\n")
		if !found {
			t.Errorf("%s without arguments printed no usage: %q", subcommand, out)
		} else if !strings.Contains(reference, usage+"\n") {
			t.Errorf("README.md command reference lacks %q", usage)
		}
	}
	if !strings.Contains(reference, "ai-setup --version\n") {
		t.Errorf("README.md command reference lacks %q", "ai-setup --version")
	}
}

// The README's action section documents every input and output of
// action.yml and pins every action it shows to a commit SHA.
func TestReadmeDocumentsTheAction(t *testing.T) {
	a := readAction(t)
	text := readText(t, readme)
	for name := range a.Inputs {
		if !strings.Contains(text, "\n| `"+name+"` |") {
			t.Errorf("README.md has no table row for action input %q", name)
		}
	}
	for name := range a.Outputs {
		if !strings.Contains(text, "\n| `"+name+"` |") {
			t.Errorf("README.md has no table row for action output %q", name)
		}
	}
	readmeSays(t, "uses: lileiva/ai-flow/plugins/ai-setup@<commit sha of the ai-setup--v<version> tag>")
	for _, m := range usesRef.FindAllStringSubmatch(text, -1) {
		if !regexp.MustCompile(`^([0-9a-f]{40}|<commit sha\b)`).MatchString(m[2]) {
			t.Errorf("README.md uses %s@%s, want it pinned to a commit sha", m[1], m[2])
		}
	}
}

// checkStatus returns the status of check id in an audit report.
func checkStatus(t *testing.T, report map[string]any, id string) string {
	t.Helper()
	checks, _ := report["checks"].([]any)
	for _, c := range checks {
		if entry, _ := c.(map[string]any); entry["id"] == id {
			status, _ := entry["status"].(string)
			return status
		}
	}
	t.Fatalf("the report has no check %s", id)
	return ""
}

// The README's third-party pack is a working pack: written out as shown, the
// binary loads it with --packs-dir and its sh check judges a repository.
func TestReadmeExamplePackRuns(t *testing.T) {
	packs := t.TempDir()
	check := ""
	for title, content := range readmeBlocks(t) {
		name, ok := strings.CutPrefix(title, "my-packs/")
		if !ok {
			continue
		}
		path := filepath.Join(packs, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if filepath.Base(name) == "check.json" {
			var m manifest
			if err := json.Unmarshal([]byte(content), &m); err != nil {
				t.Fatalf("decoding %s: %v", title, err)
			}
			check = m.ID
		}
	}
	if check == "" {
		t.Fatal("README.md has no ```json title=my-packs/<pack>/checks/<check>/check.json block")
	}

	for packageJSON, want := range map[string]string{
		`{"engines": {"node": ">=20"}}`: "pass",
		`{"name": "app"}`:               "fail",
	} {
		repo := t.TempDir()
		if err := os.WriteFile(filepath.Join(repo, "package.json"), []byte(packageJSON), 0o644); err != nil {
			t.Fatal(err)
		}
		report := auditWith(t, repo, "--packs-dir", packs, "--check", check)
		if got := checkStatus(t, report, check); got != want {
			t.Errorf("%s on package.json %s = %s, want %s", check, packageJSON, got, want)
		}
	}
}

var (
	markdownLink = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	emailAddress = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
)

// The plugin's docs are published as they are: every relative link resolves
// inside the plugin, and no line carries a machine's absolute path or an
// email address.
func TestPluginDocsLinksResolveAndStayPublic(t *testing.T) {
	for _, doc := range []string{readme, "../../CHANGELOG.md"} {
		for i, line := range strings.Split(readText(t, doc), "\n") {
			if absolutePath.MatchString(line) {
				t.Errorf("%s:%d has an absolute path: %s", filepath.Base(doc), i+1, line)
			}
			if email := emailAddress.FindString(line); email != "" {
				t.Errorf("%s:%d has an email address %q", filepath.Base(doc), i+1, email)
			}
			for _, m := range markdownLink.FindAllStringSubmatch(line, -1) {
				target, _, _ := strings.Cut(m[1], "#")
				if strings.HasPrefix(target, "https://") || target == "" {
					continue
				}
				path := filepath.Join(filepath.Dir(doc), filepath.FromSlash(target))
				if rel, _ := filepath.Rel("../..", path); rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					t.Errorf("%s:%d links outside the plugin: %s", filepath.Base(doc), i+1, target)
				} else if _, err := os.Stat(path); err != nil {
					t.Errorf("%s:%d link %s does not resolve: %v", filepath.Base(doc), i+1, target, err)
				}
			}
		}
	}
}

// Official checks read the repository through a file system that refuses
// secret files; third-party checks are ordinary processes. The README says
// both, so nobody mistakes the denylist for a sandbox.
func TestReadmeExplainsWhatChecksCanRead(t *testing.T) {
	readmeSays(t,
		"`.env`", "`.env.example`", "`*.pem`", "`*.key`", "`id_rsa*`", "`.npmrc`", "`.netrc`", "`.git/`",
		"symbolic links",
		"not a sandbox",
		"run with your user's permissions",
	)
}

// Contributors find the single test entrypoint and the release steps.
func TestReadmeDocumentsDevelopmentAndReleases(t *testing.T) {
	readmeSays(t,
		"sh tests/run.sh",
		"--with-ai-flow",
		"sh scripts/release-build.sh build",
		"sh scripts/release-build.sh verify",
		"`ai-setup--v<version>`",
		"--latest=false",
	)
}

// The README documents the environmentInputs option: its default, how case
// variants of one input are matched, which name the reviewers check takes from
// an external call, that a configured list replaces it, and the .ai-setup.json
// example sets it for a reusable workflow that takes the environment as a
// "cluster" input.
func TestReadmeDocumentsEnvironmentInputs(t *testing.T) {
	readmeSays(t,
		"`environmentInputs`",
		"default `[\"environment\", \"env\", \"stage\"]`",
		"replaces the default rather than adding to it",
		"the exact spelling wins, then the others in sorted order",
		"`prod-environment-reviewers` also asks GitHub about the environment that a call to an external reusable workflow passes by name",
		"whose file name, `name` or a job `environment:` says QA, such as `deploy-staging.yml` or a job with `environment: staging`, stays QA; list it in `prodDeployWorkflows` to make it production",
	)
	var example struct {
		Options map[string]map[string]any `json:"options"`
	}
	if err := json.Unmarshal([]byte(readmeBlocks(t)[".ai-setup.json"]), &example); err != nil {
		t.Fatalf("decoding the example: %v", err)
	}
	inputs, _ := example.Options["github-actions"]["environmentInputs"].([]any)
	if !slices.Contains(inputs, any("cluster")) {
		t.Errorf("the .ai-setup.json example sets github-actions environmentInputs to %v, want it to list \"cluster\"", inputs)
	}
}
