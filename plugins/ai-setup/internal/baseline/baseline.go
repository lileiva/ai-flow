// Package baseline holds .ai-setup/baseline.json, the offline scores the
// ratchet compares a new audit against.
package baseline

import (
	"encoding/json"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

// Baseline is a baseline.v1 document. It has no timestamp and its maps
// encode with sorted keys, so the same audit always gives the same bytes.
type Baseline struct {
	SchemaVersion int              `json:"schemaVersion"`
	Generator     report.Generator `json:"generator"`
	// Packs maps each detected pack to its version.
	Packs  map[string]string            `json:"packs"`
	Mode   report.Mode                  `json:"mode"`
	Total  *json.Number                 `json:"total"`
	Layers map[model.Layer]*json.Number `json:"layers"`
	Checks map[string]Check             `json:"checks"`
	// extended holds the checks the audit marks as needing the network or
	// gh. A baseline never scores them, but an older or hand-edited one
	// might, and the ratchet must still leave them out.
	extended map[string]bool
}

// Check is a check's offline outcome. Score is exact, never rounded, so a
// single extra finding lowers it.
type Check struct {
	Status  model.Status                  `json:"status"`
	Score   *float64                      `json:"score"`
	Metrics map[string]checkresult.Metric `json:"metrics,omitempty"`
}

// FromReport takes the baseline of an audit report from its offline part
// only, so a report of either mode gives the same baseline.
func FromReport(r report.Report) Baseline {
	b := Baseline{
		SchemaVersion: 1,
		Generator:     r.Generator,
		Packs:         map[string]string{},
		Mode:          report.ModeOffline,
		Total:         r.Score.Offline.Total,
		Layers:        map[model.Layer]*json.Number{},
		Checks:        map[string]Check{},
		extended:      map[string]bool{},
	}
	for _, p := range r.Packs {
		if p.Detected {
			b.Packs[p.Name] = p.Version
		}
	}
	for _, l := range r.Layers {
		b.Layers[l.ID] = l.Offline.Score
	}
	for _, c := range r.Checks {
		if c.Offline {
			b.Checks[c.ID] = Check{Status: c.Status, Score: c.Score, Metrics: c.Metrics}
		} else {
			b.extended[c.ID] = true
		}
	}
	return b
}

// Encode returns b in ai-setup's canonical JSON form.
func (b Baseline) Encode() []byte {
	return jsonx.Marshal(b)
}

// Parse decodes a baseline.v1 document, rejecting any document the schema
// rejects, an unknown schemaVersion included.
func Parse(doc []byte) (Baseline, error) {
	if err := contracts.Validate(contracts.BaselineV1, doc); err != nil {
		return Baseline{}, err
	}
	var b Baseline
	// The schema has already checked every field's type, so decoding
	// cannot fail.
	_ = json.Unmarshal(doc, &b)
	return b, nil
}
