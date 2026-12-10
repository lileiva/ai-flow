package model_test

import (
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

func TestPassScoreOne(t *testing.T) {
	r := model.Pass()
	if r.Status != model.StatusPass {
		t.Errorf("status = %q, want %q", r.Status, model.StatusPass)
	}
	if r.Score == nil || *r.Score != 1 {
		t.Errorf("score = %v, want 1", r.Score)
	}
}

func TestFailScoreZero(t *testing.T) {
	r := model.Fail()
	if r.Status != model.StatusFail {
		t.Errorf("status = %q, want %q", r.Status, model.StatusFail)
	}
	if r.Score == nil || *r.Score != 0 {
		t.Errorf("score = %v, want 0", r.Score)
	}
}

func TestSkipScoreNil(t *testing.T) {
	r := model.Skip("no QA/staging deploy workflow")
	if r.Status != model.StatusSkip {
		t.Errorf("status = %q, want %q", r.Status, model.StatusSkip)
	}
	if r.Score != nil {
		t.Errorf("score = %v, want nil", *r.Score)
	}
	if r.Summary != "no QA/staging deploy workflow" {
		t.Errorf("summary = %q, want the skip reason", r.Summary)
	}
}

func TestErrorScoreNil(t *testing.T) {
	r := model.Error("contract violation: not JSON")
	if r.Status != model.StatusError {
		t.Errorf("status = %q, want %q", r.Status, model.StatusError)
	}
	if r.Score != nil {
		t.Errorf("score = %v, want nil", *r.Score)
	}
	if r.Summary != "contract violation: not JSON" {
		t.Errorf("summary = %q, want the error reason", r.Summary)
	}
}

func TestScoresAreNotShared(t *testing.T) {
	first := model.Pass()
	*first.Score = 0
	if got := *model.Pass().Score; got != 1 {
		t.Errorf("Pass().Score = %v after mutating a previous result, want 1", got)
	}
}

func TestGradedZeroOfN(t *testing.T) {
	r := model.Graded(0, 3)
	if r.Status != model.StatusFail {
		t.Errorf("Graded(0,3).Status = %q, want %q", r.Status, model.StatusFail)
	}
	if r.Score == nil || *r.Score != 0 {
		t.Errorf("Graded(0,3).Score = %v, want 0", r.Score)
	}
}

func TestGradedAll(t *testing.T) {
	r := model.Graded(3, 3)
	if r.Status != model.StatusPass {
		t.Errorf("Graded(3,3).Status = %q, want %q", r.Status, model.StatusPass)
	}
	if r.Score == nil || *r.Score != 1 {
		t.Errorf("Graded(3,3).Score = %v, want 1", r.Score)
	}
}

func TestGradedPartialExact(t *testing.T) {
	r := model.Graded(1, 3)
	if r.Status != model.StatusWarn {
		t.Errorf("Graded(1,3).Status = %q, want %q", r.Status, model.StatusWarn)
	}
	if want := float64(1) / float64(3); r.Score == nil || *r.Score != want {
		t.Errorf("Graded(1,3).Score = %v, want %v", r.Score, want)
	}
}

func TestWarnKeepsScore(t *testing.T) {
	r := model.Warn(0.5)
	if r.Status != model.StatusWarn {
		t.Errorf("Warn(0.5).Status = %q, want %q", r.Status, model.StatusWarn)
	}
	if r.Score == nil || *r.Score != 0.5 {
		t.Errorf("Warn(0.5).Score = %v, want 0.5", r.Score)
	}
}

func TestWarnPanicsAtZero(t *testing.T) {
	assertPanics(t, "Warn(0)", func() { model.Warn(0) })
}

func TestWarnPanicsAtOne(t *testing.T) {
	assertPanics(t, "Warn(1)", func() { model.Warn(1) })
}

func assertPanics(t *testing.T, call string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s did not panic, want a panic for a score outside (0, 1)", call)
		}
	}()
	f()
}

func TestUnavailableScoreNil(t *testing.T) {
	r := model.Unavailable("missing requirement: gh")
	if r.Status != model.StatusUnavailable {
		t.Errorf("status = %q, want %q", r.Status, model.StatusUnavailable)
	}
	if r.Score != nil {
		t.Errorf("score = %v, want nil", *r.Score)
	}
	if r.Summary != "missing requirement: gh" {
		t.Errorf("summary = %q, want the unavailable reason", r.Summary)
	}
}

func TestMetricsBetter(t *testing.T) {
	if got, want := model.LowerIsBetter(83), (model.Metric{Value: 83, Better: model.BetterLower}); got != want {
		t.Errorf("LowerIsBetter(83) = %+v, want %+v", got, want)
	}
	if got, want := model.HigherIsBetter(4), (model.Metric{Value: 4, Better: model.BetterHigher}); got != want {
		t.Errorf("HigherIsBetter(4) = %+v, want %+v", got, want)
	}
	if model.BetterLower != "lower" || model.BetterHigher != "higher" {
		t.Errorf("Better values = %q, %q; want \"lower\", \"higher\"", model.BetterLower, model.BetterHigher)
	}
}
