package report

import (
	"encoding/json"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
)

// Parse decodes a report.v1 document, rejecting any document the schema
// rejects, an unknown schemaVersion included.
func Parse(doc []byte) (Report, error) {
	if err := contracts.Validate(contracts.ReportV1, doc); err != nil {
		return Report{}, err
	}
	var r Report
	// The schema has already checked every field's type, so decoding
	// cannot fail.
	_ = json.Unmarshal(doc, &r)
	return r, nil
}
