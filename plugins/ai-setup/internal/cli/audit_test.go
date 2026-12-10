package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAuditWritesJSON(t *testing.T) {
	repo := copyFixture(t, failFixtureRepo)
	out := filepath.Join(t.TempDir(), "r.json")

	got := runIn(t, t.TempDir(), nil, "audit", repo, "--offline", "--json", out)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("reading report: %v", err)
	}
	var report map[string]any
	if err := json.Unmarshal(b, &report); err != nil {
		t.Errorf("report = %q, want a JSON object: %v", b, err)
	}
}
