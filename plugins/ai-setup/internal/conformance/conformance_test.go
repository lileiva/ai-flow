package conformance_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/conformance"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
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

// examplePacks holds third-party packs, run through --packs-dir exactly as
// a user's packs would be.
const examplePacks = "testdata/packs"

func TestConformance(t *testing.T) {
	runConformance(t, officialPacks)
}

func TestConformanceThirdPartyPacks(t *testing.T) {
	runConformance(t, examplePacks, "--packs-dir", examplePacks)
}

// packRoots are every packs root the conformance suite runs.
var packRoots = []string{officialPacks, examplePacks}

func TestOfficialChecksHavePassAndFail(t *testing.T) {
	for _, root := range packRoots {
		cases, err := conformance.Cases(root)
		if err != nil {
			t.Fatalf("Cases(%s) error = %v, want nil", root, err)
		}
		for _, msg := range conformance.MissingFixtures(cases, checkIDs(t, root)) {
			t.Errorf("%s: %s", root, msg)
		}
	}
}

func TestOfficialTreeValid(t *testing.T) {
	for _, root := range packRoots {
		for _, msg := range conformance.ValidateTree(root) {
			t.Error(msg)
		}
	}
}

func checkIDs(t *testing.T, packsRoot string) []string {
	t.Helper()
	all, err := packs.Load(os.DirFS(packsRoot))
	if err != nil {
		t.Fatalf("loading packs in %s: %v", packsRoot, err)
	}
	var ids []string
	for _, p := range all {
		for _, c := range p.Checks {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		t.Fatalf("no checks in %s, want at least one", packsRoot)
	}
	return ids
}

func runConformance(t *testing.T, packsRoot string, auditArgs ...string) {
	t.Helper()
	cases, err := conformance.Cases(packsRoot)
	if err != nil {
		t.Fatalf("Cases(%s) error = %v, want nil", packsRoot, err)
	}
	if len(cases) == 0 {
		t.Fatalf("len(cases) = 0, want at least one conformance case in %s", packsRoot)
	}
	for _, c := range cases {
		t.Run(c.CheckID+"/"+c.Status+"/"+c.Name, func(t *testing.T) {
			verifyCase(t, c, auditArgs...)
		})
	}
}

func verifyCase(t *testing.T, c conformance.Case, auditArgs ...string) {
	t.Helper()
	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(c.Dir)); err != nil {
		t.Fatalf("copying fixture %s: %v", c.Dir, err)
	}

	stdout, stderr, exit := runAudit(t, repo, c.CheckID, auditArgs...)
	if exit != 0 {
		t.Fatalf("%s %s/%s: audit exit = %d, want 0\nstderr: %s", c.CheckID, c.Status, c.Name, exit, stderr)
	}
	for _, msg := range conformance.Verify(c, stdout, repo) {
		t.Error(msg)
	}
}

func runAudit(t *testing.T, repo, checkID string, extraArgs ...string) (stdout []byte, stderr string, exit int) {
	t.Helper()
	var out, errOut bytes.Buffer
	args := append([]string{"audit", repo, "--offline", "--check", checkID, "--json", "-"}, extraArgs...)
	cmd := exec.Command(bin, args...)
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running %s: %v", bin, err)
	}
	return out.Bytes(), errOut.String(), cmd.ProcessState.ExitCode()
}
