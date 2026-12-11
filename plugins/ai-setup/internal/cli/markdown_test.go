package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditMDWritesFile(t *testing.T) {
	md := filepath.Join(t.TempDir(), "r.md")

	got := runIn(t, t.TempDir(), nil, "audit", copyFixture(t, failFixtureRepo), "--offline", "--md", md)

	if got.exit != 0 {
		t.Fatalf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
	b, err := os.ReadFile(md)
	if err != nil {
		t.Fatalf("r.md missing: %v", err)
	}
	if len(b) == 0 {
		t.Errorf("r.md is empty, want a Markdown report")
	}
}

func TestAuditMDWithoutJSONPrintsNoJSON(t *testing.T) {
	md := filepath.Join(t.TempDir(), "r.md")

	got := runIn(t, t.TempDir(), nil, "audit", copyFixture(t, failFixtureRepo), "--offline", "--md", md)

	if got.exit != 0 || got.stdout != "" {
		t.Errorf("exit = %d, stdout = %q, want 0 and no JSON on stdout when only --md is given", got.exit, got.stdout)
	}
}

func TestAuditMDIntoMissingDirExits2(t *testing.T) {
	md := filepath.Join(t.TempDir(), "missing", "r.md")

	got := runIn(t, t.TempDir(), nil, "audit", copyFixture(t, failFixtureRepo), "--offline", "--json", filepath.Join(t.TempDir(), "r.json"), "--md", md)

	if got.exit != 2 || !strings.Contains(got.stderr, md) {
		t.Errorf("exit = %d, stderr = %q, want 2 naming %s", got.exit, got.stderr, md)
	}
}
