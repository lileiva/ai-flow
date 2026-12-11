// Package baseline holds .ai-setup/baseline.json, the offline scores the
// ratchet compares a new audit against.
package baseline

import (
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

// Baseline is a baseline.v1 document.
type Baseline struct {
	SchemaVersion int `json:"schemaVersion"`
}

// FromReport takes the baseline of an audit report.
func FromReport(r report.Report) Baseline {
	return Baseline{SchemaVersion: 1}
}

// Encode returns b in ai-setup's canonical JSON form.
func (b Baseline) Encode() []byte {
	return jsonx.Marshal(b)
}
