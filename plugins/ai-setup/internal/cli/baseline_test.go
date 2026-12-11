package cli_test

import (
	"os"
	"path/filepath"
	"testing"
)

// defaultBaseline is where `baseline --update` writes inside the repo.
const defaultBaseline = ".ai-setup/baseline.json"

func TestBaselineUpdateCreatesFile(t *testing.T) {
	repo := t.TempDir()

	got := runIn(t, t.TempDir(), nil, "baseline", "--update", repo)

	if got.exit != 0 {
		t.Errorf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	if _, err := os.Stat(filepath.Join(repo, defaultBaseline)); err != nil {
		t.Fatalf("baseline file missing: %v", err)
	}
}
