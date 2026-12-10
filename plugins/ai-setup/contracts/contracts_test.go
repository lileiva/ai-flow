package contracts_test

import (
	"os"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
)

const (
	tracerPack  = "../packs/github-actions/pack.json"
	tracerCheck = "../packs/github-actions/checks/qa-deploy-gated-on-ci/check.json"
)

func mustValid(t *testing.T, name, doc string) {
	t.Helper()
	if err := contracts.Validate(name, []byte(doc)); err != nil {
		t.Errorf("Validate(%s) = %v, want nil", name, err)
	}
}

func mustInvalid(t *testing.T, name, doc string) {
	t.Helper()
	if err := contracts.Validate(name, []byte(doc)); err == nil {
		t.Errorf("Validate(%s, %s) = nil, want error", name, doc)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestValidateUnknownSchema(t *testing.T) {
	err := contracts.Validate("nope.v1", []byte(`{}`))
	if err == nil || !strings.Contains(err.Error(), "nope.v1") {
		t.Errorf("Validate(nope.v1) = %v, want error naming the schema", err)
	}
}

func TestValidateRejectsMalformedJSON(t *testing.T) {
	mustInvalid(t, contracts.CheckResultV1, `{"schemaVersion":`)
}

func TestCheckResultPassValid(t *testing.T) {
	mustValid(t, contracts.CheckResultV1, `{"schemaVersion":1,"status":"pass","score":1,"summary":"ok","evidence":[]}`)
}

func TestCheckResultFullFailValid(t *testing.T) {
	mustValid(t, contracts.CheckResultV1, `{
		"schemaVersion": 1, "status": "fail", "score": 0, "summary": "ungated",
		"evidence": [{"path": ".github/workflows/deploy-staging.yml", "line": 3, "message": "push without CI gate"}],
		"metrics": {"count": {"value": 2, "better": "lower"}},
		"recipe": "github-actions/gate-qa-deploy-on-ci"
	}`)
}

func TestCheckResultPassWithScoreZeroInvalid(t *testing.T) {
	mustInvalid(t, contracts.CheckResultV1, `{"schemaVersion":1,"status":"pass","score":0,"summary":"","evidence":[]}`)
}

func TestCheckResultScoreMatchesStatus(t *testing.T) {
	valid := []string{
		`{"schemaVersion":1,"status":"warn","score":0.5,"summary":"","evidence":[]}`,
		`{"schemaVersion":1,"status":"skip","score":null,"summary":"no QA deploy","evidence":[]}`,
		`{"schemaVersion":1,"status":"unavailable","score":null,"summary":"missing requirement: gh","evidence":[]}`,
		`{"schemaVersion":1,"status":"error","score":null,"summary":"crash","evidence":[],"recipe":null}`,
	}
	for _, doc := range valid {
		mustValid(t, contracts.CheckResultV1, doc)
	}
	invalid := []string{
		`{"schemaVersion":1,"status":"fail","score":1,"summary":"","evidence":[]}`,
		`{"schemaVersion":1,"status":"warn","score":1,"summary":"","evidence":[]}`,
		`{"schemaVersion":1,"status":"warn","score":0,"summary":"","evidence":[]}`,
		`{"schemaVersion":1,"status":"skip","score":0,"summary":"","evidence":[]}`,
		`{"schemaVersion":1,"status":"disabled","score":null,"summary":"","evidence":[]}`,
		`{"schemaVersion":2,"status":"pass","score":1,"summary":"","evidence":[]}`,
		`{"schemaVersion":1,"status":"pass","score":1,"summary":"","evidence":[],"extra":true}`,
		`{"schemaVersion":1,"status":"pass","score":1,"summary":"` + strings.Repeat("x", 201) + `","evidence":[]}`,
	}
	for _, doc := range invalid {
		mustInvalid(t, contracts.CheckResultV1, doc)
	}
}

func TestCheckResultAbsoluteEvidenceInvalid(t *testing.T) {
	for _, path := range []string{
		`/tmp/repo/.github/workflows/ci.yml`,
		`C:/repo/ci.yml`,
		`.github\\workflows\\ci.yml`,
		`../outside.yml`,
		`a/../../outside.yml`,
		``,
	} {
		mustInvalid(t, contracts.CheckResultV1,
			`{"schemaVersion":1,"status":"fail","score":0,"summary":"","evidence":[{"path":"`+path+`","message":"m"}]}`)
	}
}

func TestCheckManifestTracerValid(t *testing.T) {
	mustValid(t, contracts.CheckManifestV1, readFile(t, tracerCheck))
}

func TestCheckManifestUnknownLayerInvalid(t *testing.T) {
	doc := strings.Replace(readFile(t, tracerCheck), `"qa-deploy"`, `"foo"`, 1)
	mustInvalid(t, contracts.CheckManifestV1, doc)
}

func TestCheckManifestRejectsEmptyRunAndBadFields(t *testing.T) {
	base := readFile(t, tracerCheck)
	for _, swap := range [][2]string{
		{`"run": ["ai-setup", "builtin", "github-actions/qa-deploy-gated-on-ci"]`, `"run": []`},
		{`"weight": 1`, `"weight": 0`},
		{`"requires": []`, `"requires": ["Not Valid"]`},
		{`"id": "github-actions/qa-deploy-gated-on-ci"`, `"id": "qa-deploy-gated-on-ci"`},
		{`"weight": 1`, `"weight": 1, "timeoutSeconds": 601`},
	} {
		doc := strings.Replace(base, swap[0], swap[1], 1)
		if doc == base {
			t.Fatalf("fixture swap %q did not apply", swap[0])
		}
		mustInvalid(t, contracts.CheckManifestV1, doc)
	}
}

func TestPackManifestTracerValid(t *testing.T) {
	mustValid(t, contracts.PackManifestV1, readFile(t, tracerPack))
}

func TestPackManifestDetectShapes(t *testing.T) {
	pack := func(detect string) string {
		return `{"schemaVersion":1,"name":"p","version":"0.1.0","description":"d","detect":` + detect + `,"checks":[],"recipes":[]}`
	}
	for _, detect := range []string{
		`{"always":true}`,
		`{"all":[{"exists":"nx.json"}]}`,
		`{"all":[{"exists":"package.json"}],"any":[{"jsonHas":{"file":"package.json","anyOf":["devDependencies.typescript"]}}]}`,
	} {
		mustValid(t, contracts.PackManifestV1, pack(detect))
	}
	for _, detect := range []string{
		`{}`,
		`{"always":false}`,
		`{"any":[]}`,
		`{"any":[{"exists":"a","jsonHas":{"file":"f","anyOf":["x"]}}]}`,
		`{"any":[{"glob":"a"}]}`,
		`{"always":true,"any":[{"exists":"a"}]}`,
	} {
		mustInvalid(t, contracts.PackManifestV1, pack(detect))
	}
	mustInvalid(t, contracts.PackManifestV1,
		`{"schemaVersion":1,"name":"p","version":"latest","description":"d","detect":{"always":true},"checks":[],"recipes":[]}`)
}
