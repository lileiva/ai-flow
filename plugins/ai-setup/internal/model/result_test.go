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
