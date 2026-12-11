package core_test

import (
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/core"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

func mapCheck(files map[string]string) model.Result {
	return core.QAVerifyMapPresent(repo(files), model.Options{})
}

func TestQAVerifyMapPresent_SkipNoAiFlowJSON(t *testing.T) {
	got := mapCheck(map[string]string{"qa/verification-map.yaml": "title: QA\n"})

	if got.Status != model.StatusSkip {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusSkip)
	}
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason for skipping")
	}
}

func assertMapEvidence(t *testing.T, got model.Result, path string, says ...string) {
	t.Helper()
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry for %s", got.Evidence, path)
	}
	ev := got.Evidence[0]
	if ev.Path != path || ev.Line != 0 {
		t.Errorf("evidence at %s:%d, want %s", ev.Path, ev.Line, path)
	}
	for _, s := range says {
		if !strings.Contains(ev.Message, s) {
			t.Errorf("evidence message = %q, want it to contain %q", ev.Message, s)
		}
	}
}

func TestQAVerifyMapPresent_FailNoQaVerify(t *testing.T) {
	for _, config := range []string{`{}`, `{"qaVerify":{}}`, `{"qaVerify":"qa/map.yaml"}`, `{"qaVerify":{"enabled":true}}`} {
		got := mapCheck(map[string]string{".ai-flow.json": config})

		assertFail(t, got)
		for _, says := range []string{"qaVerify.map", "qa-verification.md"} {
			if !strings.Contains(got.Summary, says) {
				t.Errorf("%s: summary = %q, want instructions mentioning %q", config, got.Summary, says)
			}
		}
		assertMapEvidence(t, got, ".ai-flow.json", "qaVerify.map")
	}
}

func configNaming(mapPath string) string {
	return `{"qaVerify":{"map":"` + mapPath + `"}}`
}

const yamlMap = "title: QA notes\nsteps:\n  - open the home page\n  - sign in as the demo user\n"

func TestQAVerifyMapPresent_PassYAMLMap(t *testing.T) {
	assertPass(t, mapCheck(map[string]string{
		".ai-flow.json": configNaming("qa/map.yaml"),
		"qa/map.yaml":   yamlMap,
	}))
}

func TestQAVerifyMapPresent_FailMapMissing(t *testing.T) {
	got := mapCheck(map[string]string{".ai-flow.json": configNaming("qa/map.yaml")})

	assertFail(t, got)
	assertMapEvidence(t, got, ".ai-flow.json", "qa/map.yaml", "does not exist")
}

func TestQAVerifyMapPresent_FailMapUnparseable(t *testing.T) {
	for name, content := range map[string]string{
		"qa/map.yaml": "steps: [unclosed\n",
		"qa/map.yml":  "",
		"qa/map.json": "title: QA\n",
	} {
		got := mapCheck(map[string]string{".ai-flow.json": configNaming(name), name: content})

		assertFail(t, got)
		assertMapEvidence(t, got, name, "does not parse")
	}
}

func TestQAVerifyMapPresent_PassJSONMap(t *testing.T) {
	assertPass(t, mapCheck(map[string]string{
		".ai-flow.json":            configNaming("qa/verification-map.json"),
		"qa/verification-map.json": `{"title": "QA notes", "steps": []}`,
	}))
}

func TestQAVerifyMapPresent_PassArbitraryFields(t *testing.T) {
	assertPass(t, mapCheck(map[string]string{
		".ai-flow.json": configNaming("qa/map.yaml"),
		"qa/map.yaml":   "anything: goes\nnested:\n  - 1\n  - two\n",
	}))
}

func TestQAVerifyMapPresent_UnknownExtensionTriesBoth(t *testing.T) {
	for _, content := range []string{`{"title": "QA"}`, "title: QA\n"} {
		assertPass(t, mapCheck(map[string]string{".ai-flow.json": configNaming("qa/map.txt"), "qa/map.txt": content}))
	}
	got := mapCheck(map[string]string{".ai-flow.json": configNaming("qa/map.txt"), "qa/map.txt": "a: [\n"})
	assertFail(t, got)
	assertMapEvidence(t, got, "qa/map.txt", "does not parse")
}

func TestQAVerifyMapPresent_FailMapOutsideRepo(t *testing.T) {
	for _, mapPath := range []string{"../x.yaml", "/etc/map.yaml", "qa/../../x.yaml", "", "."} {
		got := mapCheck(map[string]string{".ai-flow.json": configNaming(mapPath), "x.yaml": "title: QA\n"})

		assertFail(t, got)
		assertMapEvidence(t, got, ".ai-flow.json", "not a path inside the repository")
	}
}

func TestQAVerifyMapPresent_PassMapPathNotClean(t *testing.T) {
	assertPass(t, mapCheck(map[string]string{".ai-flow.json": configNaming("./qa//map.yaml"), "qa/map.yaml": yamlMap}))
}

func TestQAVerifyMapPresent_FailAiFlowJSONInvalid(t *testing.T) {
	for config, says := range map[string]string{
		`{"qaVerify": `:          "is not valid JSON",
		`{} {}`:                  "is not valid JSON",
		`["qaVerify"]`:           "is not a JSON object",
		`{"qaVerify":{"map":3}}`: "qaVerify.map is not a path",
	} {
		got := mapCheck(map[string]string{".ai-flow.json": config})

		assertFail(t, got)
		assertMapEvidence(t, got, ".ai-flow.json", says)
	}
}

func assertError(t *testing.T, got model.Result, names string) {
	t.Helper()
	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, names) {
		t.Errorf("summary = %q, want it to name %s", got.Summary, names)
	}
}

func TestQAVerifyMapPresent_ErrorWhenAiFlowJSONUnreadable(t *testing.T) {
	assertError(t, mapCheck(map[string]string{".ai-flow.json/x": "{}"}), ".ai-flow.json")
}

func TestQAVerifyMapPresent_ErrorWhenMapUnreadable(t *testing.T) {
	assertError(t, mapCheck(map[string]string{".ai-flow.json": configNaming("qa"), "qa/map.yaml": yamlMap}), "qa")
}
