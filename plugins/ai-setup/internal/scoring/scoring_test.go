package scoring_test

import (
	"fmt"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/scoring"
)

func scored(id string, layer model.Layer, r model.Result) scoring.Scored {
	return scoring.Scored{ID: id, Layer: layer, Weight: 1, Status: r.Status, Score: r.Score}
}

func layerScore(t *testing.T, s scoring.Scores, layer model.Layer) *float64 {
	t.Helper()
	for _, l := range s.Layers {
		if l.ID == layer {
			return l.Score
		}
	}
	t.Fatalf("layer %s missing from scores %+v", layer, s.Layers)
	return nil
}

func assertLayer(t *testing.T, s scoring.Scores, layer model.Layer, want float64) {
	t.Helper()
	got := layerScore(t, s, layer)
	if got == nil {
		t.Fatalf("layer %s = <nil>, want %v", layer, want)
	}
	if *got != want {
		t.Errorf("layer %s = %v, want %v", layer, *got, want)
	}
}

func assertUncovered(t *testing.T, s scoring.Scores, layer model.Layer) {
	t.Helper()
	if got := layerScore(t, s, layer); got != nil {
		t.Errorf("layer %s = %v, want <nil> (uncovered)", layer, *got)
	}
}

func assertCoverage(t *testing.T, s scoring.Scores, covered int) {
	t.Helper()
	want := scoring.Coverage{Covered: covered, Of: 8}
	if s.Coverage != want {
		t.Errorf("coverage = %+v, want %+v", s.Coverage, want)
	}
}

func TestNoChecksAllUncovered(t *testing.T) {
	got := scoring.Compute(nil, scoring.Weights{})
	if len(got.Layers) != 8 {
		t.Fatalf("len(layers) = %d, want 8", len(got.Layers))
	}
	for i, layer := range model.Layers() {
		if got.Layers[i].ID != layer {
			t.Errorf("layers[%d] = %s, want %s (canonical order)", i, got.Layers[i].ID, layer)
		}
		assertUncovered(t, got, layer)
	}
	assertCoverage(t, got, 0)
}

func TestLayerEqualWeightsMean(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/pass", model.LayerCI, model.Pass()),
		scored("a/fail", model.LayerCI, model.Fail()),
	}, scoring.Weights{})
	assertLayer(t, got, model.LayerCI, 0.5)
}

func TestErrorCountsZero(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/pass", model.LayerQADeploy, model.Pass()),
		scored("a/broken", model.LayerQADeploy, model.Error("contract violation")),
		scored("b/broken", model.LayerAgentContext, model.Error("timeout after 1s")),
	}, scoring.Weights{})
	assertLayer(t, got, model.LayerQADeploy, 0.5)
	assertLayer(t, got, model.LayerAgentContext, 0)
	assertCoverage(t, got, 2)
}

func TestUnavailableAndDisabledExcluded(t *testing.T) {
	disabled := scored("a/disabled", model.LayerSecrets, model.Pass())
	disabled.Disabled = true
	onlyDisabled := scored("b/disabled", model.LayerCoverage, model.Fail())
	onlyDisabled.Disabled = true
	got := scoring.Compute([]scoring.Scored{
		scored("a/fail", model.LayerSecrets, model.Fail()),
		disabled,
		scored("a/needs-gh", model.LayerSecrets, model.Unavailable("missing requirement: gh")),
		onlyDisabled,
		scored("c/needs-gh", model.LayerProdProtection, model.Unavailable("missing requirement: gh")),
	}, scoring.Weights{})
	assertLayer(t, got, model.LayerSecrets, 0)
	assertUncovered(t, got, model.LayerCoverage)
	assertUncovered(t, got, model.LayerProdProtection)
	assertCoverage(t, got, 1)
}

func weighted(c scoring.Scored, weight int) scoring.Scored {
	c.Weight = weight
	return c
}

func TestCheckWeightsApplied(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		weighted(scored("a/pass", model.LayerCI, model.Pass()), 3),
		scored("a/fail", model.LayerCI, model.Fail()),
	}, scoring.Weights{})
	assertLayer(t, got, model.LayerCI, 0.75)
}

func TestConfigCheckWeightOverridesManifest(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/pass", model.LayerCI, model.Pass()),
		weighted(scored("a/fail", model.LayerCI, model.Fail()), 5),
	}, scoring.Weights{Checks: map[string]int{"a/pass": 3, "a/fail": 1}})
	assertLayer(t, got, model.LayerCI, 0.75)
}

func TestCheckWeightZeroExcluded(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/pass", model.LayerCI, model.Pass()),
		scored("a/fail", model.LayerCI, model.Fail()),
		scored("b/fail", model.LayerSecrets, model.Fail()),
	}, scoring.Weights{Checks: map[string]int{"a/fail": 0, "b/fail": 0}})
	assertLayer(t, got, model.LayerCI, 1)
	assertUncovered(t, got, model.LayerSecrets)
	assertCoverage(t, got, 1)
}

func TestCoverageSixOfEight(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/ci", model.LayerCI, model.Pass()),
		scored("a/ci-too", model.LayerCI, model.Fail()),
		scored("a/coverage", model.LayerCoverage, model.Warn(0.5)),
		scored("a/escapes", model.LayerEscapes, model.Fail()),
		scored("a/secrets", model.LayerSecrets, model.Skip("n/a")),
		scored("a/qa", model.LayerQADeploy, model.Error("boom")),
		scored("a/prod", model.LayerProdProtection, model.Pass()),
		scored("a/verify", model.LayerPostDeployVerify, model.Unavailable("missing requirement: gh")),
		scored("a/agent", model.LayerAgentContext, model.Pass()),
	}, scoring.Weights{})
	assertCoverage(t, got, 6)
}

func TestLayerSumsChecksInIDOrder(t *testing.T) {
	first, second, third := 0.3, 0.2, 0.1
	got := scoring.Compute([]scoring.Scored{
		scored("a/c", model.LayerEscapes, model.Warn(third)),
		scored("a/b", model.LayerEscapes, model.Warn(second)),
		scored("a/a", model.LayerEscapes, model.Warn(first)),
	}, scoring.Weights{})
	assertLayer(t, got, model.LayerEscapes, (first+second+third)/3)
}

func TestSkipOnlyLayerUncovered(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/skip", model.LayerSecrets, model.Skip("n/a")),
		scored("a/skip-too", model.LayerSecrets, model.Skip("n/a")),
		scored("a/pass", model.LayerCI, model.Pass()),
	}, scoring.Weights{})
	assertUncovered(t, got, model.LayerSecrets)
	assertLayer(t, got, model.LayerCI, 1)
	assertCoverage(t, got, 1)
}

func assertTotal(t *testing.T, s scoring.Scores, want float64) {
	t.Helper()
	if s.Total == nil {
		t.Fatalf("total = <nil>, want %.2f", want)
	}
	if *s.Total != want {
		t.Errorf("total = %v, want %v", *s.Total, want)
	}
}

func TestTotalEqualLayers(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/ci", model.LayerCI, model.Pass()),
		scored("a/coverage", model.LayerCoverage, model.Warn(0.5)),
		scored("a/escapes", model.LayerEscapes, model.Fail()),
		scored("a/secrets", model.LayerSecrets, model.Warn(0.5)),
	}, scoring.Weights{})
	assertTotal(t, got, 5)
}

func TestTotalNoCoverageNull(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/skip", model.LayerSecrets, model.Skip("n/a")),
		scored("a/needs-gh", model.LayerProdProtection, model.Unavailable("missing requirement: gh")),
	}, scoring.Weights{})
	if got.Total != nil {
		t.Errorf("total = %v, want <nil> (no layer covered)", *got.Total)
	}
}

func TestTotalLayerWeights(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/ci", model.LayerCI, model.Pass()),
		scored("a/secrets", model.LayerSecrets, model.Fail()),
	}, scoring.Weights{Layers: map[model.Layer]int{model.LayerCI: 3}})
	assertTotal(t, got, 7.5)
}

func TestLayerWeightZeroExcluded(t *testing.T) {
	checks := []scoring.Scored{
		scored("a/ci", model.LayerCI, model.Pass()),
		scored("a/secrets", model.LayerSecrets, model.Fail()),
	}
	got := scoring.Compute(checks, scoring.Weights{Layers: map[model.Layer]int{model.LayerSecrets: 0}})
	assertTotal(t, got, 10)
	assertLayer(t, got, model.LayerSecrets, 0)
	assertCoverage(t, got, 2)

	onlyZeroWeighted := scoring.Compute(checks, scoring.Weights{Layers: map[model.Layer]int{
		model.LayerCI: 0, model.LayerSecrets: 0,
	}})
	if onlyZeroWeighted.Total != nil {
		t.Errorf("total with every covered layer weighted 0 = %v, want <nil>", *onlyZeroWeighted.Total)
	}
}

func TestLayerWeightsReported(t *testing.T) {
	got := scoring.Compute(nil, scoring.Weights{Layers: map[model.Layer]int{
		model.LayerCI: 3, model.LayerSecrets: 0,
	}})
	want := map[model.Layer]int{model.LayerCI: 3, model.LayerSecrets: 0}
	for _, l := range got.Layers {
		w, configured := want[l.ID]
		if !configured {
			w = 1
		}
		if l.Weight != w {
			t.Errorf("layer %s weight = %d, want %d", l.ID, l.Weight, w)
		}
	}
}

func TestCheckScoreNotRounded(t *testing.T) {
	got := scoring.Compute([]scoring.Scored{
		scored("a/escapes", model.LayerEscapes, model.Warn(0.375)),
	}, scoring.Weights{})
	assertLayer(t, got, model.LayerEscapes, 0.375)
	if fixed := jsonx.Fixed2(*layerScore(t, got, model.LayerEscapes)); fixed != "0.38" {
		t.Errorf("layer escapes in JSON = %s, want 0.38", fixed)
	}
}

func TestTotalCents(t *testing.T) {
	for _, tc := range []struct {
		total float64
		want  int64
	}{
		{3.905, 391},
		{3.904, 390},
		{5, 500},
		{0, 0},
	} {
		if got := scoring.Cents(tc.total); got != tc.want {
			t.Errorf("Cents(%v) = %d, want %d", tc.total, got, tc.want)
		}
		if fixed, cents := jsonx.Fixed2(tc.total), scoring.Cents(tc.total); string(fixed) != fmt.Sprintf("%d.%02d", cents/100, cents%100) {
			t.Errorf("Cents(%v) = %d disagrees with Fixed2 = %s", tc.total, cents, fixed)
		}
	}
}
