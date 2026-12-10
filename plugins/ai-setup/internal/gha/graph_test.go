package gha_test

import (
	"slices"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/gha"
)

func ancestorIDs(wf gha.Workflow, jobID string) []string {
	var ids []string
	for _, job := range wf.Jobs {
		if job.ID == jobID {
			for _, dep := range gha.Ancestors(wf, job) {
				ids = append(ids, dep.ID)
			}
		}
	}
	return ids
}

func TestAncestorsListsEachJobOnceEvenOnCycles(t *testing.T) {
	wf := gha.Workflow{Jobs: []gha.Job{
		{ID: "a", Needs: []string{"b"}},
		{ID: "b", Needs: []string{"a"}},
		{ID: "deploy", Needs: []string{"a", "b"}},
	}}

	got := ancestorIDs(wf, "deploy")

	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Ancestors(deploy) = %q, want [a b]", got)
	}
}

func TestAncestorsIgnoresUnknownNeeds(t *testing.T) {
	wf := gha.Workflow{Jobs: []gha.Job{{ID: "deploy", Needs: []string{"ghost"}}}}

	if got := ancestorIDs(wf, "deploy"); len(got) != 0 {
		t.Errorf("Ancestors(needs ghost) = %q, want none", got)
	}
}
