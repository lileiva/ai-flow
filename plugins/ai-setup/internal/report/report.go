// Package report holds the audit report that ai-setup writes.
package report

import (
	"cmp"
	"encoding/json"
	"slices"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/scoring"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/version"
)

// Report is the audit report document, report.v1.
type Report struct {
	SchemaVersion int       `json:"schemaVersion"`
	Generator     Generator `json:"generator"`
	GeneratedAt   string    `json:"generatedAt"`
	Repo          Repo      `json:"repo"`
	Mode          Mode      `json:"mode"`
	Packs         []Pack    `json:"packs"`
	Layers        []Layer   `json:"layers"`
	Checks        []Check   `json:"checks"`
	Score         Score     `json:"score"`
	Warnings      []string  `json:"warnings"`
}

type Generator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Repo identifies the audited commit when its head is known.
type Repo struct {
	Head string `json:"head,omitempty"`
}

// Mode says whether the audit ran only offline checks or also the checks
// that need the network.
type Mode string

const (
	ModeOffline  Mode = "offline"
	ModeExtended Mode = "extended"
)

// Pack is a loaded pack and whether it applies to the audited repo.
type Pack struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Detected bool   `json:"detected"`
	Source   string `json:"source"`
}

// Layer is one layer's weight, scores and the ids of its reported checks.
type Layer struct {
	ID       model.Layer `json:"id"`
	Weight   int         `json:"weight"`
	Offline  LayerScore  `json:"offline"`
	Extended *LayerScore `json:"extended"`
	Checks   []string    `json:"checks"`
}

// LayerScore is a layer score with two decimals; nil means no check counted
// in the layer.
type LayerScore struct {
	Score   *json.Number `json:"score"`
	Covered bool         `json:"covered"`
}

// Score is the total and layer coverage of the offline checks and, in
// extended mode, of every available check.
type Score struct {
	Offline  Total  `json:"offline"`
	Extended *Total `json:"extended"`
}

// Total is a total out of 10 with two decimals; nil means no layer is
// covered, which encodes as null rather than 0.
type Total struct {
	Total    *json.Number `json:"total"`
	Coverage Coverage     `json:"coverage"`
}

type Coverage struct {
	Covered int `json:"covered"`
	Of      int `json:"of"`
}

// StatusDisabled marks a check the config turned off. Only the report uses
// it: a disabled check never runs, so no check can return it.
const StatusDisabled model.Status = "disabled"

// Entry places a check in the report: its pack, its layer, the weight it
// scores with after the config overrides, and whether it runs offline.
type Entry struct {
	ID      string      `json:"id"`
	Pack    string      `json:"pack"`
	Layer   model.Layer `json:"layer"`
	Weight  int         `json:"weight"`
	Offline bool        `json:"offline"`
}

// Check is one check's entry plus its check-result fields.
type Check struct {
	Entry
	Status   model.Status                  `json:"status"`
	Score    *float64                      `json:"score"`
	Summary  string                        `json:"summary"`
	Evidence []checkresult.Evidence        `json:"evidence"`
	Metrics  map[string]checkresult.Metric `json:"metrics,omitempty"`
	Recipe   string                        `json:"recipe,omitempty"`
	// Justification says why the check is disabled; only disabled checks
	// carry one.
	Justification string `json:"justification,omitempty"`
}

// generatedAtLayout is RFC 3339 in UTC without fractional seconds.
const generatedAtLayout = "2006-01-02T15:04:05Z"

// New starts the report of an audit run in mode at generatedAt.
func New(mode Mode, generatedAt time.Time) Report {
	return Report{
		SchemaVersion: 1,
		Generator:     Generator{Name: "ai-setup", Version: version.Version},
		GeneratedAt:   generatedAt.UTC().Format(generatedAtLayout),
		Mode:          mode,
		Packs:         []Pack{},
		Checks:        []Check{},
		Warnings:      []string{},
	}
}

func NewCheck(e Entry, r model.Result) Check {
	doc := checkresult.New(r)
	return Check{
		Entry:    e,
		Status:   doc.Status,
		Score:    doc.Score,
		Summary:  doc.Summary,
		Evidence: doc.Evidence,
		Metrics:  doc.Metrics,
		Recipe:   doc.Recipe,
	}
}

// DisabledCheck is the entry of a check that the config disables for
// justification.
func DisabledCheck(e Entry, justification string) Check {
	return Check{
		Entry:         e,
		Status:        StatusDisabled,
		Evidence:      []checkresult.Evidence{},
		Justification: justification,
	}
}

// Finish puts packs, checks and warnings in a stable order and scores the
// layers. Check weights are taken as already overridden by the config;
// layerWeights are the configured layer weights. The offline score counts
// only the checks that run offline, so it is the same in both modes; the
// extended score, computed only in extended mode, counts every check.
func (r *Report) Finish(layerWeights map[model.Layer]int) {
	slices.SortFunc(r.Packs, func(a, b Pack) int { return cmp.Compare(a.Name, b.Name) })
	slices.SortFunc(r.Checks, func(a, b Check) int { return cmp.Compare(a.ID, b.ID) })
	slices.Sort(r.Warnings)
	weights := scoring.Weights{Layers: layerWeights}
	offline := scoring.Compute(r.scored(func(c Check) bool { return c.Offline }), weights)
	r.Layers = r.layers(offline)
	r.Score.Offline = total(offline)
	if r.Mode != ModeExtended {
		return
	}
	extended := scoring.Compute(r.scored(func(Check) bool { return true }), weights)
	for i, l := range extended.Layers {
		s := layerScore(l)
		r.Layers[i].Extended = &s
	}
	t := total(extended)
	r.Score.Extended = &t
}

// scored returns the checks that count in a score as scoring inputs.
func (r *Report) scored(counts func(Check) bool) []scoring.Scored {
	scored := make([]scoring.Scored, 0, len(r.Checks))
	for _, c := range r.Checks {
		if !counts(c) {
			continue
		}
		scored = append(scored, scoring.Scored{
			ID:       c.ID,
			Layer:    c.Layer,
			Weight:   c.Weight,
			Status:   c.Status,
			Score:    c.Score,
			Disabled: c.Status == StatusDisabled,
		})
	}
	return scored
}

func (r *Report) layers(s scoring.Scores) []Layer {
	layers := make([]Layer, 0, len(s.Layers))
	for _, l := range s.Layers {
		ids := []string{}
		for _, c := range r.Checks {
			if c.Layer == l.ID {
				ids = append(ids, c.ID)
			}
		}
		layers = append(layers, Layer{
			ID:      l.ID,
			Weight:  l.Weight,
			Offline: layerScore(l),
			Checks:  ids,
		})
	}
	return layers
}

func layerScore(l scoring.LayerScore) LayerScore {
	return LayerScore{Score: fixed2(l.Score), Covered: l.Score != nil}
}

func total(s scoring.Scores) Total {
	return Total{
		Total:    fixed2(s.Total),
		Coverage: Coverage{Covered: s.Coverage.Covered, Of: s.Coverage.Of},
	}
}

func fixed2(v *float64) *json.Number {
	if v == nil {
		return nil
	}
	n := jsonx.Fixed2(*v)
	return &n
}
