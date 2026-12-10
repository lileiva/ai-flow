package packs_test

import (
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
)

func TestLoadEmbeddedReturnsPacks(t *testing.T) {
	got, err := packs.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded() error = %v, want nil", err)
	}
	if len(got) < 1 {
		t.Errorf("len = %d, want >= 1", len(got))
	}
}
