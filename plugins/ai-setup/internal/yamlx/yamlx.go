// Package yamlx decodes single-document YAML into nodes that keep line numbers.
package yamlx

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

var errEmpty = errors.New("yaml: empty document")

// Decode parses src as exactly one YAML document and returns its root node.
// Errors from the YAML parser carry the offending line ("yaml: line N: ...").
func Decode(src []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(src))
	var doc yaml.Node
	if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
		return nil, errEmpty
	} else if err != nil {
		return nil, err
	}
	if err := rejectFurtherDocuments(dec); err != nil {
		return nil, err
	}
	return doc.Content[0], nil
}

func rejectFurtherDocuments(dec *yaml.Decoder) error {
	var extra yaml.Node
	err := dec.Decode(&extra)
	switch {
	case errors.Is(err, io.EOF):
		return nil
	case err != nil:
		return err
	default:
		return fmt.Errorf("yaml: line %d: multiple documents are not supported", extra.Line)
	}
}
