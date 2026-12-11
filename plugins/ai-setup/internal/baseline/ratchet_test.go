package baseline_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/baseline"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

const agentInstructions = "core/agent-instructions-present"

// offlineBaseline is the baseline of auditReport.
func offlineBaseline() baseline.Baseline {
	return baseline.FromReport(auditReport(report.ModeOffline))
}

// withCheck returns b with id set to status and score.
func withCheck(b baseline.Baseline, id string, status model.Status, score float64) baseline.Baseline {
	b.Checks[id] = baseline.Check{Status: status, Score: &score}
	return b
}

func TestCompareCheckDropRegression(t *testing.T) {
	current := withCheck(offlineBaseline(), agentInstructions, model.StatusFail, 0)

	got := baseline.Compare(offlineBaseline(), current)

	want := []baseline.Change{{ID: agentInstructions, Before: 1, After: 0}}
	if !slices.Equal(got.Regressions, want) {
		t.Errorf("regressions = %+v, want %+v", got.Regressions, want)
	}
	if !got.Regressed() {
		t.Errorf("Regressed() = false, want true")
	}
}

func TestCompareEqualNoRegression(t *testing.T) {
	got := baseline.Compare(offlineBaseline(), offlineBaseline())

	if len(got.Regressions) != 0 || got.Regressed() {
		t.Errorf("regressions = %+v, Regressed() = %t, want none", got.Regressions, got.Regressed())
	}
}

func TestCompareScoresExactly(t *testing.T) {
	const escapes = "typescript-node/escape-hatch-count"
	base := withCheck(offlineBaseline(), escapes, model.StatusWarn, 50.0/950.0)
	current := withCheck(offlineBaseline(), escapes, model.StatusWarn, 50.0/951.0)

	got := baseline.Compare(base, current)

	want := []baseline.Change{{ID: escapes, Before: 50.0 / 950.0, After: 50.0 / 951.0}}
	if !slices.Equal(got.Regressions, want) {
		t.Errorf("regressions = %+v, want %+v (equal at 2 decimals, lower exactly)", got.Regressions, want)
	}
}

func TestParseUnknownSchemaVersion(t *testing.T) {
	doc := strings.Replace(wantBaseline, `"schemaVersion": 1`, `"schemaVersion": 2`, 1)

	_, err := baseline.Parse([]byte(doc))

	if err == nil || !strings.Contains(err.Error(), "baseline.v1") || !strings.Contains(err.Error(), "schemaVersion") {
		t.Errorf("Parse(schemaVersion 2) error = %v, want a baseline.v1 error naming schemaVersion", err)
	}
}

func TestParseRoundTrips(t *testing.T) {
	for _, doc := range []string{wantBaseline, wantUncovered} {
		b, err := baseline.Parse([]byte(doc))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if got := string(b.Encode()); got != doc {
			t.Errorf("Parse then Encode =\n%s\nwant\n%s", got, doc)
		}
	}
}

func assertContains(t *testing.T, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Errorf("Markdown =\n%s\nwant it to contain %q", text, want)
	}
}

func TestMarkdownListsRegressionsBeforeAndAfter(t *testing.T) {
	current := withCheck(offlineBaseline(), agentInstructions, model.StatusFail, 0)

	got := string(baseline.Compare(offlineBaseline(), current).Markdown())

	assertContains(t, got, "# ai-setup ratchet\n")
	assertContains(t, got, "## Regressions\n\n| Check | Before | After |\n| --- | --- | --- |\n| `core/agent-instructions-present` | 1.00 | 0.00 |\n")
}

func TestMarkdownWithoutRegressions(t *testing.T) {
	got := string(baseline.Compare(offlineBaseline(), offlineBaseline()).Markdown())

	assertContains(t, got, "No check went down since the baseline.\n")
	if strings.Contains(got, "## Regressions") {
		t.Errorf("Markdown =\n%s\nwant no regressions section", got)
	}
}

func TestMarkdownShowsDigitsThatDiffer(t *testing.T) {
	const escapes = "typescript-node/escape-hatch-count"
	base := withCheck(offlineBaseline(), escapes, model.StatusWarn, 50.0/950.0)
	current := withCheck(offlineBaseline(), escapes, model.StatusWarn, 50.0/951.0)

	got := string(baseline.Compare(base, current).Markdown())

	assertContains(t, got, "| `"+escapes+"` | 0.05263157894736842 | 0.052576235541535225 |\n")
}

const boundaries = "nx-monorepo/module-boundaries-effective"

// withMetric returns b with id failing and reporting metric at value.
func withMetric(b baseline.Baseline, id, metric string, value model.Metric) baseline.Baseline {
	b = withCheck(b, id, model.StatusFail, 0)
	c := b.Checks[id]
	c.Metrics = map[string]checkresult.Metric{metric: {Value: value.Value, Better: value.Better}}
	b.Checks[id] = c
	return b
}

func TestCompareMetricWorsenIsRegression(t *testing.T) {
	base := withMetric(offlineBaseline(), boundaries, "untaggedProjects", model.LowerIsBetter(14))
	current := withMetric(offlineBaseline(), boundaries, "untaggedProjects", model.LowerIsBetter(15))

	got := baseline.Compare(base, current)

	want := []baseline.MetricChange{{ID: boundaries, Metric: "untaggedProjects", Better: model.BetterLower, Before: 14, After: 15}}
	if !slices.Equal(got.MetricRegressions, want) {
		t.Errorf("metric regressions = %+v, want %+v", got.MetricRegressions, want)
	}
	if !got.Regressed() {
		t.Errorf("Regressed() = false, want true")
	}
}

func TestCompareMetricBetterHigher(t *testing.T) {
	const tagged = "taggedProjects"
	base := withMetric(offlineBaseline(), boundaries, tagged, model.HigherIsBetter(5))

	for name, tc := range map[string]struct {
		after int64
		want  []baseline.MetricChange
	}{
		"lower value regresses": {4, []baseline.MetricChange{{ID: boundaries, Metric: tagged, Better: model.BetterHigher, Before: 5, After: 4}}},
		"higher value does not": {6, nil},
	} {
		t.Run(name, func(t *testing.T) {
			current := withMetric(offlineBaseline(), boundaries, tagged, model.HigherIsBetter(tc.after))

			got := baseline.Compare(base, current)

			if !slices.Equal(got.MetricRegressions, tc.want) {
				t.Errorf("metric regressions = %+v, want %+v", got.MetricRegressions, tc.want)
			}
		})
	}
}

func TestCompareNoLongerScoredIsRegression(t *testing.T) {
	skipped := offlineBaseline()
	skipped.Checks[agentInstructions] = baseline.Check{Status: model.StatusSkip}
	absent := offlineBaseline()
	delete(absent.Checks, agentInstructions)

	for name, tc := range map[string]struct {
		current baseline.Baseline
		status  model.Status
	}{
		"skipped now":          {skipped, model.StatusSkip},
		"not in the audit now": {absent, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := baseline.Compare(offlineBaseline(), tc.current)

			want := []baseline.Unscored{{ID: agentInstructions, Before: 1, Status: tc.status}}
			if !slices.Equal(got.Unscored, want) {
				t.Errorf("unscored = %+v, want %+v", got.Unscored, want)
			}
			if !got.Regressed() {
				t.Errorf("Regressed() = false, want true")
			}
		})
	}
}

func TestCompareDisabledWithJustificationIsNote(t *testing.T) {
	current := offlineBaseline()
	current.Checks[agentInstructions] = baseline.Check{Status: report.StatusDisabled}

	got := baseline.Compare(offlineBaseline(), current)

	if want := []string{agentInstructions}; !slices.Equal(got.Disabled, want) {
		t.Errorf("disabled = %v, want %v", got.Disabled, want)
	}
	if got.Regressed() {
		t.Errorf("Regressed() = true, want false (unscored %+v)", got.Unscored)
	}
}

func TestCompareNewCheckIsNoteNotRegression(t *testing.T) {
	current := withCheck(offlineBaseline(), boundaries, model.StatusFail, 0)

	got := baseline.Compare(offlineBaseline(), current)

	if want := []string{boundaries}; !slices.Equal(got.New, want) {
		t.Errorf("new = %v, want %v", got.New, want)
	}
	if got.Regressed() {
		t.Errorf("Regressed() = true, want false")
	}
}

func TestCompareImprovement(t *testing.T) {
	base := withCheck(offlineBaseline(), agentInstructions, model.StatusFail, 0)

	got := baseline.Compare(base, offlineBaseline())

	want := []baseline.Change{{ID: agentInstructions, Before: 0, After: 1}}
	if !slices.Equal(got.Improvements, want) {
		t.Errorf("improvements = %+v, want %+v", got.Improvements, want)
	}
	if got.Regressed() {
		t.Errorf("Regressed() = true, want false")
	}
}

func TestCompareMetricImprovement(t *testing.T) {
	base := withMetric(offlineBaseline(), boundaries, "untaggedProjects", model.LowerIsBetter(14))
	current := withMetric(offlineBaseline(), boundaries, "untaggedProjects", model.LowerIsBetter(13))

	got := baseline.Compare(base, current)

	want := []baseline.MetricChange{{ID: boundaries, Metric: "untaggedProjects", Better: model.BetterLower, Before: 14, After: 13}}
	if !slices.Equal(got.MetricImprovements, want) {
		t.Errorf("metric improvements = %+v, want %+v", got.MetricImprovements, want)
	}
	if got.Regressed() {
		t.Errorf("Regressed() = true, want false")
	}
}

func TestMarkdownListsNoLongerScored(t *testing.T) {
	current := offlineBaseline()
	current.Checks[agentInstructions] = baseline.Check{Status: model.StatusSkip}
	delete(current.Checks, "typescript-node/escape-hatch-count")

	got := string(baseline.Compare(offlineBaseline(), current).Markdown())

	assertContains(t, got, "| `core/agent-instructions-present` | 1.00 | no longer scored (status skip) |\n")
	assertContains(t, got, "| `typescript-node/escape-hatch-count` | 0.94 | no longer scored (not in the audit) |\n")
}

func TestMarkdownListsMetricRegressions(t *testing.T) {
	base := withMetric(offlineBaseline(), boundaries, "untaggedProjects", model.LowerIsBetter(14))
	current := withMetric(offlineBaseline(), boundaries, "untaggedProjects", model.LowerIsBetter(15))

	got := string(baseline.Compare(base, current).Markdown())

	assertContains(t, got, "| `"+boundaries+"` metric `untaggedProjects` (lower is better) | 14 | 15 |\n")
}

func TestMarkdownNotesDisabledAndNewChecks(t *testing.T) {
	current := withCheck(offlineBaseline(), boundaries, model.StatusFail, 0)
	current.Checks[agentInstructions] = baseline.Check{Status: report.StatusDisabled}

	got := string(baseline.Compare(offlineBaseline(), current).Markdown())

	assertContains(t, got, "No check went down since the baseline.\n")
	assertContains(t, got, "## Notes\n\n- `"+agentInstructions+"`: disabled since baseline\n- `"+boundaries+"`: new check, not in the baseline\n")
}

func TestMarkdownWithoutNotes(t *testing.T) {
	got := string(baseline.Compare(offlineBaseline(), offlineBaseline()).Markdown())

	if strings.Contains(got, "## Notes") {
		t.Errorf("Markdown =\n%s\nwant no notes section", got)
	}
}

func TestMarkdownNotesNextToRegressions(t *testing.T) {
	current := withCheck(offlineBaseline(), "typescript-node/escape-hatch-count", model.StatusWarn, 0.5)
	current.Checks[agentInstructions] = baseline.Check{Status: report.StatusDisabled}

	got := string(baseline.Compare(offlineBaseline(), current).Markdown())

	assertContains(t, got, "| 0.94 | 0.50 |\n\n## Notes\n\n- `"+agentInstructions+"`: disabled since baseline\n")
}

const suggestUpdate = "Record them with `ai-setup baseline --update <repo>` so the ratchet holds the new scores.\n"

func TestMarkdownImprovementsSuggestUpdate(t *testing.T) {
	base := withCheck(offlineBaseline(), agentInstructions, model.StatusFail, 0)

	got := string(baseline.Compare(base, offlineBaseline()).Markdown())

	assertContains(t, got, "No check went down since the baseline.\n\n## Improvements\n\n| Check | Before | After |\n| --- | --- | --- |\n| `"+agentInstructions+"` | 0.00 | 1.00 |\n\n"+suggestUpdate)
}

func TestMarkdownWithoutImprovementsSuggestsNothing(t *testing.T) {
	got := string(baseline.Compare(offlineBaseline(), offlineBaseline()).Markdown())

	for _, unwanted := range []string{"## Improvements", "baseline --update"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("Markdown =\n%s\nwant no %q", got, unwanted)
		}
	}
}

func TestMarkdownMetricImprovementSuggestsUpdate(t *testing.T) {
	base := withMetric(offlineBaseline(), boundaries, "untaggedProjects", model.LowerIsBetter(14))
	current := withMetric(offlineBaseline(), boundaries, "untaggedProjects", model.LowerIsBetter(13))

	got := string(baseline.Compare(base, current).Markdown())

	assertContains(t, got, "| `"+boundaries+"` metric `untaggedProjects` (lower is better) | 14 | 13 |\n\n"+suggestUpdate)
}

func TestMarkdownRegressionSuggestsNoUpdate(t *testing.T) {
	base := withCheck(offlineBaseline(), agentInstructions, model.StatusFail, 0)
	current := withCheck(offlineBaseline(), "typescript-node/escape-hatch-count", model.StatusWarn, 0.5)

	got := string(baseline.Compare(base, current).Markdown())

	if strings.Contains(got, "baseline --update") {
		t.Errorf("Markdown =\n%s\nwant no baseline --update while a check went down", got)
	}
}
