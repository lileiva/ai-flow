package gha_test

import (
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
)

func TestIsDeployByJobUses(t *testing.T) {
	wf := gha.Workflow{
		Path: ".github/workflows/staging.yml",
		Name: "Staging",
		Jobs: []gha.Job{
			{ID: "lint"},
			{ID: "ship", Uses: "example-org/reusable-workflows/.github/workflows/deploy.yml@main"},
		},
	}
	if !gha.IsDeploy(wf) {
		t.Errorf("IsDeploy(job uses deploy.yml) = false, want true")
	}
}

func TestIsDeployFalseWithoutDeploySignal(t *testing.T) {
	wf := gha.Workflow{Path: ".github/workflows/ci.yml", Name: "CI", Jobs: []gha.Job{{ID: "test"}}}
	if gha.IsDeploy(wf) {
		t.Errorf("IsDeploy(ci.yml) = true, want false")
	}
}
