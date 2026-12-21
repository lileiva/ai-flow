package report_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

func check(id string, layer model.Layer, r model.Result) report.Check {
	pack, _, _ := strings.Cut(id, "/")
	return report.NewCheck(report.Entry{ID: id, Pack: pack, Layer: layer, Weight: 1, Offline: true}, r)
}

func extendedCheck(id string, layer model.Layer, r model.Result) report.Check {
	c := check(id, layer, r)
	c.Offline = false
	return c
}

func finished(mode report.Mode, checks ...report.Check) report.Report {
	r := report.New(mode, time.Unix(0, 0))
	r.Checks = append(r.Checks, checks...)
	r.Finish(nil)
	return r
}

func markdown(r report.Report) string {
	return string(report.Markdown(r))
}

func assertContains(t *testing.T, md string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(md, w) {
			t.Errorf("markdown missing %q:\n%s", w, md)
		}
	}
}

func assertNotContains(t *testing.T, md string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(md, u) {
			t.Errorf("markdown contains %q, want it absent:\n%s", u, md)
		}
	}
}

func TestMarkdownHeaderNamesGeneratorTimeAndMode(t *testing.T) {
	md := markdown(finished(report.ModeOffline))

	assertContains(t, md, "# ai-setup report\n", "ai-setup 0.1.1", "1970-01-01T00:00:00Z", "offline mode")
}

func TestMarkdownTotalOneDecimal(t *testing.T) {
	r := finished(report.ModeOffline,
		check("core/a", model.LayerCI, model.Pass()),
		check("core/b", model.LayerSecrets, model.Warn(0.25)),
	)

	md := markdown(r)

	// The JSON total is 6.25; Markdown rounds that half up to one decimal.
	assertContains(t, md, "Total offline: 6.3/10")
	assertNotContains(t, md, "Total extended")
}

func TestMarkdownTotalWithoutCoverage(t *testing.T) {
	md := markdown(finished(report.ModeOffline, check("core/a", model.LayerCI, model.Skip("nothing to check"))))

	assertContains(t, md, "Total offline: no coverage", "coverage 0/8 layers")
}

func TestMarkdownExtendedTotalInExtendedMode(t *testing.T) {
	r := finished(report.ModeExtended,
		check("core/a", model.LayerCI, model.Fail()),
		extendedCheck("core/b", model.LayerProdProtection, model.Pass()),
	)

	md := markdown(r)

	assertContains(t, md, "Total offline: 0.0/10", "Total extended: 5.0/10", "extended mode")
}

func TestMarkdownCoverageAndLayerTable(t *testing.T) {
	r := finished(report.ModeOffline,
		check("core/a", model.LayerCI, model.Pass()),
		check("core/b", model.LayerCI, model.Fail()),
		check("core/c", model.LayerEscapes, model.Warn(50.0/51.0)),
	)

	md := markdown(r)

	assertContains(t, md,
		"coverage 2/8 layers",
		"| Layer | Weight | Score (0-10) | Checks |\n|---|---|---|---|\n",
		"| ci | 1 | 5.0 | 2 |\n",
		"| coverage | 1 | no coverage | 0 |\n",
		"| escapes | 1 | 9.8 | 1 |\n",
	)
}

func TestMarkdownLayerTableShowsExtendedColumnInExtendedMode(t *testing.T) {
	r := finished(report.ModeExtended,
		check("core/a", model.LayerProdProtection, model.Fail()),
		extendedCheck("core/b", model.LayerProdProtection, model.Pass()),
	)

	md := markdown(r)

	assertContains(t, md,
		"| Layer | Weight | Offline (0-10) | Extended (0-10) | Checks |\n|---|---|---|---|---|\n",
		"| prod-protection | 1 | 0.0 | 5.0 | 2 |\n",
		"| ci | 1 | no coverage | no coverage | 0 |\n",
	)
}

func TestMarkdownFailingChecksWithRecipe(t *testing.T) {
	failed := model.Fail()
	failed.Summary = "1 of 1 QA deploy workflow(s) not fully gated on CI"
	failed.Evidence = []model.Evidence{{Path: ".github/workflows/deploy-staging.yml", Line: 3, Message: "QA deploy is not gated"}}
	failed.Recipe = "github-actions/gate-qa-deploy-on-ci"
	r := finished(report.ModeOffline,
		check("github-actions/qa-deploy-gated-on-ci", model.LayerQADeploy, failed),
		check("core/agent-instructions-present", model.LayerAgentContext, model.Pass()),
	)

	md := markdown(r)

	assertContains(t, md,
		"## Findings\n",
		"### fail: `github-actions/qa-deploy-gated-on-ci` (qa-deploy)\n\n1 of 1 QA deploy workflow(s) not fully gated on CI\n",
		"- `.github/workflows/deploy-staging.yml:3` QA deploy is not gated\n",
		"Recipe: `github-actions/gate-qa-deploy-on-ci` (apply it with `/ai-setup:setup github-actions/gate-qa-deploy-on-ci`)\n",
	)
	assertNotContains(t, md, "`core/agent-instructions-present`")
}

func TestMarkdownWarnAndErrorAreFindings(t *testing.T) {
	r := finished(report.ModeOffline,
		check("core/a", model.LayerCI, model.Warn(0.5)),
		check("core/b", model.LayerCI, model.Error("contract violation: not JSON")),
	)

	md := markdown(r)

	assertContains(t, md,
		"### warn: `core/a` (ci)\n",
		"### error: `core/b` (ci)\n\ncontract violation: not JSON\n",
	)
}

func TestMarkdownNoFindings(t *testing.T) {
	md := markdown(finished(report.ModeOffline, check("core/a", model.LayerCI, model.Pass())))

	assertContains(t, md, "## Findings\n\nNo check fails, warns or errors.\n")
}

func TestMarkdownEvidenceCappedAtTen(t *testing.T) {
	failed := model.Fail()
	for i := 1; i <= 13; i++ {
		failed.Evidence = append(failed.Evidence, model.Evidence{Path: fmt.Sprintf("libs/p%02d/project.json", i), Message: "project has no tags"})
	}

	md := markdown(finished(report.ModeOffline, check("nx-monorepo/module-boundaries-effective", model.LayerCI, failed)))

	assertContains(t, md,
		"- `libs/p10/project.json` project has no tags\n- … and 3 more\n",
	)
	assertNotContains(t, md, "libs/p11/project.json")
}

func TestMarkdownEvidenceAtRepoRootShowsOnlyTheMessage(t *testing.T) {
	failed := model.Fail()
	failed.Evidence = []model.Evidence{{Path: ".", Message: "no ESLint configuration enables @nx/enforce-module-boundaries"}}

	md := markdown(finished(report.ModeOffline, check("nx-monorepo/module-boundaries-effective", model.LayerCI, failed)))

	assertContains(t, md, "- no ESLint configuration enables @nx/enforce-module-boundaries\n")
	assertNotContains(t, md, "`.`")
}

func TestMarkdownDisabledJustification(t *testing.T) {
	disabled := report.DisabledCheck(report.Entry{ID: "github-actions/secret-scanning-in-ci", Layer: model.LayerSecrets, Weight: 1, Offline: true}, "scanned outside CI")

	md := markdown(finished(report.ModeOffline, disabled))

	assertContains(t, md, "## Disabled\n\n- `github-actions/secret-scanning-in-ci` (secrets): scanned outside CI\n")
	assertNotContains(t, md, "### disabled")
}

func TestMarkdownUnavailableRequirement(t *testing.T) {
	r := finished(report.ModeOffline, extendedCheck("github-actions/prod-environment-reviewers", model.LayerProdProtection, model.Unavailable("missing requirement: gh")))

	md := markdown(r)

	assertContains(t, md, "## Unavailable\n\n- `github-actions/prod-environment-reviewers` (prod-protection): missing requirement: gh\n")
}

func TestMarkdownSkipped(t *testing.T) {
	md := markdown(finished(report.ModeOffline, check("core/qa-verify-map-present", model.LayerPostDeployVerify, model.Skip("no .ai-flow.json"))))

	assertContains(t, md, "## Skipped\n\n- `core/qa-verify-map-present` (post-deploy-verify): no .ai-flow.json\n")
}

func TestMarkdownWarnings(t *testing.T) {
	r := finished(report.ModeOffline)
	r.Warnings = []string{`config: disable: unknown check "core/nope"`}

	md := markdown(r)

	assertContains(t, md, "## Warnings\n\n- config: disable: unknown check \"core/nope\"\n")
}

func TestMarkdownOmitsEmptyLists(t *testing.T) {
	md := markdown(finished(report.ModeOffline, check("core/a", model.LayerCI, model.Pass())))

	assertNotContains(t, md, "## Disabled", "## Unavailable", "## Skipped", "## Warnings")
}
