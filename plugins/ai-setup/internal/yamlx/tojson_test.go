package yamlx_test

import (
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/yamlx"
)

func assertToJSON(t *testing.T, src, want string) {
	t.Helper()
	got, err := yamlx.ToJSON([]byte(src))
	if err != nil {
		t.Fatalf("ToJSON(%q) error = %v, want nil", src, err)
	}
	if string(got) != want {
		t.Errorf("ToJSON(%q) = %q, want %q", src, got, want)
	}
}

func TestToJSONSortedCompact(t *testing.T) {
	assertToJSON(t, "a: [1,2]\n", "{\"a\":[1,2]}\n")
	assertToJSON(t, "b: x\na:\n  d: 1\n  c: 2\n", "{\"a\":{\"c\":2,\"d\":1},\"b\":\"x\"}\n")
}

func TestToJSONOnKeyStaysString(t *testing.T) {
	assertToJSON(t, "on: push\n", "{\"on\":\"push\"}\n")
}

func TestToJSONNonStringKeys(t *testing.T) {
	assertToJSON(t, "1: x\ntrue: y\n", "{\"1\":\"x\",\"true\":\"y\"}\n")
}

func assertToJSONError(t *testing.T, src, want string) {
	t.Helper()
	got, err := yamlx.ToJSON([]byte(src))
	if err == nil {
		t.Fatalf("ToJSON(%q) = %q, want error containing %q", src, got, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("ToJSON(%q) error = %q, want it to contain %q", src, err, want)
	}
}

func TestToJSONMultiDocErrors(t *testing.T) {
	assertToJSONError(t, "a: 1\n---\nb: 2\n", "yaml: line 2: multiple documents are not supported")
}

func TestToJSONKeepsHTMLCharacters(t *testing.T) {
	assertToJSON(t, "a: <b> & c\n", "{\"a\":\"<b> & c\"}\n")
}

func TestToJSONScalarTypes(t *testing.T) {
	assertToJSON(t,
		"s: '1'\ni: 3\nf: 1.5\nb: false\nn: ~\nd: 2024-01-01\n",
		"{\"b\":false,\"d\":\"2024-01-01\",\"f\":1.5,\"i\":3,\"n\":null,\"s\":\"1\"}\n")
}

func TestToJSONAliasesResolved(t *testing.T) {
	assertToJSON(t, "a: &x {0x1: y}\nb: *x\n", "{\"a\":{\"0x1\":\"y\"},\"b\":{\"0x1\":\"y\"}}\n")
}

func TestToJSONInvalidTagErrorsWithLine(t *testing.T) {
	assertToJSONError(t, "a: 1\nb: !!int x\n", "yaml: line 2:")
}

func TestToJSONInfinityErrorsWithLine(t *testing.T) {
	assertToJSONError(t, "a: 1\nb: .inf\n", "yaml: line 2: .inf is not representable in JSON")
}

func TestToJSONNonScalarKeyErrorsWithLine(t *testing.T) {
	assertToJSONError(t, "a: 1\n? [b]\n: x\n", "yaml: line 2: mapping key must be a scalar")
}

func TestToJSONDuplicateKeyErrorsWithLine(t *testing.T) {
	assertToJSONError(t, "a: 1\na: 2\n", "yaml: line 2: mapping key \"a\" already defined")
}

func TestToJSONAliasAsKeyUsesAnchoredText(t *testing.T) {
	assertToJSON(t, "a: &k x\n*k : y\n", "{\"a\":\"x\",\"x\":\"y\"}\n")
}

func TestToJSONErrorInsideSequenceReportsLine(t *testing.T) {
	assertToJSONError(t, "a:\n  - 1\n  - .nan\n", "yaml: line 3: .nan is not representable in JSON")
}
