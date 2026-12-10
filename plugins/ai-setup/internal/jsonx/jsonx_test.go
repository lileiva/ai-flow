package jsonx_test

import (
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
)

func TestMarshalIndentsTwoSpacesWithTrailingNewline(t *testing.T) {
	got := string(jsonx.Marshal(map[string][]int{"a": {1}}))

	want := "{\n  \"a\": [\n    1\n  ]\n}\n"
	if got != want {
		t.Errorf("Marshal = %q, want %q", got, want)
	}
}

func TestMarshalPanicsOnUnsupportedValue(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Errorf("Marshal(func) did not panic, want a panic for a value JSON cannot encode")
		}
	}()

	jsonx.Marshal(func() {})
}
