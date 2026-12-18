package tsnode

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

const (
	defaultHalfScoreAt = 50
	// maxHalfScoreAt keeps K/(K+count) and K/(K+count+1) distinct float64
	// values for any realistic count, so one more escape always lowers the score.
	maxHalfScoreAt = 1_000_000
	topFiles       = 10
)

// escapeKind is one way of silencing a tool in source code.
type escapeKind struct {
	marker string
	metric string
}

var escapeKinds = []escapeKind{
	{"istanbul ignore", "istanbulIgnore"},
	{"c8 ignore", "c8Ignore"},
	{"v8 ignore", "v8Ignore"},
	{"eslint-disable", "eslintDisable"},
	{"@ts-expect-error", "tsExpectError"},
	{"@ts-ignore", "tsIgnore"},
	{"@ts-nocheck", "tsNocheck"},
}

// escapeRE matches a directive at the start of a comment's text, which is
// where coverage tools, ESLint and TypeScript look for one. It has one group
// per escapeKinds entry, in the same order.
var escapeRE = regexp.MustCompile(`^[\s/*]*(?:(istanbul\s+ignore)\b|(c8\s+ignore)\b|(v8\s+ignore)\b|(eslint-disable)|(@ts-expect-error)\b|(@ts-ignore)\b|(@ts-nocheck)\b)`)

var sourceExtensions = map[string]bool{
	".ts": true, ".tsx": true, ".mts": true, ".cts": true,
	".js": true, ".jsx": true, ".mjs": true, ".cjs": true,
}

// EscapeHatchCount counts the comments that silence coverage, lint or type
// checking in TypeScript and JavaScript sources. Only a comment that starts
// with a directive counts; the same text in a string, a template or prose is
// not an escape hatch. Its score K/(K+count), with
// K the `halfScoreAt` option, drops with every added escape hatch.
func EscapeHatchCount(fsys fs.FS, options model.Options) model.Result {
	halfScoreAt, err := halfScoreAtOption(options)
	if err != nil {
		return model.Error(err.Error())
	}
	excludes, err := excludeOption(options)
	if err != nil {
		return model.Error(err.Error())
	}
	perKind := make([]int64, len(escapeKinds))
	var count int64
	var files []escapeFile
	err = repofs.Walk(fsys, excludes, func(p string) error {
		if !sourceExtensions[path.Ext(p)] {
			return nil
		}
		src, err := fs.ReadFile(fsys, p)
		if errors.Is(err, fs.ErrPermission) {
			return nil
		}
		if err != nil {
			return err
		}
		found, first := 0, 0
		for _, c := range jsComments(src) {
			m := escapeRE.FindSubmatchIndex(c.text)
			if m == nil {
				continue
			}
			g := matchedGroup(m)
			perKind[g]++
			if found == 0 {
				first = c.offset + m[2*(g+1)]
			}
			found++
		}
		if found == 0 {
			return nil
		}
		count += int64(found)
		files = append(files, escapeFile{path: p, count: found, firstLine: 1 + bytes.Count(src[:first], []byte("\n"))})
		return nil
	})
	if err != nil {
		return model.Error(err.Error())
	}
	r := escapeResult(halfScoreAt, count)
	r.Metrics = map[string]model.Metric{"count": model.LowerIsBetter(count)}
	for i, k := range escapeKinds {
		r.Metrics[k.metric] = model.LowerIsBetter(perKind[i])
	}
	if count == 0 {
		return r
	}
	r.Summary = escapeHatches(count) + " in source files"
	for i, k := range escapeKinds {
		if perKind[i] > 0 {
			r.Evidence = append(r.Evidence, model.Evidence{Path: ".", Message: fmt.Sprintf("%d %s", perKind[i], k.marker)})
		}
	}
	// files is in path order, so a stable sort by count keeps ties by path.
	slices.SortStableFunc(files, func(a, b escapeFile) int { return b.count - a.count })
	for _, f := range files[:min(len(files), topFiles)] {
		r.Evidence = append(r.Evidence, model.Evidence{Path: f.path, Line: f.firstLine, Message: escapeHatches(int64(f.count))})
	}
	return r
}

// escapeFile is a source file with at least one escape hatch.
type escapeFile struct {
	path      string
	count     int
	firstLine int
}

func escapeHatches(n int64) string {
	if n == 1 {
		return "1 escape hatch"
	}
	return fmt.Sprintf("%d escape hatches", n)
}

// halfScoreAtOption reads the `halfScoreAt` option: the escape count that
// scores 0.5.
func halfScoreAtOption(options model.Options) (int64, error) {
	v, present := options["halfScoreAt"]
	if !present {
		return defaultHalfScoreAt, nil
	}
	k, ok := v.(float64)
	if !ok {
		return 0, fmt.Errorf("option halfScoreAt: want a number, got %T", v)
	}
	if k != math.Trunc(k) || k < 1 || k > maxHalfScoreAt {
		return 0, fmt.Errorf("option halfScoreAt: want an integer from 1 to %d, got %s", maxHalfScoreAt, strconv.FormatFloat(k, 'f', -1, 64))
	}
	return int64(k), nil
}

// excludeOption reads the `exclude` option: path globs whose files and
// directories are not counted.
func excludeOption(options model.Options) ([]string, error) {
	v, present := options["exclude"]
	if !present {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("option exclude: want a list of path globs, got %T", v)
	}
	globs := make([]string, len(items))
	for i, item := range items {
		glob, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("option exclude: want a list of path globs, got a %T item", item)
		}
		globs[i] = glob
	}
	return globs, nil
}

// matchedGroup returns the index of the escapeRE group that matched, given
// the submatch index pairs of one match.
func matchedGroup(m []int) int {
	for g := 1; ; g++ {
		if m[2*g] >= 0 {
			return g - 1
		}
	}
}

// escapeResult scores count escape hatches as halfScoreAt/(halfScoreAt+count):
// 1 with none, 0.5 at halfScoreAt, and strictly lower for every extra one.
func escapeResult(halfScoreAt, count int64) model.Result {
	if count == 0 {
		return model.Pass()
	}
	return model.Warn(float64(halfScoreAt) / float64(halfScoreAt+count))
}
