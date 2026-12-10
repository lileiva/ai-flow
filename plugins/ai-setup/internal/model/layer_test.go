package model_test

import (
	"slices"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

func TestLayersOrder(t *testing.T) {
	want := []model.Layer{"ci", "coverage", "escapes", "secrets", "qa-deploy", "prod-protection", "post-deploy-verify", "agent-context"}
	got := model.Layers()
	if len(got) != len(want) {
		t.Fatalf("len(Layers()) = %d, want %d", len(got), len(want))
	}
	if !slices.Equal(got, want) {
		t.Errorf("Layers() = %v, want %v", got, want)
	}
}

func TestLayersReturnsCopy(t *testing.T) {
	model.Layers()[0] = "mutated"
	if got := model.Layers()[0]; got != model.LayerCI {
		t.Errorf("Layers()[0] = %q after mutating a previous result, want %q", got, model.LayerCI)
	}
}

func TestParseLayerKnown(t *testing.T) {
	for _, layer := range model.Layers() {
		got, err := model.ParseLayer(string(layer))
		if err != nil || got != layer {
			t.Errorf("ParseLayer(%q) = %q, %v; want %q, nil", layer, got, err, layer)
		}
	}
}

func TestParseLayerUnknown(t *testing.T) {
	got, err := model.ParseLayer("foo")
	if err == nil {
		t.Fatalf("ParseLayer(\"foo\") error = nil, want error")
	}
	if got != "" {
		t.Errorf("ParseLayer(\"foo\") layer = %q, want empty", got)
	}
}
