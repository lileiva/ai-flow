package jsonx_test

import (
	"fmt"
	"strings"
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

func TestMarshalMapKeysSorted(t *testing.T) {
	got := string(jsonx.Marshal(map[string]int{"b": 2, "c": 3, "a": 1}))

	want := "{\n  \"a\": 1,\n  \"b\": 2,\n  \"c\": 3\n}\n"
	if got != want {
		t.Errorf("Marshal = %q, want %q", got, want)
	}
}

func TestMarshalPanicsOnChan(t *testing.T) {
	defer func() {
		msg := fmt.Sprint(recover())
		if !strings.HasPrefix(msg, "jsonx: ") {
			t.Errorf("Marshal(chan) panic = %q, want a panic prefixed \"jsonx: \"", msg)
		}
	}()

	jsonx.Marshal(make(chan int))
}

func TestFixed2EncodesAsBareNumber(t *testing.T) {
	got := string(jsonx.Marshal(map[string]any{"total": jsonx.Fixed2(5)}))

	want := "{\n  \"total\": 5.00\n}\n"
	if got != want {
		t.Errorf("Marshal = %q, want %q", got, want)
	}
}

func TestFixed2(t *testing.T) {
	for _, tc := range []struct {
		in   float64
		want string
	}{
		{5, "5.00"},
		{0.375, "0.38"},
		{3.905, "3.91"},
	} {
		if got := jsonx.Fixed2(tc.in); string(got) != tc.want {
			t.Errorf("Fixed2(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
