package baseline_test

import (
	"strings"
	"testing"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/baseline"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

func entry(id string, layer model.Layer) report.Entry {
	pack, _, _ := strings.Cut(id, "/")
	return report.Entry{ID: id, Pack: pack, Layer: layer, Weight: 1, Offline: true}
}

func withMetrics(r model.Result, metrics map[string]model.Metric) model.Result {
	r.Metrics = metrics
	return r
}

// auditReport is a finished report in mode with a pass, a warn with
// metrics, a skip, a disabled check, an extended check and an undetected
// pack.
func auditReport(mode report.Mode) report.Report {
	r := report.New(mode, time.Unix(0, 0))
	r.Packs = []report.Pack{
		{Name: "core", Version: "0.1.0", Detected: true, Source: "embedded"},
		{Name: "github-actions", Version: "0.1.0", Detected: true, Source: "embedded"},
		{Name: "nx-monorepo", Version: "0.1.0", Detected: false, Source: "embedded"},
		{Name: "typescript-node", Version: "0.2.0", Detected: true, Source: "embedded"},
	}
	reviewers := entry("github-actions/prod-environment-reviewers", model.LayerProdProtection)
	reviewers.Offline = false
	reviewersResult := model.Unavailable("missing requirement: gh")
	if mode == report.ModeExtended {
		reviewersResult = model.Pass()
	}
	r.Checks = []report.Check{
		report.NewCheck(entry("core/agent-instructions-present", model.LayerAgentContext), model.Pass()),
		report.NewCheck(entry("core/qa-verify-map-present", model.LayerPostDeployVerify), model.Skip("no .ai-flow.json")),
		report.NewCheck(reviewers, reviewersResult),
		report.DisabledCheck(entry("github-actions/secret-scanning-in-ci", model.LayerSecrets), "scanned outside CI"),
		report.NewCheck(entry("typescript-node/escape-hatch-count", model.LayerEscapes),
			withMetrics(model.Warn(50.0/53.0), map[string]model.Metric{"count": model.LowerIsBetter(3)})),
	}
	r.Finish(nil)
	return r
}

const wantBaseline = `{
  "schemaVersion": 1,
  "generator": {
    "name": "ai-setup",
    "version": "0.1.1"
  },
  "packs": {
    "core": "0.1.0",
    "github-actions": "0.1.0",
    "typescript-node": "0.2.0"
  },
  "mode": "offline",
  "total": 9.72,
  "layers": {
    "agent-context": 1.00,
    "ci": null,
    "coverage": null,
    "escapes": 0.94,
    "post-deploy-verify": null,
    "prod-protection": null,
    "qa-deploy": null,
    "secrets": null
  },
  "checks": {
    "core/agent-instructions-present": {
      "status": "pass",
      "score": 1
    },
    "core/qa-verify-map-present": {
      "status": "skip",
      "score": null
    },
    "github-actions/secret-scanning-in-ci": {
      "status": "disabled",
      "score": null
    },
    "typescript-node/escape-hatch-count": {
      "status": "warn",
      "score": 0.9433962264150944,
      "metrics": {
        "count": {
          "value": 3,
          "better": "lower"
        }
      }
    }
  }
}
`

func TestFromReportValidatesBaselineV1(t *testing.T) {
	doc := baseline.FromReport(auditReport(report.ModeOffline)).Encode()

	if err := contracts.Validate(contracts.BaselineV1, doc); err != nil {
		t.Fatalf("baseline.v1 validation: %v\n%s", err, doc)
	}
}

func TestFromReportBytes(t *testing.T) {
	got := string(baseline.FromReport(auditReport(report.ModeOffline)).Encode())

	if got != wantBaseline {
		t.Errorf("baseline =\n%s\nwant\n%s", got, wantBaseline)
	}
}

func TestFromExtendedReportUsesOfflinePart(t *testing.T) {
	got := string(baseline.FromReport(auditReport(report.ModeExtended)).Encode())

	if got != wantBaseline {
		t.Errorf("baseline of an extended report =\n%s\nwant the offline baseline\n%s", got, wantBaseline)
	}
}

const wantUncovered = `{
  "schemaVersion": 1,
  "generator": {
    "name": "ai-setup",
    "version": "0.1.1"
  },
  "packs": {},
  "mode": "offline",
  "total": null,
  "layers": {
    "agent-context": null,
    "ci": null,
    "coverage": null,
    "escapes": null,
    "post-deploy-verify": null,
    "prod-protection": null,
    "qa-deploy": null,
    "secrets": null
  },
  "checks": {}
}
`

func TestFromReportWithoutCoverageHasNullTotal(t *testing.T) {
	r := report.New(report.ModeOffline, time.Unix(0, 0))
	r.Finish(nil)

	doc := baseline.FromReport(r).Encode()

	if string(doc) != wantUncovered {
		t.Errorf("baseline =\n%s\nwant\n%s", doc, wantUncovered)
	}
	if err := contracts.Validate(contracts.BaselineV1, doc); err != nil {
		t.Errorf("baseline.v1 validation: %v", err)
	}
}
