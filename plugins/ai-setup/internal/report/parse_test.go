package report_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

func TestParseRoundTripsEveryRenderedField(t *testing.T) {
	failed := model.Fail()
	failed.Summary = "not gated"
	failed.Evidence = []model.Evidence{{Path: "a.yml", Line: 2, Message: "m"}}
	failed.Recipe = "core/fix"
	failed.Metrics = map[string]model.Metric{"count": model.LowerIsBetter(3)}
	r := finished(report.ModeExtended,
		check("core/a", model.LayerCI, failed),
		extendedCheck("core/b", model.LayerSecrets, model.Unavailable("missing requirement: gh")),
		report.DisabledCheck(report.Entry{ID: "core/c", Pack: "core", Layer: model.LayerEscapes, Weight: 1, Offline: true}, "scanned outside CI"),
	)
	r.Warnings = []string{"config: weights.checks: unknown check \"core/z\""}
	doc := jsonx.Marshal(r)

	got, err := report.Parse(doc)

	if err != nil {
		t.Fatalf("Parse(report) error = %v, want nil", err)
	}
	if !bytes.Equal(jsonx.Marshal(got), doc) {
		t.Errorf("Parse(report) re-encodes as\n%s\nwant\n%s", jsonx.Marshal(got), doc)
	}
}

func TestParseRejectsUnknownSchemaVersion(t *testing.T) {
	doc := bytes.Replace(jsonx.Marshal(finished(report.ModeOffline)), []byte(`"schemaVersion": 1`), []byte(`"schemaVersion": 2`), 1)

	_, err := report.Parse(doc)

	if err == nil || !strings.Contains(err.Error(), "schemaVersion") {
		t.Errorf("Parse(schemaVersion 2) error = %v, want one naming schemaVersion", err)
	}
}

func TestParseRejectsInvalidJSON(t *testing.T) {
	if _, err := report.Parse([]byte("{")); err == nil {
		t.Errorf("Parse(%q) error = nil, want an error", "{")
	}
}
