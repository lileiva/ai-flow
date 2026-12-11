// Package scoring turns check results into layer scores and a total.
package scoring

import (
	"cmp"
	"math"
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
// manifest weight; 0 leaves the check out of its layer. A layer weighs 1
// unless configured; 0 leaves the layer out of the total.
type Weights struct {
	Checks map[string]int
	Layers map[model.Layer]int
}

// Check is the weight check id scores with: the configured one, or else
// manifest, the weight its manifest declares.
func (w Weights) Check(id string, manifest int) int {
	if weight, ok := w.Checks[id]; ok {
		return weight
	}
	return manifest
}

func (w Weights) layer(id model.Layer) int {
	if weight, ok := w.Layers[id]; ok {
		return weight
	}
	return 1
}

// Scores holds every layer in canonical order, how many are covered and the
// total out of 10. A nil Total means no covered layer has a weight above 0.
type Scores struct {
	Layers   []LayerScore
	Coverage Coverage
	Total    *float64
}

type Coverage struct {
	Covered int
	Of      int
}

// LayerScore is a layer's weighted mean; a nil Score means no check counted
// in the layer, so it is uncovered.
type LayerScore struct {
	ID     model.Layer
	Weight int
	Score  *float64
}

// Compute scores each layer as the weighted mean of its pass, warn, fail
// and error checks, and the total as 10 times the weighted mean of the
// covered layers. Checks are summed in id order and every product is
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
		var weights int
		for _, c := range byID {
			if c.Layer != layer || !counts(c) {
				continue
			}
			weight := w.Check(c.ID, c.Weight)
			sum += float64(float64(weight) * value(c))
			weights += weight
		}
		ls := LayerScore{ID: layer, Weight: w.layer(layer)}
		if weights > 0 {
			score := sum / float64(weights)
			ls.Score = &score
			s.Coverage.Covered++
		}
		s.Layers = append(s.Layers, ls)
	}
	s.Total = total(s.Layers)
	return s
}

func total(layers []LayerScore) *float64 {
	var sum float64
	var weights int
	for _, l := range layers {
		if l.Score == nil {
			continue
		}
		sum += float64(float64(l.Weight) * *l.Score)
		weights += l.Weight
	}
	if weights == 0 {
		return nil
	}
	t := float64(10*sum) / float64(weights)
	return &t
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

// Cents is a total in whole hundredths, rounded exactly as jsonx.Fixed2 prints
// it, so the ratchet compares the same two decimals the report shows. The
// explicit conversion keeps the multiplication from fusing into an FMA.
func Cents(total float64) int64 {
	return int64(math.Round(float64(total * 100)))
}
