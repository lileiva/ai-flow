// Package conformance discovers the fixture cases that every pack check must
// satisfy and verifies audit reports and pack trees against them.
package conformance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
)

// Case is one fixture repository and the status its check must report on it.
type Case struct {
	Pack    string
	CheckID string
	Status  string
	Name    string
	Dir     string
	Expect  Expect
}

// Expect holds the optional `<case>.expect.json` assertions of a case.
type Expect struct {
	EvidencePaths []string         `json:"evidencePaths"`
	Metrics       map[string]int64 `json:"metrics"`
}

var statuses = []string{"pass", "warn", "fail", "skip"}

// caseDepth is the number of segments in `<pack>/checks/<check>/fixtures/<status>/<case>`.
const caseDepth = 6

// Cases lists the fixture cases under packsRoot in lexical path order.
func Cases(packsRoot string) ([]Case, error) {
	fsys := os.DirFS(packsRoot)
	var cases []Case
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		parts := strings.Split(p, "/")
		if !d.IsDir() || len(parts) < caseDepth {
			return nil
		}
		if !isCasePath(parts) {
			return fs.SkipDir
		}
		expect, err := readExpect(fsys, p+".expect.json")
		if err != nil {
			return err
		}
		cases = append(cases, Case{
			Pack:    parts[0],
			CheckID: parts[0] + "/" + parts[2],
			Status:  parts[4],
			Name:    parts[5],
			Dir:     filepath.Join(packsRoot, filepath.FromSlash(p)),
			Expect:  expect,
		})
		return fs.SkipDir
	})
	if err != nil {
		return nil, fmt.Errorf("conformance cases in %s: %w", packsRoot, err)
	}
	return cases, nil
}

func isCasePath(parts []string) bool {
	return parts[1] == "checks" && parts[3] == "fixtures" && slices.Contains(statuses, parts[4])
}

func readExpect(fsys fs.FS, name string) (Expect, error) {
	var expect Expect
	data, err := fs.ReadFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return expect, nil
	}
	if err != nil {
		return expect, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&expect); err != nil {
		return expect, fmt.Errorf("%s: %w", name, err)
	}
	return expect, nil
}

type auditReport struct {
	Checks []reportedCheck `json:"checks"`
}

type reportedCheck struct {
	ID       string             `json:"id"`
	Status   string             `json:"status"`
	Evidence []reportedEvidence `json:"evidence"`
	Metrics  map[string]struct {
		Value int64 `json:"value"`
	} `json:"metrics"`
}

type reportedEvidence struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// Verify compares the report that `audit` printed for case c with what the
// case expects and returns one message per mismatch, each citing the check
// and the case. tmp is the directory the case was copied to: no evidence may
// mention it.
func Verify(c Case, report []byte, tmp string) []string {
	cite := func(format string, args ...any) string {
		return fmt.Sprintf("%s %s/%s: ", c.CheckID, c.Status, c.Name) + fmt.Sprintf(format, args...)
	}
	var parsed auditReport
	if err := json.Unmarshal(report, &parsed); err != nil {
		return []string{cite("audit output is not a report: %v", err)}
	}
	i := slices.IndexFunc(parsed.Checks, func(rc reportedCheck) bool { return rc.ID == c.CheckID })
	if i < 0 {
		return []string{cite("the report has no entry for the check")}
	}
	got := parsed.Checks[i]

	var msgs []string
	if got.Status != c.Status {
		msgs = append(msgs, cite("status %q, want %q", got.Status, c.Status))
	}
	for _, want := range c.Expect.EvidencePaths {
		if !slices.ContainsFunc(got.Evidence, func(e reportedEvidence) bool { return e.Path == want }) {
			msgs = append(msgs, cite("no evidence with path %q", want))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.Expect.Metrics)) {
		want := c.Expect.Metrics[name]
		metric, ok := got.Metrics[name]
		switch {
		case !ok:
			msgs = append(msgs, cite("metric %s is absent, want %d", name, want))
		case metric.Value != want:
			msgs = append(msgs, cite("metric %s = %d, want %d", name, metric.Value, want))
		}
	}
	for _, e := range got.Evidence {
		if strings.Contains(e.Path, tmp) || strings.Contains(e.Message, tmp) {
			msgs = append(msgs, cite("evidence %+v mentions the fixture copy %s, want repo-relative", e, tmp))
		}
	}
	return msgs
}

// requiredStatuses lists the fixture statuses every check must have.
var requiredStatuses = []string{"pass", "fail"}

// requiredStatusesExceptions overrides requiredStatuses for single checks.
// escape-hatch-count scores K/(K+count), which never reaches 0, so it can
// never fail; a warn fixture stands in for the fail one. It is the only
// exception.
var requiredStatusesExceptions = map[string][]string{
	"typescript-node/escape-hatch-count": {"pass", "warn"},
}

// MissingFixtures returns one message per check in checkIDs and required
// fixture status that cases does not cover.
func MissingFixtures(cases []Case, checkIDs []string) []string {
	var msgs []string
	for _, id := range checkIDs {
		required, ok := requiredStatusesExceptions[id]
		if !ok {
			required = requiredStatuses
		}
		for _, status := range required {
			covered := slices.ContainsFunc(cases, func(c Case) bool { return c.CheckID == id && c.Status == status })
			if !covered {
				msgs = append(msgs, fmt.Sprintf("%s: no %s fixture", id, status))
			}
		}
	}
	return msgs
}

// ValidateTree checks every pack directory under packsRoot: pack.json, each
// checks/<name>/check.json and each recipes/<name>/recipe.json must validate
// against their schemas, a check or recipe id must be `<pack dir>/<dir>` (the
// id Cases derives from the layout), and the pack's `checks` and `recipes`
// must list exactly its directories. A recipe must ship its RECIPE.md and
// template sources, expect a status in each of its modes and only for checks
// it fixes, and give a template only one of its modes. Across the tree, the
// recipe a check names and the checks a recipe fixes must exist. It returns
// one message per problem, each naming the offending path.
func ValidateTree(packsRoot string) []string {
	entries, err := os.ReadDir(packsRoot)
	if err != nil {
		return []string{err.Error()}
	}
	t := tree{checks: map[string]bool{}, recipes: map[string]bool{}}
	for _, e := range entries {
		if e.IsDir() {
			t.validatePack(packsRoot, e.Name())
		}
	}
	return append(t.msgs, t.danglingReferences()...)
}

// tree collects the problems of a packs root and the ids its manifests
// reference, which can only be resolved once every pack has been read.
type tree struct {
	msgs            []string
	checks, recipes map[string]bool
	recipeRefs      []reference
	checkRefs       []reference
}

// reference is an id named by the manifest of owner.
type reference struct {
	manifest, owner, id string
}

func (t *tree) report(format string, args ...any) {
	t.msgs = append(t.msgs, fmt.Sprintf(format, args...))
}

func (t *tree) validatePack(packsRoot, packDir string) {
	dir := filepath.Join(packsRoot, packDir)
	manifest := filepath.Join(dir, "pack.json")
	var pack struct {
		Checks  []string `json:"checks"`
		Recipes []string `json:"recipes"`
	}
	if !t.read(manifest, contracts.PackManifestV1, &pack) {
		return
	}
	t.validateDirs(manifest, "check", pack.Checks, filepath.Join(dir, "checks"), func(checksDir, name string) {
		t.validateCheck(checksDir, packDir, name)
	})
	t.validateDirs(manifest, "recipe", pack.Recipes, filepath.Join(dir, "recipes"), func(recipesDir, name string) {
		t.validateRecipe(recipesDir, packDir, name)
	})
}

// validateDirs validates each directory in dir, which may be absent, and
// reports a pack manifest whose list of kind does not name exactly them.
// Files in dir are ignored.
func (t *tree) validateDirs(manifest, kind string, listed []string, dir string, validate func(dir, name string)) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.report("%s", err)
		return
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
			validate(dir, e.Name())
		}
	}
	if !slices.Equal(slices.Sorted(slices.Values(listed)), names) {
		t.report("%s: %ss %v do not match the %s dirs %v", manifest, kind, listed, kind, names)
	}
}

func (t *tree) validateCheck(checksDir, packDir, checkDir string) {
	manifest := filepath.Join(checksDir, checkDir, "check.json")
	var check struct {
		ID     string `json:"id"`
		Recipe string `json:"recipe"`
	}
	if !t.read(manifest, contracts.CheckManifestV1, &check) || !t.hasID(manifest, check.ID, packDir+"/"+checkDir) {
		return
	}
	t.checks[check.ID] = true
	if check.Recipe != "" {
		t.recipeRefs = append(t.recipeRefs, reference{manifest, check.ID, check.Recipe})
	}
}

func (t *tree) validateRecipe(recipesDir, packDir, recipeDir string) {
	dir := filepath.Join(recipesDir, recipeDir)
	manifest := filepath.Join(dir, "recipe.json")
	var recipe struct {
		ID        string                       `json:"id"`
		Fixes     []string                     `json:"fixes"`
		Modes     []string                     `json:"modes"`
		Expect    map[string]map[string]string `json:"expect"`
		Templates []struct {
			Source string `json:"source"`
			Mode   string `json:"mode"`
		} `json:"templates"`
	}
	if !t.read(manifest, contracts.RecipeManifestV1, &recipe) || !t.hasID(manifest, recipe.ID, packDir+"/"+recipeDir) {
		return
	}
	t.recipes[recipe.ID] = true
	for _, id := range recipe.Fixes {
		t.checkRefs = append(t.checkRefs, reference{manifest, recipe.ID, id})
	}

	t.exists(filepath.Join(dir, "RECIPE.md"))
	for _, tmpl := range recipe.Templates {
		t.exists(filepath.Join(dir, filepath.FromSlash(tmpl.Source)))
	}
	modes := slices.Sorted(slices.Values(recipe.Modes))
	expected := slices.Sorted(maps.Keys(recipe.Expect))
	if !slices.Equal(expected, modes) {
		t.report("%s: expect covers modes %v, want %v", manifest, expected, modes)
	}
	for _, mode := range expected {
		for _, id := range slices.Sorted(maps.Keys(recipe.Expect[mode])) {
			if !slices.Contains(recipe.Fixes, id) {
				t.report("%s: expect %s names %q, which the recipe does not fix", manifest, mode, id)
			}
		}
	}
	for _, tmpl := range recipe.Templates {
		if tmpl.Mode != "" && !slices.Contains(modes, tmpl.Mode) {
			t.report("%s: template %s is for mode %s, not one of %v", manifest, tmpl.Source, tmpl.Mode, modes)
		}
	}
}

// read is readManifest reporting its error.
func (t *tree) read(path, schema string, v any) bool {
	if err := readManifest(path, schema, v); err != nil {
		t.report("%s", err)
		return false
	}
	return true
}

func (t *tree) hasID(manifest, id, want string) bool {
	if id != want {
		t.report("%s: id %q, want %q", manifest, id, want)
		return false
	}
	return true
}

func (t *tree) exists(path string) {
	if _, err := os.Stat(path); err != nil {
		t.report("%s", err)
	}
}

// danglingReferences reports, in path order, each recipe a check names and
// each check a recipe fixes that no valid manifest in the tree defines.
func (t *tree) danglingReferences() []string {
	var msgs []string
	for _, r := range t.recipeRefs {
		if !t.recipes[r.id] {
			msgs = append(msgs, fmt.Sprintf("%s: check %s references missing recipe %q", r.manifest, r.owner, r.id))
		}
	}
	for _, r := range t.checkRefs {
		if !t.checks[r.id] {
			msgs = append(msgs, fmt.Sprintf("%s: recipe %s fixes missing check %q", r.manifest, r.owner, r.id))
		}
	}
	slices.Sort(msgs)
	return msgs
}

// readManifest validates the file against schema before decoding it into v,
// so the decode cannot fail on a document the schema accepted.
func readManifest(path, schema string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := contracts.Validate(schema, data); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	_ = json.Unmarshal(data, v)
	return nil
}
