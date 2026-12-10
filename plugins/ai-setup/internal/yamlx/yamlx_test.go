package yamlx_test

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/yamlx"
)

func TestDecodeReturnsRootMapping(t *testing.T) {
	root, err := yamlx.Decode([]byte("name: CI\non: push\n"))
	if err != nil {
		t.Fatalf("Decode error = %v, want nil", err)
	}
	if root == nil || root.Kind != yaml.MappingNode {
		t.Fatalf("root = %+v, want a mapping node", root)
	}
	if got := root.Content[2].Value; got != "on" {
		t.Errorf("second key = %q, want %q", got, "on")
	}
	if got := root.Content[2].Line; got != 2 {
		t.Errorf("second key line = %d, want 2", got)
	}
}

func TestDecodeMultiDocErrors(t *testing.T) {
	_, err := yamlx.Decode([]byte("a: 1\n---\nb: 2\n"))
	if err == nil {
		t.Fatal("Decode(two documents) error = nil, want error")
	}
	if got, want := err.Error(), "yaml: line 2: multiple documents are not supported"; got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
}

func TestDecodeBrokenSecondDocumentReportsItsLine(t *testing.T) {
	_, err := yamlx.Decode([]byte("a: 1\n---\nb: [\n"))
	if err == nil {
		t.Fatal("Decode error = nil, want error")
	}
	if got := err.Error(); !strings.HasPrefix(got, "yaml: line 3:") {
		t.Errorf("error = %q, want prefix %q", got, "yaml: line 3:")
	}
}

func TestDecodeEmptyDocumentErrors(t *testing.T) {
	for name, src := range map[string]string{"empty": "", "comment only": "# nothing here\n"} {
		t.Run(name, func(t *testing.T) {
			_, err := yamlx.Decode([]byte(src))
			if err == nil || err.Error() != "yaml: empty document" {
				t.Errorf("error = %v, want %q", err, "yaml: empty document")
			}
		})
	}
}

func TestDecodeInvalidYAMLReportsLine(t *testing.T) {
	_, err := yamlx.Decode([]byte("a: 1\nb: [\n"))
	if err == nil || !strings.HasPrefix(err.Error(), "yaml: line 2:") {
		t.Errorf("error = %v, want prefix %q", err, "yaml: line 2:")
	}
}
