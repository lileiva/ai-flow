// Package scoring turns check results into layer scores.
package scoring

import (
	"cmp"
	"slices"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// Scored is one check's result as scoring sees it. Weight is the manifest
// weight; a disabled check never scores, whatever its status.
type Scored struct {
	ID       string
	Layer    model.Layer
	Weight   int
	Status   model.Status
	Score    *float64
	Disabled bool
}

// Weights are the configured weight overrides. A check weight replaces the
// manifest weight; 0 leaves the check out of its layer.
type Weights struct {
	Checks map[string]int
}

func (w Weights) check(c Scored) int {
	if weight, ok := w.Checks[c.ID]; ok {
		return weight
	}
	return c.Weight
}

// Scores holds every layer in canonical order and how many are covered.
type Scores struct {
	Layers   []LayerScore
	Coverage Coverage
}

type Coverage struct {
	Covered int
	Of      int
}

// LayerScore is a layer's weighted mean; a nil Score means no check counted
// in the layer, so it is uncovered.
type LayerScore struct {
	ID    model.Layer
	Score *float64
}

// Compute scores each layer as the weighted mean of its pass, warn, fail
// and error checks. Checks are summed in id order and every product is
// converted explicitly, so no fused multiply-add can make the result differ
// between platforms.
func Compute(checks []Scored, w Weights) Scores {
	byID := slices.SortedFunc(slices.Values(checks), func(a, b Scored) int {
		return cmp.Compare(a.ID, b.ID)
	})
	layers := model.Layers()
	s := Scores{Coverage: Coverage{Of: len(layers)}}
	for _, layer := range layers {
		var sum float64
		var total int
		for _, c := range byID {
			if c.Layer != layer || !counts(c) {
				continue
			}
			weight := w.check(c)
			sum += float64(float64(weight) * value(c))
			total += weight
		}
		ls := LayerScore{ID: layer}
		if total > 0 {
			score := sum / float64(total)
			ls.Score = &score
			s.Coverage.Covered++
		}
		s.Layers = append(s.Layers, ls)
	}
	return s
}

func counts(c Scored) bool {
	if c.Disabled {
		return false
	}
	switch c.Status {
	case model.StatusPass, model.StatusWarn, model.StatusFail, model.StatusError:
		return true
	}
	return false
}

// value is the check's score, with an error scoring 0 so that a broken
// check lowers its layer instead of hiding from it.
func value(c Scored) float64 {
	if c.Status == model.StatusError {
		return 0
	}
	return *c.Score
}
