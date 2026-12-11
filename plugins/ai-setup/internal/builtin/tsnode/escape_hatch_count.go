package tsnode

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

const defaultHalfScoreAt = 50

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

// escapeRE has one group per escapeKinds entry, in the same order.
var escapeRE = regexp.MustCompile(`\b(istanbul\s+ignore)\b|\b(c8\s+ignore)\b|\b(v8\s+ignore)\b|\b(eslint-disable)|(@ts-expect-error)\b|(@ts-ignore)\b|(@ts-nocheck)\b`)

var sourceExtensions = map[string]bool{
	".ts": true, ".tsx": true, ".mts": true, ".cts": true,
	".js": true, ".jsx": true, ".mjs": true, ".cjs": true,
}

// EscapeHatchCount counts the comments that silence coverage, lint or type
// checking in TypeScript and JavaScript sources. Its score K/(K+count), with
// K the `halfScoreAt` option, drops with every added escape hatch.
func EscapeHatchCount(fsys fs.FS, options model.Options) model.Result {
	perKind := make([]int64, len(escapeKinds))
	var count int64
	err := repofs.Walk(fsys, nil, func(p string) error {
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
		for _, m := range escapeRE.FindAllSubmatchIndex(src, -1) {
			kind := matchedGroup(m)
			perKind[kind]++
			count++
		}
		return nil
	})
	if err != nil {
		return model.Error(err.Error())
	}
	r := escapeResult(defaultHalfScoreAt, count)
	r.Metrics = map[string]model.Metric{"count": model.LowerIsBetter(count)}
	for i, k := range escapeKinds {
		r.Metrics[k.metric] = model.LowerIsBetter(perKind[i])
	}
	if count == 0 {
		return r
	}
	r.Summary = fmt.Sprintf("%d escape hatches in source files", count)
	for i, k := range escapeKinds {
		if perKind[i] > 0 {
			r.Evidence = append(r.Evidence, model.Evidence{Path: ".", Message: fmt.Sprintf("%d %s", perKind[i], k.marker)})
		}
	}
	return r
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
