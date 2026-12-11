// Package nx implements the checks of the nx-monorepo pack.
package nx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

const (
	catchAllMessage = `constraint lets sourceTag "*" depend on libraries with any tag "*"`
	untaggedMessage = "project has no tags, so no depConstraint applies to it"
)

var (
	boundariesRuleRE = regexp.MustCompile(`@(?:nx|nrwl/nx)/enforce-module-boundaries`)
	anySourceTagRE   = regexp.MustCompile(`["']?sourceTag["']?\s*:\s*["']\*["']`)
	anyDependencyRE  = regexp.MustCompile(`["']?onlyDependOnLibsWithTags["']?\s*:\s*\[[^\]]*["']\*["']`)
)

// ModuleBoundariesEffective checks that Nx module boundaries are enforced:
// an ESLint configuration enables @nx/enforce-module-boundaries, no
// depConstraint lets any tag depend on any tag, and every project.json has
// tags for the constraints to apply to.
func ModuleBoundariesEffective(fsys fs.FS, _ model.Options) model.Result {
	var f findings
	if err := repofs.Walk(fsys, nil, func(p string) error { return f.inspect(fsys, p) }); err != nil {
		return model.Error(err.Error())
	}
	return f.result()
}

// findings collects what the walk saw in ESLint configurations and projects.
type findings struct {
	ruleEnabled bool
	catchAlls   []model.Evidence
	untagged    []model.Evidence
}

func (f *findings) inspect(fsys fs.FS, p string) error {
	name := path.Base(p)
	isProject := name == "project.json"
	if !isProject && !isESLintConfig(name) {
		return nil
	}
	src, err := fs.ReadFile(fsys, p)
	if errors.Is(err, fs.ErrPermission) {
		return nil
	}
	if err != nil {
		return err
	}
	if isProject {
		return f.inspectProject(p, src)
	}
	f.inspectESLintConfig(p, src)
	return nil
}

func (f *findings) inspectProject(p string, src []byte) error {
	var project struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(src, &project); err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	if len(project.Tags) == 0 {
		f.untagged = append(f.untagged, model.Evidence{Path: p, Message: untaggedMessage})
	}
	return nil
}

func (f *findings) inspectESLintConfig(p string, src []byte) {
	if boundariesRuleRE.Match(src) {
		f.ruleEnabled = true
	}
	for _, line := range catchAllLines(src) {
		f.catchAlls = append(f.catchAlls, model.Evidence{Path: p, Line: line, Message: catchAllMessage})
	}
}

func (f *findings) result() model.Result {
	metrics := map[string]model.Metric{
		"untaggedProjects": model.LowerIsBetter(int64(len(f.untagged))),
		"catchAll":         model.LowerIsBetter(int64(len(f.catchAlls))),
	}
	var reasons []string
	var evidence []model.Evidence
	if !f.ruleEnabled {
		reasons = append(reasons, "no @nx/enforce-module-boundaries rule")
		evidence = append(evidence, model.Evidence{Path: ".", Message: "no ESLint configuration enables @nx/enforce-module-boundaries"})
	}
	if len(f.catchAlls) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d catch-all constraint(s)", len(f.catchAlls)))
		evidence = append(evidence, f.catchAlls...)
	}
	if len(f.untagged) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d project(s) without tags", len(f.untagged)))
		evidence = append(evidence, f.untagged...)
	}
	r := model.Pass()
	if len(reasons) > 0 {
		r = model.Fail()
		r.Summary = "module boundaries are not enforced: " + strings.Join(reasons, "; ")
		r.Evidence = evidence
	}
	r.Metrics = metrics
	return r
}

func isESLintConfig(name string) bool {
	return strings.HasPrefix(name, "eslint.config.") || name == ".eslintrc" || strings.HasPrefix(name, ".eslintrc.")
}

// catchAllLines returns the line of every `sourceTag: '*'` whose enclosing
// object also lists '*' in onlyDependOnLibsWithTags.
func catchAllLines(src []byte) []int {
	var lines []int
	for _, m := range anySourceTagRE.FindAllIndex(src, -1) {
		if anyDependencyRE.Match(enclosingObject(src, m[0])) {
			lines = append(lines, 1+bytes.Count(src[:m[0]], []byte("\n")))
		}
	}
	return lines
}

// enclosingObject returns the innermost {...} around offset i by counting
// braces, or the whole text where no brace encloses it (YAML configs).
func enclosingObject(src []byte, i int) []byte {
	start, depth := 0, 0
	for j := i - 1; j >= 0; j-- {
		if src[j] == '}' {
			depth++
		} else if src[j] == '{' {
			if depth == 0 {
				start = j
				break
			}
			depth--
		}
	}
	end, depth := len(src), 0
	for j := i; j < len(src); j++ {
		if src[j] == '{' {
			depth++
		} else if src[j] == '}' {
			if depth == 0 {
				end = j + 1
				break
			}
			depth--
		}
	}
	return src[start:end]
}
