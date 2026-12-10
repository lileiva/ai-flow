package cli_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const yaml2jsonUsage = "usage: ai-setup yaml2json <file|->"

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
	return path
}

func TestYAML2JSONPrintsSortedCompactJSON(t *testing.T) {
	file := writeFile(t, "in.yaml", "b: x\na: [1,2]\n")

	got := run(t, "yaml2json", file)

	if got.stdout != "{\"a\":[1,2],\"b\":\"x\"}\n" {
		t.Errorf("stdout = %q, want %q", got.stdout, "{\"a\":[1,2],\"b\":\"x\"}\n")
	}
	if got.exit != 0 || got.stderr != "" {
		t.Errorf("exit = %d, stderr = %q, want 0 and empty", got.exit, got.stderr)
	}
}

func runWithStdin(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running %s: %v", bin, err)
	}
	return result{exit: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

func assertExit2(t *testing.T, got result, wantInStderr string) {
	t.Helper()
	if got.exit != 2 {
		t.Errorf("exit = %d, want 2", got.exit)
	}
	if got.stdout != "" {
		t.Errorf("stdout = %q, want empty", got.stdout)
	}
	if !strings.Contains(got.stderr, wantInStderr) {
		t.Errorf("stderr = %q, want it to contain %q", got.stderr, wantInStderr)
	}
	if strings.Contains(got.stderr, "panic") {
		t.Errorf("stderr = %q, want no panic", got.stderr)
	}
}

func TestYAML2JSONStdinDash(t *testing.T) {
	got := runWithStdin(t, "on: push\n", "yaml2json", "-")

	if got.stdout != "{\"on\":\"push\"}\n" {
		t.Errorf("stdout = %q, want %q", got.stdout, "{\"on\":\"push\"}\n")
	}
	if got.exit != 0 {
		t.Errorf("exit = %d, want 0 (stderr: %s)", got.exit, got.stderr)
	}
}

func TestYAML2JSONInvalidExits2WithLine(t *testing.T) {
	file := writeFile(t, "bad.yaml", "a: 1\nb: [\n")

	got := run(t, "yaml2json", file)

	assertExit2(t, got, "bad.yaml: yaml: line 2:")
}

func TestYAML2JSONMissingFileExits2(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.yaml")

	got := run(t, "yaml2json", missing)

	assertExit2(t, got, "missing.yaml")
}

func TestYAML2JSONWrongArgCountExits2WithUsage(t *testing.T) {
	for name, args := range map[string][]string{
		"no file":   {"yaml2json"},
		"two files": {"yaml2json", "a.yaml", "b.yaml"},
	} {
		t.Run(name, func(t *testing.T) {
			assertExit2(t, run(t, args...), yaml2jsonUsage)
		})
	}
}
