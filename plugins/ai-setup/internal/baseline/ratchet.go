package baseline

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

// Change is a check whose exact score moved between two baselines.
type Change struct {
	ID            string
	Before, After float64
}

// Comparison is what the ratchet found comparing a current audit with the
// baseline.
type Comparison struct {
	Regressions        []Change
	Improvements       []Change
	MetricRegressions  []MetricChange
	MetricImprovements []MetricChange
	Unscored           []Unscored
	Disabled           []string
	New                []string
}

// Unscored is a check the baseline scored that the current audit does not.
// Status is the check's current status, empty when the audit has no entry
// for it.
type Unscored struct {
	ID     string
	Before float64
	Status model.Status
}

// MetricChange is a metric of a check whose exact value moved between two
// baselines.
type MetricChange struct {
	ID, Metric    string
	Better        model.Better
	Before, After int64
}

// Compare checks current against base, in check id order. A check the
// baseline scored regresses when its exact score is lower, when a metric got
// worse, or when it no longer scores at all, unless it was disabled, which
// the config only allows with a justification. Checks the baseline did not
// score are not compared.
func Compare(base, current Baseline) Comparison {
	var c Comparison
	for _, id := range slices.Sorted(maps.Keys(base.Checks)) {
		was, now := base.Checks[id], current.Checks[id]
		if was.Score == nil {
			continue
		}
		if now.Status == report.StatusDisabled {
			c.Disabled = append(c.Disabled, id)
			continue
		}
		if now.Score == nil {
			c.Unscored = append(c.Unscored, Unscored{ID: id, Before: *was.Score, Status: now.Status})
			continue
		}
		change := Change{ID: id, Before: *was.Score, After: *now.Score}
		switch {
		case change.After < change.Before:
			c.Regressions = append(c.Regressions, change)
		case change.After > change.Before:
			c.Improvements = append(c.Improvements, change)
		}
		c.compareMetrics(id, was.Metrics, now.Metrics)
	}
	for _, id := range slices.Sorted(maps.Keys(current.Checks)) {
		if _, ok := base.Checks[id]; !ok {
			c.New = append(c.New, id)
		}
	}
	return c
}

// compareMetrics records each metric of check id that got worse or better,
// in metric name order.
func (c *Comparison) compareMetrics(id string, base, current map[string]checkresult.Metric) {
	for _, name := range slices.Sorted(maps.Keys(base)) {
		change := MetricChange{ID: id, Metric: name, Better: base[name].Better, Before: base[name].Value, After: current[name].Value}
		switch {
		case worse(change.Better, change.Before, change.After):
			c.MetricRegressions = append(c.MetricRegressions, change)
		case worse(change.Better, change.After, change.Before):
			c.MetricImprovements = append(c.MetricImprovements, change)
		}
	}
}

// worse reports whether a metric got worse going from before to after,
// given which direction is better.
func worse(better model.Better, before, after int64) bool {
	if better == model.BetterHigher {
		return after < before
	}
	return after > before
}

// Regressed reports whether anything went down since the baseline.
func (c Comparison) Regressed() bool {
	return len(c.Regressions) > 0 || len(c.MetricRegressions) > 0 || len(c.Unscored) > 0
}

// Markdown renders the comparison for a pull request or a terminal.
func (c Comparison) Markdown() []byte {
	var b bytes.Buffer
	b.WriteString("# ai-setup ratchet\n\n")
	if c.Regressed() {
		c.writeRegressions(&b)
	} else {
		b.WriteString("No check went down since the baseline.\n")
		c.writeImprovements(&b)
	}
	c.writeNotes(&b)
	return b.Bytes()
}

func (c Comparison) writeRegressions(b *bytes.Buffer) {
	b.WriteString("## Regressions\n\n" + changesHeader)
	writeChanges(b, c.Regressions, c.MetricRegressions)
	for _, u := range c.Unscored {
		fmt.Fprintf(b, "| `%s` | %s | no longer scored (%s) |\n", u.ID, strconv.FormatFloat(u.Before, 'f', 2, 64), u.reason())
	}
}

// writeImprovements lists what went up and asks for a baseline update, so
// the ratchet stops accepting a fall back to the old scores. It is only
// written when nothing went down: updating then would accept the
// regressions too.
func (c Comparison) writeImprovements(b *bytes.Buffer) {
	if len(c.Improvements) == 0 && len(c.MetricImprovements) == 0 {
		return
	}
	b.WriteString("\n## Improvements\n\n" + changesHeader)
	writeChanges(b, c.Improvements, c.MetricImprovements)
	b.WriteString("\nRecord them with `ai-setup baseline --update <repo>` so the ratchet holds the new scores.\n")
}

const changesHeader = "| Check | Before | After |\n| --- | --- | --- |\n"

// writeChanges adds a table row for each score and then each metric change.
func writeChanges(b *bytes.Buffer, scores []Change, metrics []MetricChange) {
	for _, s := range scores {
		before, after := scorePair(s.Before, s.After)
		fmt.Fprintf(b, "| `%s` | %s | %s |\n", s.ID, before, after)
	}
	for _, m := range metrics {
		fmt.Fprintf(b, "| `%s` metric `%s` (%s is better) | %d | %d |\n", m.ID, m.Metric, m.Better, m.Before, m.After)
	}
}

// writeNotes lists the checks whose change since the baseline is not a
// regression but is worth a reviewer's look.
func (c Comparison) writeNotes(b *bytes.Buffer) {
	if len(c.Disabled) == 0 && len(c.New) == 0 {
		return
	}
	b.WriteString("\n## Notes\n\n")
	for _, id := range c.Disabled {
		fmt.Fprintf(b, "- `%s`: disabled since baseline\n", id)
	}
	for _, id := range c.New {
		fmt.Fprintf(b, "- `%s`: new check, not in the baseline\n", id)
	}
}

func (u Unscored) reason() string {
	if u.Status == "" {
		return "not in the audit"
	}
	return "status " + string(u.Status)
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
