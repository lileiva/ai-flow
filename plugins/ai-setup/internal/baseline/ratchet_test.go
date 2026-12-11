package baseline_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/baseline"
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
