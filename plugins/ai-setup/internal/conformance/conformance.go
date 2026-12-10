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

// ValidateTree checks every pack directory under packsRoot: pack.json and
// each checks/<name>/check.json must validate against their schemas, a check
// id must be `<pack dir>/<check dir>` (the id Cases derives from the layout),
// and the pack's `checks` must list exactly its check directories. It returns
// one message per problem, each naming the offending path.
func ValidateTree(packsRoot string) []string {
	entries, err := os.ReadDir(packsRoot)
	if err != nil {
		return []string{err.Error()}
	}
	var msgs []string
	for _, e := range entries {
		if e.IsDir() {
			msgs = append(msgs, validatePack(packsRoot, e.Name())...)
		}
	}
	return msgs
}

func validatePack(packsRoot, packDir string) []string {
	manifest := filepath.Join(packsRoot, packDir, "pack.json")
	var pack struct {
		Checks []string `json:"checks"`
	}
	if err := readManifest(manifest, contracts.PackManifestV1, &pack); err != nil {
		return []string{err.Error()}
	}

	checksDir := filepath.Join(packsRoot, packDir, "checks")
	entries, err := os.ReadDir(checksDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return []string{err.Error()}
	}
	var msgs []string
	var checkDirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		checkDirs = append(checkDirs, e.Name())
		if msg := validateCheck(checksDir, packDir, e.Name()); msg != "" {
			msgs = append(msgs, msg)
		}
	}
	if !slices.Equal(slices.Sorted(slices.Values(pack.Checks)), checkDirs) {
		msgs = append(msgs, fmt.Sprintf("%s: checks %v do not match the check dirs %v", manifest, pack.Checks, checkDirs))
	}
	return msgs
}

func validateCheck(checksDir, packDir, checkDir string) string {
	manifest := filepath.Join(checksDir, checkDir, "check.json")
	var check struct {
		ID string `json:"id"`
	}
	if err := readManifest(manifest, contracts.CheckManifestV1, &check); err != nil {
		return err.Error()
	}
	if want := packDir + "/" + checkDir; check.ID != want {
		return fmt.Sprintf("%s: id %q, want %q", manifest, check.ID, want)
	}
	return ""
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
