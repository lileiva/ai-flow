package runner

import (
	"encoding/json"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// decode turns a check's stdout into a Result. Output that is not one
// document valid against check-result.v1 becomes an error result.
func decode(stdout []byte) model.Result {
	if err := contracts.Validate(contracts.CheckResultV1, stdout); err != nil {
		return model.Error("contract violation: " + err.Error())
	}
	var doc checkresult.Doc
	// The schema accepted the document, so its fields match Doc's types and
	// unmarshalling cannot fail.
	_ = json.Unmarshal(stdout, &doc)
	return doc.Result()
}
