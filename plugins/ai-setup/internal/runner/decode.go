package runner

import (
	"encoding/json"
	"regexp"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// decode turns a check's stdout into a Result. Output that is not one
// document valid against check-result.v1 is a contract violation.
func decode(stdout []byte) (model.Result, *runFailure) {
	if err := contracts.Validate(contracts.CheckResultV1, stdout); err != nil {
		return model.Result{}, violation(err.Error())
	}
	var doc checkresult.Doc
	// The schema accepted the document, so its fields match Doc's types and
	// unmarshalling cannot fail.
	_ = json.Unmarshal(stdout, &doc)
	return doc.Result(), nil
}

// schemaHeader is the validator's opening line, which only names the schema
// URL; the summary drops it to leave room for the failing locations.
var schemaHeader = regexp.MustCompile(`jsonschema validation failed with '[^']*'`)

func violation(reason string) *runFailure {
	detail := "contract violation: " + reason
	return &runFailure{summary: schemaHeader.ReplaceAllString(detail, "schema validation failed"), detail: detail}
}
