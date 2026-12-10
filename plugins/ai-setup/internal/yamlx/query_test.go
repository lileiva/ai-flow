package yamlx_test

import (
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/yamlx"
)

func lookup(t *testing.T, name, src, expr string) (string, bool) {
	t.Helper()
	doc, err := yamlx.ParseDocument(name, []byte(src))
	if err != nil {
		t.Fatalf("ParseDocument(%q, %q) error = %v, want nil", name, src, err)
	}
	path, err := yamlx.ParsePath(expr)
	if err != nil {
		t.Fatalf("ParsePath(%q) error = %v, want nil", expr, err)
	}
	v, found := path.Lookup(doc)
	return string(yamlx.CompactJSON(v)), found
}

func assertFound(t *testing.T, name, src, expr, want string) {
	t.Helper()
	got, found := lookup(t, name, src, expr)
	if !found {
		t.Fatalf("Lookup(%q) on %q found = false, want true", expr, src)
	}
	if got != want {
		t.Errorf("Lookup(%q) on %q = %q, want %q", expr, src, got, want)
	}
}

func assertMissing(t *testing.T, name, src, expr string) {
	t.Helper()
	got, found := lookup(t, name, src, expr)
	if found {
		t.Errorf("Lookup(%q) on %q = %q, found = true, want missing", expr, src, got)
	}
	if got != "null\n" {
		t.Errorf("Lookup(%q) on %q value = %q, want %q", expr, src, got, "null\n")
	}
}

func TestQueryNestedKeys(t *testing.T) {
	assertFound(t, "d.json", `{"a":{"b":3}}`, ".a.b", "3\n")
}

func TestQueryRootDotReturnsWholeDocumentCompact(t *testing.T) {
	assertFound(t, "d.json", "{ \"b\": [1, 2],\n \"a\": \"<x>\" }", ".", "{\"a\":\"<x>\",\"b\":[1,2]}\n")
}

func TestQueryIndex(t *testing.T) {
	assertFound(t, "w.yml", "on:\n  push:\n    branches: [main, dev]\n", ".on.push.branches[1]", "\"dev\"\n")
	assertFound(t, "d.json", `[[1,2],[3]]`, "[1][0]", "3\n")
}

func TestQueryBracketKey(t *testing.T) {
	assertFound(t, "d.json", `{"a-b":{"c d":true}}`, `["a-b"]["c d"]`, "true\n")
	assertFound(t, "d.json", `{"a\"b":1}`, `["a\"b"]`, "1\n")
	assertFound(t, "d.json", `{"x":{"1":"one"}}`, `.x["1"]`, "\"one\"\n")
}

func TestQueryKeysAllowUnderscoreAndDigits(t *testing.T) {
	assertFound(t, "d.json", `{"_a1":{"B_2":0}}`, "._a1.B_2", "0\n")
}

func TestQueryJSONNumbersKeepTheirText(t *testing.T) {
	assertFound(t, "d.json", `{"n":1.50,"big":12345678901234567890}`, ".", "{\"big\":12345678901234567890,\"n\":1.50}\n")
}

func TestQueryNullValueIsFound(t *testing.T) {
	assertFound(t, "d.json", `{"a":null}`, ".a", "null\n")
}

func TestQueryMissingPaths(t *testing.T) {
	for _, tc := range []struct{ src, expr string }{
		{`{"a":{"b":3}}`, ".a.c"},
		{`{"a":[1]}`, ".a[1]"},
		{`{"a":[1]}`, ".a.b"},
		{`{"a":{"0":1}}`, ".a[0]"},
		{`{"a":3}`, ".a.b"},
		{`"s"`, "[0]"},
	} {
		assertMissing(t, "d.json", tc.src, tc.expr)
	}
}

func TestParsePathRejectsInvalidExpressions(t *testing.T) {
	for _, expr := range []string{
		"",
		"a",
		"..a",
		".a.",
		".a..b",
		".a-b",
		".1a",
		".[0]",
		"[",
		"[]",
		"[-1]",
		"[01]",
		"[1",
		"[x]",
		`["a"`,
		`["a]`,
		`["a\q"]`,
		"[99999999999999999999]",
		".a b",
	} {
		if _, err := yamlx.ParsePath(expr); err == nil {
			t.Errorf("ParsePath(%q) error = nil, want error", expr)
		} else if !strings.Contains(err.Error(), "invalid query expression") {
			t.Errorf("ParsePath(%q) error = %q, want it to contain %q", expr, err, "invalid query expression")
		}
	}
}

func TestParseDocumentYAMLByExtension(t *testing.T) {
	for _, name := range []string{"w.yml", "w.yaml", "W.YML"} {
		assertFound(t, name, "a:\n  - x\n", ".a[0]", "\"x\"\n")
	}
}

func TestParseDocumentJSONExtensionRejectsYAML(t *testing.T) {
	assertParseError(t, "d.json", "a: 1\n", "json:")
}

func TestParseDocumentJSONRejectsTrailingData(t *testing.T) {
	assertParseError(t, "d.json", `{"a":1} {"b":2}`, "json:")
	assertParseError(t, "d.json", `{"a":1}}`, "json:")
}

func TestParseDocumentJSONRejectsEmpty(t *testing.T) {
	assertParseError(t, "d.json", "", "json:")
}

func TestParseDocumentUnknownExtensionTriesJSONThenYAML(t *testing.T) {
	assertFound(t, "map", `{"n":1.50}`, ".n", "1.50\n")
	assertFound(t, "map.txt", "a: [1]\n", ".a[0]", "1\n")
}

func TestParseDocumentUnknownExtensionReportsYAMLError(t *testing.T) {
	assertParseError(t, "map.txt", "a: [\n", "yaml: line")
}

func assertParseError(t *testing.T, name, src, want string) {
	t.Helper()
	doc, err := yamlx.ParseDocument(name, []byte(src))
	if err == nil {
		t.Fatalf("ParseDocument(%q, %q) = %v, want error containing %q", name, src, doc, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("ParseDocument(%q, %q) error = %q, want it to contain %q", name, src, err, want)
	}
}
