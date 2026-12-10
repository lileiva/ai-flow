package conformance_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/conformance"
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

type auditReport struct {
	Checks []checkEntry `json:"checks"`
}

type checkEntry struct {
	ID       string     `json:"id"`
	Status   string     `json:"status"`
	Evidence []evidence `json:"evidence"`
}

type evidence struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Message string `json:"message"`
}

func TestConformance(t *testing.T) {
	t.Skip("tracer en progreso: quitar en 0.16")
	cases, err := conformance.Cases(officialPacks)
	if err != nil {
		t.Fatalf("Cases(%s) error = %v, want nil", officialPacks, err)
	}
	if len(cases) == 0 {
		t.Fatalf("len(cases) = 0, want at least one conformance case")
	}
	for _, c := range cases {
		t.Run(c.CheckID+"/"+c.Status+"/"+c.Name, func(t *testing.T) {
			verifyCase(t, c)
		})
	}
}

func verifyCase(t *testing.T, c conformance.Case) {
	t.Helper()
	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(c.Dir)); err != nil {
		t.Fatalf("copying fixture %s: %v", c.Dir, err)
	}

	stdout, stderr, exit := runAudit(t, repo, c.CheckID)
	if exit != 0 {
		t.Fatalf("%s/%s/%s: audit exit = %d, want 0\nstderr: %s", c.CheckID, c.Status, c.Name, exit, stderr)
	}
	var report auditReport
	if err := json.Unmarshal(stdout, &report); err != nil {
		t.Fatalf("audit stdout is not a report: %v\n%s", err, stdout)
	}
	entry, ok := findEntry(report, c.CheckID)
	if !ok {
		t.Fatalf("checks = %+v, want an entry for %s", report.Checks, c.CheckID)
	}
	if entry.Status != c.Status {
		t.Errorf("status = %q, want %q", entry.Status, c.Status)
	}
	for _, want := range c.Expect.EvidencePaths {
		if !hasEvidencePath(entry, want) {
			t.Errorf("evidence = %+v, want a path %q", entry.Evidence, want)
		}
	}
	for _, e := range entry.Evidence {
		if strings.Contains(e.Path, repo) {
			t.Errorf("evidence path = %q, want it relative to the repo, not under %s", e.Path, repo)
		}
	}
}

func runAudit(t *testing.T, repo, checkID string) (stdout []byte, stderr string, exit int) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := exec.Command(bin, "audit", repo, "--offline", "--check", checkID, "--json", "-")
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running %s: %v", bin, err)
	}
	return out.Bytes(), errOut.String(), cmd.ProcessState.ExitCode()
}

func findEntry(report auditReport, checkID string) (checkEntry, bool) {
	for _, entry := range report.Checks {
		if entry.ID == checkID {
			return entry, true
		}
	}
	return checkEntry{}, false
}

func hasEvidencePath(entry checkEntry, path string) bool {
	for _, e := range entry.Evidence {
		if e.Path == path {
			return true
		}
	}
	return false
}
