package testbin

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPathUsesEnv(t *testing.T) {
	want := filepath.Join(t.TempDir(), "ai-setup")
	t.Setenv(binEnv, want)

	got, err := Path()
	if err != nil {
		t.Fatalf("Path() error = %v, want nil", err)
	}
	if got != want {
		t.Errorf("Path() = %q, want %q", got, want)
	}
}

func TestPathBuildsWhenUnset(t *testing.T) {
	t.Setenv(binEnv, "")
	t.Setenv("TMPDIR", t.TempDir())

	got, err := Path()
	if err != nil {
		t.Fatalf("Path() error = %v, want nil", err)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("built binary %q missing: %v", got, err)
	}
	var exitErr *exec.ExitError
	if err := exec.Command(got).Run(); err != nil && !errors.As(err, &exitErr) {
		t.Errorf("running built binary: %v, want it to execute", err)
	}
}

func TestBuildOutsideModuleFails(t *testing.T) {
	_, err := build(t.TempDir(), filepath.Join(t.TempDir(), "ai-setup"))
	if err == nil {
		t.Errorf("build outside the module error = nil, want error")
	}
}
