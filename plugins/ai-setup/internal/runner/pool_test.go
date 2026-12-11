package runner

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

func TestRunAllSameResultAsSequential(t *testing.T) {
	var specs []Spec
	for _, script := range []string{"garbage.sh", "exit3.sh", "abs-evidence.sh", "marker.sh", "two-json.sh", "stderr-tail.sh"} {
		specs = append(specs, scriptSpec(t, script))
	}
	var sequential []model.Result
	for _, s := range specs {
		sequential = append(sequential, RunOne(context.Background(), s))
	}

	for _, workers := range []int{1, 4, 8} {
		if got := RunAll(context.Background(), specs, workers); !reflect.DeepEqual(got, sequential) {
			t.Errorf("RunAll(%d workers) = %+v, want the sequential results in spec order %+v", workers, got, sequential)
		}
	}
}

func TestRunAllRunsConcurrently(t *testing.T) {
	specs := []Spec{scriptSpec(t, "nap.sh"), scriptSpec(t, "nap.sh"), scriptSpec(t, "nap.sh")}

	start := time.Now()
	got := RunAll(context.Background(), specs, len(specs))
	elapsed := time.Since(start)

	if elapsed >= 2*time.Second {
		t.Errorf("elapsed = %v for three 1s checks on three workers, want < 2s", elapsed)
	}
	if len(got) != len(specs) {
		t.Fatalf("results = %+v, want %d", got, len(specs))
	}
	for i, r := range got {
		if r.Status != model.StatusPass {
			t.Errorf("result %d = %+v, want pass", i, r)
		}
	}
}
