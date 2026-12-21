package tsnode_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/tsnode"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

func escapeCheck(files map[string]string) model.Result {
	return tsnode.EscapeHatchCount(repo(files), model.Options{})
}

const cleanSource = `export function add(a: number, b: number): number {
  return a + b;
}
`

func TestEscapeHatchCount_ZeroEscapesPassScoreOne(t *testing.T) {
	got := escapeCheck(map[string]string{"package.json": `{"name":"app"}`, "src/add.ts": cleanSource})

	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusPass)
	}
	if got.Score == nil || *got.Score != 1 {
		t.Errorf("score = %v, want 1", got.Score)
	}
	if got.Metrics["count"] != model.LowerIsBetter(0) {
		t.Errorf("metrics count = %+v, want 0 lower is better", got.Metrics["count"])
	}
	if got.Summary != "" || len(got.Evidence) != 0 {
		t.Errorf("summary %q, evidence %v, want none", got.Summary, got.Evidence)
	}
}

const everyEscapeKind = `/* istanbul ignore next */
function a() {}
/* c8 ignore next */
function b() {}
/* v8 ignore next */
function c() {}
// eslint-disable-next-line no-console
console.log(a);
console.log(b); // eslint-disable-line no-console
/* eslint-disable */
// @ts-expect-error untyped
c(1);
// @ts-ignore
c(2);
`

func assertMetrics(t *testing.T, got model.Result, want map[string]int64) {
	t.Helper()
	if len(got.Metrics) != len(want) {
		t.Errorf("metrics = %+v, want exactly %v", got.Metrics, want)
	}
	for name, v := range want {
		if got.Metrics[name] != model.LowerIsBetter(v) {
			t.Errorf("metrics[%s] = %+v, want %d lower is better", name, got.Metrics[name], v)
		}
	}
}

func TestEscapeHatchCount_CountsByType(t *testing.T) {
	got := escapeCheck(map[string]string{
		"src/all.ts":    everyEscapeKind,
		"src/legacy.js": "// @ts-nocheck\nmodule.exports = {};\n",
	})

	if got.Status != model.StatusWarn {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusWarn)
	}
	assertMetrics(t, got, map[string]int64{
		"count":          9,
		"istanbulIgnore": 1,
		"c8Ignore":       1,
		"v8Ignore":       1,
		"eslintDisable":  3,
		"tsExpectError":  1,
		"tsIgnore":       1,
		"tsNocheck":      1,
	})
	if got.Summary != "9 escape hatches in source files" {
		t.Errorf("summary = %q, want %q", got.Summary, "9 escape hatches in source files")
	}
	wantKinds := []string{"1 istanbul ignore", "1 c8 ignore", "1 v8 ignore", "3 eslint-disable", "1 @ts-expect-error", "1 @ts-ignore", "1 @ts-nocheck"}
	if len(got.Evidence) < len(wantKinds) {
		t.Fatalf("evidence = %+v, want the count per kind first", got.Evidence)
	}
	for i, msg := range wantKinds {
		if ev := got.Evidence[i]; ev.Path != "." || ev.Line != 0 || ev.Message != msg {
			t.Errorf("evidence[%d] = %+v, want {. 0 %s}", i, ev, msg)
		}
	}
}

func sourceWithEscapes(n int) string {
	return strings.Repeat("// eslint-disable-next-line no-console\nconsole.log(1);\n", n)
}

func assertScore(t *testing.T, got model.Result, want float64) {
	t.Helper()
	if got.Status != model.StatusWarn || got.Score == nil {
		t.Fatalf("status %q score %v, want warn %v", got.Status, got.Score, want)
	}
	if *got.Score != want {
		t.Errorf("score = %v, want %v exactly", *got.Score, want)
	}
}

func TestEscapeHatchCount_ScoreFormula(t *testing.T) {
	assertScore(t, escapeCheck(map[string]string{"src/log.ts": sourceWithEscapes(50)}), 0.5)
	assertScore(t, escapeCheck(map[string]string{"src/log.ts": sourceWithEscapes(133)}), float64(50)/float64(183))
}

func TestEscapeHatchCount_ExcludesNodeModulesAndDist(t *testing.T) {
	got := escapeCheck(map[string]string{
		"src/add.ts":                  cleanSource,
		"node_modules/lib/index.js":   sourceWithEscapes(3),
		"dist/add.js":                 sourceWithEscapes(2),
		"packages/ui/dist/index.d.ts": "// @ts-nocheck\n",
	})

	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (evidence %v)", got.Status, model.StatusPass, got.Evidence)
	}
}

func TestEscapeHatchCount_IgnoresNonSourceExtensions(t *testing.T) {
	got := escapeCheck(map[string]string{
		"src/add.ts":        cleanSource,
		"README.md":         "Use `// eslint-disable-next-line` sparingly.\n",
		".eslintrc.json":    `{"rules":{"eslint-disable":"off"}}`,
		"scripts/tool.py":   "# istanbul ignore next\n",
		"src/add.ts.backup": sourceWithEscapes(1),
	})

	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (evidence %v)", got.Status, model.StatusPass, got.Evidence)
	}
}

func TestEscapeHatchCount_SkipsSourcesItCannotOpen(t *testing.T) {
	root := onDisk(t, map[string]string{"src/add.ts": cleanSource, ".env.ts": sourceWithEscapes(1)})
	outside := filepath.Join(t.TempDir(), "vendor.ts")
	if err := os.WriteFile(outside, []byte(sourceWithEscapes(1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "src", "linked.ts")); err != nil {
		t.Fatal(err)
	}

	got := tsnode.EscapeHatchCount(repofs.Open(root), model.Options{})

	if got.Status != model.StatusPass {
		t.Fatalf("got %+v, want pass: denied and escaping files are not read", got)
	}
}

func TestEscapeHatchCount_UnreadableDirectoryIsError(t *testing.T) {
	root := onDisk(t, map[string]string{"apps/api/main.ts": cleanSource})
	locked := filepath.Join(root, "apps")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	got := tsnode.EscapeHatchCount(repofs.Open(root), model.Options{})

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "apps") || strings.Contains(got.Summary, root) {
		t.Fatalf("got %+v, want error naming apps without the absolute path", got)
	}
}

func TestEscapeHatchCount_BrokenSourceLinkIsError(t *testing.T) {
	root := onDisk(t, map[string]string{"README.md": "# App\n"})
	if err := os.Symlink(filepath.Join(root, "gone.ts"), filepath.Join(root, "main.ts")); err != nil {
		t.Fatal(err)
	}

	got := tsnode.EscapeHatchCount(repofs.Open(root), model.Options{})

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "main.ts") || strings.Contains(got.Summary, root) {
		t.Fatalf("got %+v, want error naming main.ts without the absolute path", got)
	}
}

func TestEscapeHatchCount_HalfScoreAtOption(t *testing.T) {
	files := repo(map[string]string{"src/log.ts": sourceWithEscapes(10)})

	assertScore(t, tsnode.EscapeHatchCount(files, model.Options{"halfScoreAt": float64(10)}), 0.5)
	assertScore(t, tsnode.EscapeHatchCount(files, model.Options{"halfScoreAt": float64(1)}), float64(1)/float64(11))
}

func TestEscapeHatchCount_HalfScoreAtMustBeAPositiveInteger(t *testing.T) {
	files := repo(map[string]string{"src/log.ts": sourceWithEscapes(1)})
	for _, v := range []any{"50", float64(0), float64(-3), float64(12.5), float64(1000001)} {
		got := tsnode.EscapeHatchCount(files, model.Options{"halfScoreAt": v})

		if got.Status != model.StatusError || !strings.Contains(got.Summary, "option halfScoreAt") {
			t.Errorf("halfScoreAt %v: got %+v, want an error naming the option", v, got)
		}
	}
}

func TestEscapeHatchCount_ExcludeOptionSkipsMatchingPaths(t *testing.T) {
	files := repo(map[string]string{
		"src/add.ts":                    cleanSource,
		"src/generated/api.ts":          sourceWithEscapes(4),
		"tools/codegen/templates/x.ts":  sourceWithEscapes(1),
		"tools/codegen/templates/y.cjs": sourceWithEscapes(1),
	})

	got := tsnode.EscapeHatchCount(files, model.Options{"exclude": []any{"src/generated", "tools/*/templates"}})

	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (evidence %v)", got.Status, model.StatusPass, got.Evidence)
	}
}

func TestEscapeHatchCount_ExcludeOptionMustBeAListOfGlobs(t *testing.T) {
	files := repo(map[string]string{"src/add.ts": cleanSource})
	for _, v := range []any{"src/generated", []any{"src", float64(1)}, []any{"src/["}} {
		got := tsnode.EscapeHatchCount(files, model.Options{"exclude": v})

		if got.Status != model.StatusError || !strings.Contains(got.Summary, "exclude") {
			t.Errorf("exclude %v: got %+v, want an error naming the option", v, got)
		}
	}
}

func TestEscapeHatchCount_TopTenFilesOrdering(t *testing.T) {
	files := map[string]string{"src/clean.ts": cleanSource}
	for i, n := range []int{1, 3, 2, 3, 1, 1, 5, 1, 2, 1, 1, 4} {
		files[fmt.Sprintf("src/f%02d.ts", i)] = "import x from './x';\n" + sourceWithEscapes(n)
	}

	got := escapeCheck(files)

	want := []model.Evidence{
		{Path: ".", Message: "25 eslint-disable"},
		{Path: "src/f06.ts", Line: 2, Message: "5 escape hatches"},
		{Path: "src/f11.ts", Line: 2, Message: "4 escape hatches"},
		{Path: "src/f01.ts", Line: 2, Message: "3 escape hatches"},
		{Path: "src/f03.ts", Line: 2, Message: "3 escape hatches"},
		{Path: "src/f02.ts", Line: 2, Message: "2 escape hatches"},
		{Path: "src/f08.ts", Line: 2, Message: "2 escape hatches"},
		{Path: "src/f00.ts", Line: 2, Message: "1 escape hatch"},
		{Path: "src/f04.ts", Line: 2, Message: "1 escape hatch"},
		{Path: "src/f05.ts", Line: 2, Message: "1 escape hatch"},
		{Path: "src/f07.ts", Line: 2, Message: "1 escape hatch"},
	}
	if !slices.Equal(got.Evidence, want) {
		t.Errorf("evidence =\n%+v\nwant\n%+v", got.Evidence, want)
	}
}

func TestEscapeHatchCount_SingleEscapeSummary(t *testing.T) {
	got := escapeCheck(map[string]string{"src/log.ts": sourceWithEscapes(1)})

	if got.Summary != "1 escape hatch in source files" {
		t.Errorf("summary = %q, want %q", got.Summary, "1 escape hatch in source files")
	}
}

func TestEscapeHatchCount_StringLiteralsAreNotEscapes(t *testing.T) {
	got := escapeCheck(map[string]string{"src/required.test.ts": `const required = [
    "lib/platform/whatsapp",
    "v8 ignore",
    'c8 ignore next',
    "/* istanbul ignore next */",
    '// eslint-disable-next-line',
    "say \"// @ts-ignore\" twice",
    "SLAP",
];
const header = ` + "`/* eslint-disable */\n// v8 ignore next\n${required.map((r) => `/* c8 ignore ${r} */`).join(\"\\n\")}`" + `;
`})

	if got.Status != model.StatusPass {
		t.Fatalf("got %+v, want pass: directive text inside string and template literals is not an escape", got)
	}
}

func TestEscapeHatchCount_CountsEachDirectiveForm(t *testing.T) {
	for _, tc := range []struct {
		source string
		metric string
	}{
		{"/* v8 ignore next */\n", "v8Ignore"},
		{"// v8 ignore next\n", "v8Ignore"},
		{"/* v8 ignore start */ f(); /* v8 ignore stop */\n", "v8Ignore"},
		{"/* c8 ignore next */\n", "c8Ignore"},
		{"// c8 ignore next\n", "c8Ignore"},
		{"/* istanbul ignore next */\n", "istanbulIgnore"},
		{"// istanbul ignore else\n", "istanbulIgnore"},
		{"/** istanbul ignore next */\n", "istanbulIgnore"},
		{"/* eslint-disable */\n", "eslintDisable"},
		{"f(); // eslint-disable-line no-console\n", "eslintDisable"},
		{"// @ts-expect-error untyped\n", "tsExpectError"},
		{"/// @ts-ignore\n", "tsIgnore"},
		{"/* @ts-ignore */\n", "tsIgnore"},
		{"// @ts-nocheck\n", "tsNocheck"},
	} {
		got := escapeCheck(map[string]string{"src/a.ts": tc.source})

		if got.Metrics[tc.metric] == model.LowerIsBetter(0) {
			t.Errorf("%q: metrics = %+v, want %s counted", tc.source, got.Metrics, tc.metric)
		}
	}
}

func TestEscapeHatchCount_CommentMentioningADirectiveIsNotAnEscape(t *testing.T) {
	got := escapeCheck(map[string]string{"src/a.ts": `// Avoid eslint-disable here; see the lint guide.
/** Never add @ts-ignore to this module. */
/* coverage: no v8 ignore needed */
export const a = 1;
`})

	if got.Status != model.StatusPass {
		t.Fatalf("got %+v, want pass: only a comment that starts with a directive silences a tool", got)
	}
}

func TestEscapeHatchCount_LexesRegexAndDivision(t *testing.T) {
	got := escapeCheck(map[string]string{"src/a.ts": `const quote = /["'` + "`" + `]/g;
const ratio = total / count; // eslint-disable-line no-mixed-operators
const slash = /[/]/.test(x) ? "a" : 'b';
const half = (a) / 2 / 1;
const re = [/\/*v8 ignore/];
if (ok) return /x/.test(y);
const nested = ` + "`a ${ {k: \"}\"}.k } b ${`c ${d}`} // v8 ignore`" + `;
// @ts-expect-error after a nested template
f(1);
`})

	assertMetrics(t, got, map[string]int64{
		"count":          2,
		"istanbulIgnore": 0,
		"c8Ignore":       0,
		"v8Ignore":       0,
		"eslintDisable":  1,
		"tsExpectError":  1,
		"tsIgnore":       0,
		"tsNocheck":      0,
	})
}

func TestEscapeHatchCount_UnterminatedLiteralsEndAtTheirLine(t *testing.T) {
	got := escapeCheck(map[string]string{"src/a.ts": `const s = "unterminated
// @ts-ignore
const r = /unterminated
// @ts-nocheck
const t = ` + "`escaped \\` // v8 ignore`" + `;
x /`})

	assertMetrics(t, got, map[string]int64{
		"count":          2,
		"istanbulIgnore": 0,
		"c8Ignore":       0,
		"v8Ignore":       0,
		"eslintDisable":  0,
		"tsExpectError":  0,
		"tsIgnore":       1,
		"tsNocheck":      1,
	})
}
