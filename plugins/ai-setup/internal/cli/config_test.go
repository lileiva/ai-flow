package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditConfigFlagIsRead(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	writeRepoFile(t, filepath.Dir(config), filepath.Base(config), "{not json")

	got := runIn(t, t.TempDir(), nil, "audit", t.TempDir(), "--offline", "--config", config)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2\nstderr: %s", got.exit, got.stderr)
	}
	if !strings.Contains(got.stderr, config) {
		t.Errorf("stderr = %q, want it to name the config file %s", got.stderr, config)
	}
}

func TestAuditConfigFlagMissingFileExits2(t *testing.T) {
	config := filepath.Join(t.TempDir(), "missing.json")

	got := runIn(t, t.TempDir(), nil, "audit", t.TempDir(), "--offline", "--config", config)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2\nstderr: %s", got.exit, got.stderr)
	}
	if !strings.Contains(got.stderr, config) {
		t.Errorf("stderr = %q, want it to name the missing config file %s", got.stderr, config)
	}
}

func TestAuditConfigFlagValidRuns(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	writeRepoFile(t, filepath.Dir(config), filepath.Base(config), `{"schemaVersion": 1}`)

	got := runIn(t, t.TempDir(), nil, "audit", t.TempDir(), "--offline", "--config", config)

	if got.exit != 0 {
		t.Errorf("exit = %d, want 0\nstderr: %s", got.exit, got.stderr)
	}
}
