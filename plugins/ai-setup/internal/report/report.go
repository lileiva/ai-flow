// Package report holds the audit report that ai-setup writes.
package report

import (
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// Report is the audit report document.
type Report struct {
	SchemaVersion int     `json:"schemaVersion"`
	Checks        []Check `json:"checks"`
}

// Check is one check's entry: its id plus the check-result fields.
type Check struct {
	ID       string                        `json:"id"`
	Status   model.Status                  `json:"status"`
	Score    *float64                      `json:"score"`
	Summary  string                        `json:"summary"`
	Evidence []checkresult.Evidence        `json:"evidence"`
	Metrics  map[string]checkresult.Metric `json:"metrics,omitempty"`
	Recipe   string                        `json:"recipe,omitempty"`
}

func New() Report {
	return Report{SchemaVersion: 1, Checks: []Check{}}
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
