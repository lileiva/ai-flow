package gha_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
)

// decodedOptions decodes src the way a check decodes AI_SETUP_OPTIONS.
func decodedOptions(t *testing.T, src string) map[string]any {
	t.Helper()
	var options map[string]any
	if err := json.Unmarshal([]byte(src), &options); err != nil {
		t.Fatal(err)
	}
	return options
}

func TestParseOverridesAbsentKeysStayNil(t *testing.T) {
	got, err := gha.ParseOverrides(decodedOptions(t, `{"exclude":["x"]}`))

	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if got.CIWorkflows != nil || got.QADeployWorkflows != nil || got.ProdDeployWorkflows != nil {
		t.Errorf("ParseOverrides = %+v, want every list nil", got)
	}
}

func TestParseOverridesReadsEveryList(t *testing.T) {
	got, err := gha.ParseOverrides(decodedOptions(t, `{
		"ciWorkflows": [".github/workflows/ci.yml"],
		"qaDeployWorkflows": [".github/workflows/a.yml", ".github/workflows/b.yml"],
		"prodDeployWorkflows": [".github/workflows/ship.yml"]
	}`))

	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	want := gha.Overrides{
		CIWorkflows:         []string{".github/workflows/ci.yml"},
		QADeployWorkflows:   []string{".github/workflows/a.yml", ".github/workflows/b.yml"},
		ProdDeployWorkflows: []string{".github/workflows/ship.yml"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseOverrides = %+v, want %+v", got, want)
	}
}

func TestParseOverridesEmptyListIsDefined(t *testing.T) {
	got, err := gha.ParseOverrides(decodedOptions(t, `{"qaDeployWorkflows": []}`))

	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if got.QADeployWorkflows == nil || len(got.QADeployWorkflows) != 0 {
		t.Errorf("QADeployWorkflows = %#v, want a non-nil empty list", got.QADeployWorkflows)
	}
}

func TestParseOverridesRejectsNonList(t *testing.T) {
	_, err := gha.ParseOverrides(decodedOptions(t, `{"prodDeployWorkflows": ".github/workflows/ship.yml"}`))

	if err == nil || !strings.Contains(err.Error(), "prodDeployWorkflows") {
		t.Errorf("err = %v, want an error naming prodDeployWorkflows", err)
	}
}

func TestParseOverridesRejectsNonStringItem(t *testing.T) {
	_, err := gha.ParseOverrides(decodedOptions(t, `{"ciWorkflows": [".github/workflows/ci.yml", 3]}`))

	if err == nil || !strings.Contains(err.Error(), "ciWorkflows") {
		t.Errorf("err = %v, want an error naming ciWorkflows", err)
	}
}

func TestParseReusableCallRuleDefaultsToEnvironmentEnvStage(t *testing.T) {
	got, err := gha.ParseReusableCallRule(decodedOptions(t, `{"qaDeployWorkflows": []}`))

	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	want := gha.ReusableCallRule{EnvironmentInputs: []string{"environment", "env", "stage"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseReusableCallRule = %+v, want %+v", got, want)
	}
}

func TestParseReusableCallRuleConfiguredInputsReplaceTheDefault(t *testing.T) {
	got, err := gha.ParseReusableCallRule(decodedOptions(t, `{"environmentInputs": ["cluster"], "prodEnvironments": ["live"]}`))

	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	want := gha.ReusableCallRule{EnvironmentInputs: []string{"cluster"}, ProdEnvironments: []string{"live"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseReusableCallRule = %+v, want %+v", got, want)
	}
}

func TestParseReusableCallRuleRejectsInvalidOptions(t *testing.T) {
	for _, tc := range []struct{ src, option string }{
		{`{"environmentInputs": "cluster"}`, "environmentInputs"},
		{`{"environmentInputs": ["cluster", 3]}`, "environmentInputs"},
		{`{"environmentInputs": ["cluster", ""]}`, "environmentInputs"},
		{`{"environmentInputs": ["  "]}`, "environmentInputs"},
		{`{"prodEnvironments": "live"}`, "prodEnvironments"},
		{`{"prodEnvironments": [true]}`, "prodEnvironments"},
	} {
		_, err := gha.ParseReusableCallRule(decodedOptions(t, tc.src))

		if err == nil || !strings.Contains(err.Error(), "option "+tc.option) {
			t.Errorf("%s: err = %v, want an error naming option %s", tc.src, err, tc.option)
		}
	}
}
