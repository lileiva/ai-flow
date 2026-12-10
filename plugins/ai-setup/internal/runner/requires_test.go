package runner

import (
	"context"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const missingBinary = "ai-setup-definitely-missing"

func TestRequiresMissingBinaryUnavailable(t *testing.T) {
	spec := scriptSpec(t, "env.sh")
	spec.Requires = []string{missingBinary}

	got := RunOne(context.Background(), spec)

	if got.Status != model.StatusUnavailable {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusUnavailable)
	}
}
