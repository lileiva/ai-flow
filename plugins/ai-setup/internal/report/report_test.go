package report_test

import (
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

func TestNewCheckKeepsMetrics(t *testing.T) {
	r := model.Warn(0.5)
	r.Metrics = map[string]model.Metric{"count": model.LowerIsBetter(83)}

	got := report.NewCheck(report.Entry{ID: "typescript-node/escape-hatch-count"}, r).Metrics["count"]
	if got.Value != 83 || got.Better != model.BetterLower {
		t.Errorf("NewCheck(...).Metrics[\"count\"] = %+v, want value 83, better lower", got)
	}
}
