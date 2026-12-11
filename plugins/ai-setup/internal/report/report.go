// Package report holds the audit report that ai-setup writes.
package report

import (
	"encoding/json"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/scoring"
)

// Report is the audit report document.
type Report struct {
	SchemaVersion int      `json:"schemaVersion"`
	Checks        []Check  `json:"checks"`
	Score         Score    `json:"score"`
	Warnings      []string `json:"warnings"`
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

// NewTotal is the report form of scores.
func NewTotal(s scoring.Scores) Total {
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

// StatusDisabled marks a check the config turned off. Only the report uses
// it: a disabled check never runs, so no check can return it.
const StatusDisabled model.Status = "disabled"

// Check is one check's entry: its id plus the check-result fields.
type Check struct {
	ID       string                        `json:"id"`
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

func New() Report {
	return Report{SchemaVersion: 1, Checks: []Check{}, Warnings: []string{}}
}

func NewCheck(id string, r model.Result) Check {
	doc := checkresult.New(r)
	return Check{
		ID:       id,
		Status:   doc.Status,
		Score:    doc.Score,
		Summary:  doc.Summary,
		Evidence: doc.Evidence,
		Metrics:  doc.Metrics,
		Recipe:   doc.Recipe,
	}
}

// DisabledCheck is the entry of check id, which the config disables for
// justification.
func DisabledCheck(id, justification string) Check {
	return Check{
		ID:            id,
		Status:        StatusDisabled,
		Evidence:      []checkresult.Evidence{},
		Justification: justification,
	}
}
