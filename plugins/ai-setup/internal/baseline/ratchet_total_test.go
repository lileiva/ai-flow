package baseline_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/baseline"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// withTotal returns b with its offline total set to total, or to null for
// "".
func withTotal(b baseline.Baseline, total string) baseline.Baseline {
	b.Total = nil
	if total != "" {
		n := json.Number(total)
		b.Total = &n
	}
	return b
}

func TestBaselineNullTotalNoRegression(t *testing.T) {
	base := withTotal(offlineBaseline(), "")
	current := withTotal(offlineBaseline(), "5.00")

	got := baseline.Compare(base, current)

	if got.Regressed() {
		t.Errorf("Regressed() = true, want false: a baseline without a total has nothing to compare")
	}
}

func TestCompareTotalLostCoverageIsRegression(t *testing.T) {
	base := withTotal(offlineBaseline(), "5.00")
	current := withTotal(offlineBaseline(), "")

	got := baseline.Compare(base, current)

	if !got.Regressed() {
		t.Errorf("Regressed() = false, want true: the total went from 5.00 to no coverage")
	}
	assertContains(t, string(got.Markdown()), "| Offline total | 5.00 | no coverage |\n")
}

func TestTotalComparedInCents(t *testing.T) {
	base := withTotal(offlineBaseline(), "3.904")
	current := withTotal(offlineBaseline(), "3.896")

	got := baseline.Compare(base, current)

	if got.Regressed() {
		t.Errorf("Regressed() = true, want false: 3.904 and 3.896 are both 3.90 at the report's two decimals")
	}
}

// withThreshold compares base with current under threshold.
func withThreshold(base, current baseline.Baseline, threshold float64) baseline.Comparison {
	c := baseline.Compare(base, current)
	c.Threshold = &threshold
	return c
}

func TestThresholdComparedInCents(t *testing.T) {
	for name, tc := range map[string]struct {
		threshold float64
		want      bool
	}{
		"below":                          {4.21, true},
		"equal":                          {4.20, false},
		"equal at the report's decimals": {4.204, false},
	} {
		t.Run(name, func(t *testing.T) {
			b := withTotal(offlineBaseline(), "4.20")

			got := withThreshold(b, b, tc.threshold)

			if got.BelowThreshold() != tc.want || got.Fails() != tc.want {
				t.Errorf("total 4.20, threshold %v: BelowThreshold() = %t, Fails() = %t, want %t", tc.threshold, got.BelowThreshold(), got.Fails(), tc.want)
			}
		})
	}
}

func TestThresholdWithoutCoverageFails(t *testing.T) {
	uncovered := withTotal(offlineBaseline(), "")

	got := withThreshold(uncovered, uncovered, 5)

	if !got.Fails() {
		t.Errorf("Fails() = false, want true: a total without coverage cannot reach a threshold")
	}
	assertContains(t, string(got.Markdown()), "## Threshold\n\nThe offline total has no coverage, so it cannot reach the threshold 5.00.\n")
}

func TestMarkdownSameVersionHasNoWarnings(t *testing.T) {
	got := string(baseline.Compare(offlineBaseline(), offlineBaseline()).Markdown())

	if strings.Contains(got, "## Warnings") {
		t.Errorf("Markdown =\n%s\nwant no warnings when one ai-setup version wrote both", got)
	}
}

func TestCompareIgnoresExtendedChecks(t *testing.T) {
	const reviewers = "github-actions/prod-environment-reviewers"
	base := withCheck(offlineBaseline(), reviewers, model.StatusPass, 1)

	got := baseline.Compare(base, offlineBaseline())

	if len(got.Unscored) != 0 || got.Regressed() {
		t.Errorf("unscored = %+v, Regressed() = %t, want none: the audit marks %s extended, so it never counts", got.Unscored, got.Regressed(), reviewers)
	}
}
