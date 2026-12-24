package cli_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func assertPrintsVersion(t *testing.T, got result) {
	t.Helper()
	if got.exit != 0 {
		t.Errorf("exit = %d, want 0 (stderr: %s)", got.exit, got.stderr)
	}
	if !strings.Contains(got.stdout, "0.1.3") {
		t.Errorf("stdout = %q, want contains %q", got.stdout, "0.1.3")
	}
	want := fmt.Sprintf("ai-setup 0.1.3 (%s %s/%s)\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	if got.stdout != want {
		t.Errorf("stdout = %q, want %q", got.stdout, want)
	}
	if got.stderr != "" {
		t.Errorf("stderr = %q, want empty", got.stderr)
	}
}

func TestVersionFlagPrintsVersion(t *testing.T) {
	assertPrintsVersion(t, run(t, "--version"))
}

func TestVersionSubcommand(t *testing.T) {
	assertPrintsVersion(t, run(t, "version"))
}

func TestUnknownSubcommandListsVersion(t *testing.T) {
	got := run(t, "foo")

	if !strings.Contains(got.stderr, "query, version") {
		t.Errorf("stderr = %q, want the subcommand list to include version", got.stderr)
	}
}
