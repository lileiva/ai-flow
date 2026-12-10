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

func jobIDs(jobs []gha.Job) []string {
	var ids []string
	for _, job := range jobs {
		ids = append(ids, job.ID)
	}
	return ids
}

func TestDeployJobs(t *testing.T) {
	tests := []struct {
		name string
		jobs []gha.Job
		want []string
	}{
		{"job calling a deploy workflow", []gha.Job{
			{ID: "test", Steps: []gha.Step{{Run: "npm test"}}},
			{ID: "ship", Uses: "example-org/reusable-workflows/.github/workflows/deploy.yml@main"},
		}, []string{"ship"}},
		{"job running a deploy command", []gha.Job{
			{ID: "build", Steps: []gha.Step{{Run: "docker build -t api ."}}},
			{ID: "release", Steps: []gha.Step{{Run: "echo start"}, {Run: "kubectl apply -f k8s/"}}},
			{ID: "notify", Steps: []gha.Step{{Run: "echo done"}}},
		}, []string{"release"}},
		{"both kinds in document order", []gha.Job{
			{ID: "push-image", Steps: []gha.Step{{Run: "docker push example/api:1"}}},
			{ID: "ship", Uses: "./.github/workflows/deploy-k8s.yml"},
		}, []string{"push-image", "ship"}},
		{"every job when none deploys explicitly", []gha.Job{
			{ID: "build", Steps: []gha.Step{{Run: "make"}}},
			{ID: "upload", Steps: []gha.Step{{Run: "./scripts/release.sh"}}},
		}, []string{"build", "upload"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := jobIDs(gha.DeployJobs(gha.Workflow{Jobs: tt.jobs}))
			if !slices.Equal(got, tt.want) {
				t.Errorf("DeployJobs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAncestorsFollowsNeedsTransitively(t *testing.T) {
	wf := gha.Workflow{Jobs: []gha.Job{
		{ID: "test"},
		{ID: "build", Needs: []string{"test"}},
		{ID: "unrelated"},
		{ID: "deploy", Needs: []string{"build"}},
	}}

	if got := ancestorIDs(wf, "deploy"); !slices.Equal(got, []string{"build", "test"}) {
		t.Errorf("Ancestors(deploy) = %q, want [build test]", got)
	}
}

func descendantIDs(wf gha.Workflow, jobID string) []string {
	var ids []string
	for _, job := range wf.Jobs {
		if job.ID == jobID {
			for _, dep := range gha.Descendants(wf, job) {
				ids = append(ids, dep.ID)
			}
		}
	}
	return ids
}

func TestDescendantsFollowsNeedsTransitively(t *testing.T) {
	wf := gha.Workflow{Jobs: []gha.Job{
		{ID: "build"},
		{ID: "deploy", Needs: []string{"build"}},
		{ID: "smoke", Needs: []string{"deploy"}},
		{ID: "notify", Needs: []string{"smoke", "deploy"}},
		{ID: "lint"},
	}}

	got := descendantIDs(wf, "deploy")

	if !slices.Equal(got, []string{"smoke", "notify"}) {
		t.Errorf("Descendants(deploy) = %q, want [smoke notify]", got)
	}
}

func TestDescendantsListsEachJobOnceEvenOnCycles(t *testing.T) {
	wf := gha.Workflow{Jobs: []gha.Job{
		{ID: "deploy"},
		{ID: "a", Needs: []string{"deploy", "b"}},
		{ID: "b", Needs: []string{"a"}},
	}}

	got := descendantIDs(wf, "deploy")

	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Descendants(deploy) = %q, want [a b]", got)
	}
}
