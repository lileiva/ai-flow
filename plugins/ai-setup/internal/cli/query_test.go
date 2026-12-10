package cli_test

import (
	"path/filepath"
	"testing"
)

func assertQuery(t *testing.T, got result, wantStdout string, wantExit int) {
	t.Helper()
	if got.stdout != wantStdout {
		t.Errorf("stdout = %q, want %q", got.stdout, wantStdout)
	}
	if got.exit != wantExit {
		t.Errorf("exit = %d, want %d (stderr: %s)", got.exit, wantExit, got.stderr)
	}
}

func TestQueryNested(t *testing.T) {
	file := writeFile(t, "doc.json", `{"a":{"b":3}}`)

	assertQuery(t, run(t, "query", ".a.b", file), "3\n", 0)
}

const queryUsage = "usage: ai-setup query <expr> <file|->"

func TestQueryRootDot(t *testing.T) {
	file := writeFile(t, "doc.json", "{ \"b\": 1, \"a\": [true] }\n")

	assertQuery(t, run(t, "query", ".", file), "{\"a\":[true],\"b\":1}\n", 0)
}

func TestQueryIndex(t *testing.T) {
	file := writeFile(t, "ci.yml", "on:\n  push:\n    branches: [main]\n")

	assertQuery(t, run(t, "query", ".on.push.branches[0]", file), "\"main\"\n", 0)
}

func TestQueryBracketKey(t *testing.T) {
	file := writeFile(t, "doc.json", `{"a-b":2}`)

	assertQuery(t, run(t, "query", `["a-b"]`, file), "2\n", 0)
}

func TestQueryMissingPrintsNullExits3(t *testing.T) {
	file := writeFile(t, "doc.json", `{"a":{"b":3}}`)

	got := run(t, "query", ".a.c", file)

	assertQuery(t, got, "null\n", 3)
	if got.stderr != "" {
		t.Errorf("stderr = %q, want empty", got.stderr)
	}
}

func TestQueryNullValueExits0(t *testing.T) {
	file := writeFile(t, "doc.json", `{"a":null}`)

	assertQuery(t, run(t, "query", ".a", file), "null\n", 0)
}

func TestQueryInvalidExprExits2(t *testing.T) {
	file := writeFile(t, "doc.json", `{"a":1}`)

	assertExit2(t, run(t, "query", ".a..b", file), `invalid query expression ".a..b"`)
}

func TestQueryInvalidExprWinsOverMissingFile(t *testing.T) {
	assertExit2(t, run(t, "query", "a", "missing.json"), `invalid query expression "a"`)
}

func TestQueryUnparseableInputExits2(t *testing.T) {
	file := writeFile(t, "doc.json", `{"a":`)

	assertExit2(t, run(t, "query", ".a", file), "doc.json: json:")
}

func TestQueryYAMLByExtension(t *testing.T) {
	file := writeFile(t, "map.yaml", "pages:\n  - name: home\n")

	assertQuery(t, run(t, "query", ".pages[0].name", file), "\"home\"\n", 0)
}

func TestQueryUnknownExtensionTriesJSONThenYAML(t *testing.T) {
	jsonFile := writeFile(t, "doc.txt", `{"n":1.50}`)
	yamlFile := writeFile(t, "map.txt", "a: [x]\n")

	assertQuery(t, run(t, "query", ".n", jsonFile), "1.50\n", 0)
	assertQuery(t, run(t, "query", ".a[0]", yamlFile), "\"x\"\n", 0)
}

func TestQueryStdinDash(t *testing.T) {
	got := runWithStdin(t, "a: 1\n", "query", ".a", "-")

	assertQuery(t, got, "1\n", 0)
}

func TestQueryMissingFileExits2(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")

	assertExit2(t, run(t, "query", ".a", missing), "missing.json")
}

func TestQueryWrongArgCountExits2WithUsage(t *testing.T) {
	for name, args := range map[string][]string{
		"no args":    {"query"},
		"no file":    {"query", ".a"},
		"extra args": {"query", ".a", "a.json", "b.json"},
	} {
		t.Run(name, func(t *testing.T) {
			assertExit2(t, run(t, args...), queryUsage)
		})
	}
}
