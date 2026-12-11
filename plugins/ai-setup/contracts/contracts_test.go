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

// mustRejectMutation proves doc is valid and that applying swap makes it
// invalid, so a rejection can only come from the swapped fragment.
func mustRejectMutation(t *testing.T, name, doc string, swap [2]string) {
	t.Helper()
	mustValid(t, name, doc)
	mutated := strings.Replace(doc, swap[0], swap[1], 1)
	if mutated == doc {
		t.Fatalf("swap %q did not apply", swap[0])
	}
	mustInvalid(t, name, mutated)
}

const validConfig = `{
	"schemaVersion": 1,
	"weights": {"layers": {"ci": 3, "secrets": 1}, "checks": {"github-actions/ci-on-pull-request": 2}},
	"threshold": 5,
	"disable": [{"check": "github-actions/secret-scanning-in-ci", "justification": "scanned outside CI"}],
	"baseline": ".ai-setup/baseline.json"
}`

func TestConfigMinimalValid(t *testing.T) {
	mustValid(t, contracts.ConfigV1, `{"schemaVersion":1}`)
}

func TestConfigNegativeWeightInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.ConfigV1, validConfig, [2]string{`"ci": 3`, `"ci": -1`})
}

func TestConfigUnknownLayerInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.ConfigV1, validConfig, [2]string{`"ci": 3`, `"foo": 3`})
}

func TestConfigDisableWithoutJustificationInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.ConfigV1, validConfig, [2]string{`, "justification": "scanned outside CI"`, ``})
}

func TestConfigDisableBlankJustificationInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.ConfigV1, validConfig, [2]string{`"scanned outside CI"`, `"  "`})
}

func TestConfigThresholdOutOfRangeInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.ConfigV1, validConfig, [2]string{`"threshold": 5`, `"threshold": 11`})
}

func TestConfigOptionsAccepted(t *testing.T) {
	mustValid(t, contracts.ConfigV1, `{
		"schemaVersion": 1,
		"options": {
			"github-actions": {"qaDeployWorkflows": [".github/workflows/deploy-staging.yml"]},
			"typescript-node/escape-hatch-count": {"halfScoreAt": 100, "exclude": ["generated/**"]}
		}
	}`)
	for _, options := range []string{
		`{"GitHub Actions": {}}`,
		`{"github-actions": []}`,
	} {
		mustInvalid(t, contracts.ConfigV1, `{"schemaVersion":1,"options":`+options+`}`)
	}
}

const validBaseline = `{
	"schemaVersion": 1,
	"generator": {"name": "ai-setup", "version": "0.1.0"},
	"packs": {"core": "0.1.0", "github-actions": "0.1.0"},
	"mode": "offline",
	"total": 3.91,
	"layers": {
		"ci": 0.5, "coverage": 1, "escapes": 0.38, "secrets": 0, "qa-deploy": 0,
		"prod-protection": 0.25, "post-deploy-verify": 0, "agent-context": null
	},
	"checks": {
		"github-actions/qa-deploy-gated-on-ci": {"status": "fail", "score": 0},
		"typescript-node/escape-hatch-count": {
			"status": "warn", "score": 0.37593984962406013,
			"metrics": {"count": {"value": 83, "better": "lower"}}
		},
		"core/qa-verify-map-present": {"status": "skip", "score": null}
	}
}`

func TestBaselineSampleValid(t *testing.T) {
	mustValid(t, contracts.BaselineV1, validBaseline)
}

func TestBaselineRejectsBadModeLayerAndTotal(t *testing.T) {
	for _, swap := range [][2]string{
		{`"mode": "offline"`, `"mode": "extended"`},
		{`"agent-context": null`, `"foo": null`},
		{`"total": 3.91`, `"total": 10.5`},
	} {
		mustRejectMutation(t, contracts.BaselineV1, validBaseline, swap)
	}
}

const validReport = `{
	"schemaVersion": 1,
	"generator": {"name": "ai-setup", "version": "0.1.0"},
	"generatedAt": "1970-01-01T00:00:00Z",
	"repo": {},
	"mode": "offline",
	"packs": [{"name": "github-actions", "version": "0.1.0", "detected": true, "source": "embedded"}],
	"layers": [{
		"id": "secrets", "weight": 1,
		"offline": {"score": null, "covered": false},
		"extended": null,
		"checks": ["github-actions/secret-scanning-in-ci"]
	}],
	"checks": [{
		"id": "github-actions/secret-scanning-in-ci", "pack": "github-actions", "layer": "secrets",
		"weight": 1, "offline": true, "status": "disabled", "score": null,
		"summary": "", "evidence": [], "justification": "scanned outside CI"
	}, {
		"id": "github-actions/qa-deploy-gated-on-ci", "pack": "github-actions", "layer": "qa-deploy",
		"weight": 1, "offline": true, "status": "fail", "score": 0, "summary": "ungated",
		"evidence": [{"path": ".github/workflows/deploy-staging.yml", "line": 3, "message": "push without CI gate"}],
		"recipe": "github-actions/gate-qa-deploy-on-ci"
	}],
	"score": {"offline": {"total": null, "coverage": {"covered": 0, "of": 8}}, "extended": null},
	"warnings": []
}`

func TestReportDisabledStatusValid(t *testing.T) {
	mustValid(t, contracts.ReportV1, validReport)
}

func TestReportDisabledRequiresJustification(t *testing.T) {
	mustRejectMutation(t, contracts.ReportV1, validReport, [2]string{`, "justification": "scanned outside CI"`, ``})
}

func TestReportAbsoluteEvidenceInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.ReportV1, validReport,
		[2]string{`"path": ".github/workflows/deploy-staging.yml"`, `"path": "/tmp/repo/.github/workflows/deploy-staging.yml"`})
}

func TestReportScoreMatchesStatus(t *testing.T) {
	mustRejectMutation(t, contracts.ReportV1, validReport, [2]string{`"status": "fail", "score": 0`, `"status": "fail", "score": 1`})
}

const validChecksums = `{
  "schemaVersion": 1,
  "version": "0.1.0",
  "tag": "ai-setup--v0.1.0",
  "assets": {
    "ai-setup_0.1.0_darwin_amd64": "0000000000000000000000000000000000000000000000000000000000000000",
    "ai-setup_0.1.0_darwin_arm64": "1111111111111111111111111111111111111111111111111111111111111111",
    "ai-setup_0.1.0_linux_amd64": "2222222222222222222222222222222222222222222222222222222222222222",
    "ai-setup_0.1.0_linux_arm64": "3333333333333333333333333333333333333333333333333333333333333333",
    "ai-setup_0.1.0_windows_amd64.exe": "abcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcd"
  }
}`

func TestReleaseChecksumsFiveAssetsValid(t *testing.T) {
	mustValid(t, contracts.ReleaseChecksumsV1, validChecksums)
}

func TestReleaseChecksumsFourAssetsInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.ReleaseChecksumsV1, validChecksums, [2]string{
		`"ai-setup_0.1.0_linux_arm64": "3333333333333333333333333333333333333333333333333333333333333333",`, ``,
	})
}

func TestReleaseChecksumsBadHexInvalid(t *testing.T) {
	for _, hash := range []string{
		strings.Repeat("3", 63),
		strings.Repeat("A", 64),
		strings.Repeat("g", 64),
	} {
		mustRejectMutation(t, contracts.ReleaseChecksumsV1, validChecksums,
			[2]string{strings.Repeat("3", 64), hash})
	}
}

func TestReleaseChecksumsUnknownTargetInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.ReleaseChecksumsV1, validChecksums,
		[2]string{`ai-setup_0.1.0_linux_arm64"`, `ai-setup_0.1.0_freebsd_amd64"`})
}

const validInRepoRecipe = `{
	"schemaVersion": 1,
	"id": "github-actions/secret-scanning",
	"title": "Scan for secrets in CI",
	"scope": "in-repo",
	"fixes": ["github-actions/secret-scanning-in-ci"],
	"modes": ["advisory", "enforce"],
	"expect": {
		"advisory": {"github-actions/secret-scanning-in-ci": "warn"},
		"enforce": {"github-actions/secret-scanning-in-ci": "pass"}
	},
	"branch": "ai-setup/secret-scanning",
	"instructions": "RECIPE.md",
	"templates": [{"source": "templates/secret-scan.yml", "target": ".github/workflows/secret-scan.yml", "mode": "advisory"}]
}`

const validOutOfRepoRecipe = `{
	"schemaVersion": 1,
	"id": "github-actions/prod-environment-reviewers",
	"title": "Require reviewers on the production environment",
	"scope": "out-of-repo",
	"fixes": ["github-actions/prod-environment-reviewers", "github-actions/prod-deploy-uses-environment"],
	"modes": ["enforce"],
	"expect": {"enforce": {"github-actions/prod-environment-reviewers": "pass"}},
	"instructions": "RECIPE.md"
}`

func TestRecipeSamplesValid(t *testing.T) {
	mustValid(t, contracts.RecipeManifestV1, validInRepoRecipe)
	mustValid(t, contracts.RecipeManifestV1, validOutOfRepoRecipe)
}

func TestRecipeOutOfRepoWithTemplatesInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.RecipeManifestV1, validOutOfRepoRecipe, [2]string{
		`"instructions": "RECIPE.md"`,
		`"instructions": "RECIPE.md", "templates": [{"source": "templates/x.yml", "target": "x.yml"}]`,
	})
}

func TestRecipeOutOfRepoAdvisoryInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.RecipeManifestV1, validOutOfRepoRecipe,
		[2]string{`"modes": ["enforce"]`, `"modes": ["advisory", "enforce"]`})
}

func TestRecipeRejectsBadFields(t *testing.T) {
	for _, swap := range [][2]string{
		{`"fixes": ["github-actions/secret-scanning-in-ci"]`, `"fixes": []`},
		{`"branch": "ai-setup/secret-scanning"`, `"branch": "feature/secret-scanning"`},
		{`"branch": "ai-setup/secret-scanning",`, ``},
		{`"scope": "in-repo"`, `"scope": "elsewhere"`},
		{`"target": ".github/workflows/secret-scan.yml"`, `"target": "../secret-scan.yml"`},
		{`"enforce": {"github-actions/secret-scanning-in-ci": "pass"}`, `"enforce": {"github-actions/secret-scanning-in-ci": "disabled"}`},
	} {
		mustRejectMutation(t, contracts.RecipeManifestV1, validInRepoRecipe, swap)
	}
}

func TestReportJustificationOnlyWhenDisabled(t *testing.T) {
	mustRejectMutation(t, contracts.ReportV1, validReport,
		[2]string{`"summary": "ungated",`, `"summary": "ungated", "justification": "why",`})
}

func TestReportDisabledScoreIsNull(t *testing.T) {
	mustRejectMutation(t, contracts.ReportV1, validReport,
		[2]string{`"status": "disabled", "score": null`, `"status": "disabled", "score": 0`})
}

func TestBaselineScoreMatchesStatus(t *testing.T) {
	mustRejectMutation(t, contracts.BaselineV1, validBaseline,
		[2]string{`"status": "fail", "score": 0`, `"status": "fail", "score": 1`})
}

func TestRecipeOutOfRepoWithBranchInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.RecipeManifestV1, validOutOfRepoRecipe, [2]string{
		`"instructions": "RECIPE.md"`,
		`"instructions": "RECIPE.md", "branch": "ai-setup/prod-environment-reviewers"`,
	})
}

func TestConfigBaselineOutsideRepoInvalid(t *testing.T) {
	mustRejectMutation(t, contracts.ConfigV1, validConfig,
		[2]string{`".ai-setup/baseline.json"`, `"../baseline.json"`})
}

func TestCheckManifestTimeoutBounds(t *testing.T) {
	base := readFile(t, tracerCheck)
	withTimeout := func(seconds string) string {
		return strings.Replace(base, `"weight": 1`, `"weight": 1, "timeoutSeconds": `+seconds, 1)
	}
	mustValid(t, contracts.CheckManifestV1, withTimeout("1"))
	mustValid(t, contracts.CheckManifestV1, withTimeout("600"))
	mustRejectMutation(t, contracts.CheckManifestV1, withTimeout("1"), [2]string{`"timeoutSeconds": 1`, `"timeoutSeconds": 0`})
	mustRejectMutation(t, contracts.CheckManifestV1, withTimeout("600"), [2]string{`"timeoutSeconds": 600`, `"timeoutSeconds": 601`})
}
