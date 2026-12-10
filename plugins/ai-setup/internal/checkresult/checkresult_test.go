package checkresult_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

func TestNewEmitsMetrics(t *testing.T) {
	r := model.Warn(0.5)
	r.Metrics = map[string]model.Metric{"count": model.LowerIsBetter(3)}

	b, err := json.Marshal(checkresult.New(r))
	if err != nil {
		t.Fatal(err)
	}
	if want := `"metrics":{"count":{"value":3,"better":"lower"}}`; !strings.Contains(string(b), want) {
		t.Errorf("New(...) JSON = %s, want it to contain %s", b, want)
	}
	if err := contracts.Validate(contracts.CheckResultV1, b); err != nil {
		t.Errorf("New(...) JSON is not a valid check result: %v", err)
	}
}

func TestNewOmitsMetricsWhenNone(t *testing.T) {
	b, err := json.Marshal(checkresult.New(model.Pass()))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "metrics") {
		t.Errorf("New(Pass()) JSON = %s, want no metrics key", b)
	}
}

func TestResultReadsMetrics(t *testing.T) {
	var doc checkresult.Doc
	src := `{"schemaVersion":1,"status":"warn","score":0.25,"summary":"","evidence":[],"metrics":{"tagged":{"value":4,"better":"higher"}}}`
	if err := json.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatal(err)
	}
	got := doc.Result().Metrics["tagged"]
	if want := model.HigherIsBetter(4); got != want {
		t.Errorf("Result().Metrics[\"tagged\"] = %+v, want %+v", got, want)
	}
}
