package baseline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/scoring"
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
	Total              Totals
	// Threshold is the offline total the config requires, nil for none.
	Threshold *float64
	Versions  Versions
}

// Versions are the ai-setup versions that wrote the baseline and the
// current audit.
type Versions struct {
	Before, After string
}

// Totals are the offline totals of the baseline and of the current audit,
// nil when nothing was covered.
type Totals struct {
	Before, After *json.Number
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
// score, and checks the current audit marks extended, are not compared. The
// offline total regresses when it is lower in hundredths, whatever moved it,
// config weights included.
func Compare(base, current Baseline) Comparison {
	c := Comparison{
		Total:    Totals{Before: base.Total, After: current.Total},
		Versions: Versions{Before: base.Generator.Version, After: current.Generator.Version},
	}
	for _, id := range slices.Sorted(maps.Keys(base.Checks)) {
		was, now := base.Checks[id], current.Checks[id]
		if was.Score == nil || current.extended[id] {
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
	return len(c.Regressions) > 0 || len(c.MetricRegressions) > 0 || len(c.Unscored) > 0 || c.Total.dropped()
}

// dropped reports whether the offline total went down. A baseline without a
// total has nothing to go down from, and losing all coverage is a drop.
func (t Totals) dropped() bool {
	if t.Before == nil {
		return false
	}
	if t.After == nil {
		return true
	}
	return cents(*t.After) < cents(*t.Before)
}

// cents is a total in hundredths, the precision the report shows it with.
func cents(total json.Number) int64 {
	// Totals come from the report's two-decimal numbers or from a baseline
	// the schema has checked, so they always parse.
	f, _ := total.Float64()
	return scoring.Cents(f)
}

// BelowThreshold reports whether the current offline total misses the
// threshold, both taken at the report's two decimals. A total without
// coverage misses any threshold.
func (c Comparison) BelowThreshold() bool {
	if c.Threshold == nil {
		return false
	}
	if c.Total.After == nil {
		return true
	}
	return cents(*c.Total.After) < scoring.Cents(*c.Threshold)
}

// Fails reports whether the ratchet must fail: something went down since
// the baseline or the total misses the threshold.
func (c Comparison) Fails() bool {
	return c.Regressed() || c.BelowThreshold()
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
	c.writeThreshold(&b)
	c.writeNotes(&b)
	c.writeWarnings(&b)
	return b.Bytes()
}

func (c Comparison) writeRegressions(b *bytes.Buffer) {
	b.WriteString("## Regressions\n\n" + changesHeader)
	writeChanges(b, c.Regressions, c.MetricRegressions)
	for _, u := range c.Unscored {
		fmt.Fprintf(b, "| `%s` | %s | no longer scored (%s) |\n", u.ID, strconv.FormatFloat(u.Before, 'f', 2, 64), u.reason())
	}
	if c.Total.dropped() {
		fmt.Fprintf(b, "| Offline total | %s | %s |\n", *c.Total.Before, totalText(c.Total.After))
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

func (c Comparison) writeThreshold(b *bytes.Buffer) {
	if !c.BelowThreshold() {
		return
	}
	threshold := strconv.FormatFloat(*c.Threshold, 'f', 2, 64)
	b.WriteString("\n## Threshold\n\n")
	if c.Total.After == nil {
		fmt.Fprintf(b, "The offline total has no coverage, so it cannot reach the threshold %s.\n", threshold)
		return
	}
	fmt.Fprintf(b, "The offline total %s is below the threshold %s.\n", *c.Total.After, threshold)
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

// totalText is a total as the report writes it, or "no coverage" for none.
func totalText(total *json.Number) string {
	if total == nil {
		return "no coverage"
	}
	return total.String()
}

// writeWarnings tells when another ai-setup version wrote the baseline:
// its checks may score the same repo differently.
func (c Comparison) writeWarnings(b *bytes.Buffer) {
	if c.Versions.Before == c.Versions.After {
		return
	}
	fmt.Fprintf(b, "\n## Warnings\n\n- The baseline was written by ai-setup %s and this audit by ai-setup %s: a score change may come from the checks rather than from the repo.\n", c.Versions.Before, c.Versions.After)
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
