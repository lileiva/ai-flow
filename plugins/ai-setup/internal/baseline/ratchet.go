package baseline

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strconv"
)

// Change is a check whose exact score moved between two baselines.
type Change struct {
	ID            string
	Before, After float64
}

// Comparison is what the ratchet found comparing a current audit with the
// baseline.
type Comparison struct {
	Regressions []Change
}

// Compare checks current against base. A check regresses when its exact
// score is lower than in base, in check id order.
func Compare(base, current Baseline) Comparison {
	var c Comparison
	for _, id := range slices.Sorted(maps.Keys(base.Checks)) {
		before, after := base.Checks[id].Score, current.Checks[id].Score
		if before != nil && after != nil && *after < *before {
			c.Regressions = append(c.Regressions, Change{ID: id, Before: *before, After: *after})
		}
	}
	return c
}

// Regressed reports whether anything went down since the baseline.
func (c Comparison) Regressed() bool {
	return len(c.Regressions) > 0
}

// Markdown renders the comparison for a pull request or a terminal.
func (c Comparison) Markdown() []byte {
	var b bytes.Buffer
	b.WriteString("# ai-setup ratchet\n\n")
	if !c.Regressed() {
		b.WriteString("No check went down since the baseline.\n")
		return b.Bytes()
	}
	b.WriteString("## Regressions\n\n| Check | Before | After |\n| --- | --- | --- |\n")
	for _, r := range c.Regressions {
		before, after := scorePair(r.Before, r.After)
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", r.ID, before, after)
	}
	return b.Bytes()
}

// scorePair formats two scores with the report's two decimals, or with every
// digit when two decimals would show the same number for both.
func scorePair(before, after float64) (string, string) {
	b, a := strconv.FormatFloat(before, 'f', 2, 64), strconv.FormatFloat(after, 'f', 2, 64)
	if a == b {
		return strconv.FormatFloat(before, 'f', -1, 64), strconv.FormatFloat(after, 'f', -1, 64)
	}
	return b, a
}
