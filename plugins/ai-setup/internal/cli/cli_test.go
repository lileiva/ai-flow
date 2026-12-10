package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/testbin"
)

var bin string

func TestMain(m *testing.M) {
	path, err := testbin.Path()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin = path
	os.Exit(m.Run())
}

type result struct {
	exit           int
	stdout, stderr string
}

func run(t *testing.T, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running %s: %v", bin, err)
	}
	return result{exit: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

func TestUnknownSubcommandExits2(t *testing.T) {
	got := run(t, "foo")

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	for _, sub := range []string{"audit", "report", "ratchet", "baseline", "list", "builtin", "yaml2json", "query"} {
		if !strings.Contains(got.stderr, sub) {
			t.Errorf("stderr = %q, want it to list %q", got.stderr, sub)
		}
	}
}

func TestNoSubcommandExits2WithUsage(t *testing.T) {
	got := run(t)

	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if !strings.Contains(got.stderr, "usage: ai-setup") {
		t.Errorf("stderr = %q, want usage", got.stderr)
	}
	if strings.Contains(got.stderr, "panic") {
		t.Errorf("stderr = %q, want no panic", got.stderr)
	}
}
