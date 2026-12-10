package model_test

import (
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

func TestParseCheckStatusKnown(t *testing.T) {
	for _, s := range []string{"pass", "warn", "fail", "skip", "unavailable", "error"} {
		got, err := model.ParseCheckStatus(s)
		if err != nil || got != model.Status(s) {
			t.Errorf("ParseCheckStatus(%q) = %q, %v; want %q, nil", s, got, err, s)
		}
	}
}

func TestParseStatusUnknownErrors(t *testing.T) {
	assertNotCheckStatus(t, "passed")
}

func TestDisabledNotParseableFromCheck(t *testing.T) {
	assertNotCheckStatus(t, "disabled")
}

func assertNotCheckStatus(t *testing.T, s string) {
	t.Helper()
	got, err := model.ParseCheckStatus(s)
	if err == nil {
		t.Fatalf("ParseCheckStatus(%q) error = nil, want error", s)
	}
	if got != "" {
		t.Errorf("ParseCheckStatus(%q) status = %q, want empty", s, got)
	}
}
