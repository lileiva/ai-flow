package conformance_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/conformance"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/runner"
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
	var ids []string
	for _, c := range loadChecks(t, packsRoot) {
		ids = append(ids, c.ID)
	}
	return ids
}

func loadChecks(t *testing.T, packsRoot string) []packs.Check {
	t.Helper()
	all, err := packs.Load(os.DirFS(packsRoot))
	if err != nil {
		t.Fatalf("loading packs in %s: %v", packsRoot, err)
	}
	var checks []packs.Check
	for _, p := range all {
		checks = append(checks, p.Checks...)
	}
	if len(checks) == 0 {
		t.Fatalf("no checks in %s, want at least one", packsRoot)
	}
	return checks
}

// extendedChecks are the checks that need gh or the network, so their cases
// run without --offline.
func extendedChecks(t *testing.T, packsRoot string) map[string]bool {
	t.Helper()
	extended := map[string]bool{}
	for _, c := range loadChecks(t, packsRoot) {
		extended[c.ID] = !runner.IsOffline(c.Requires)
	}
	return extended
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
	extended := extendedChecks(t, packsRoot)
	for _, c := range cases {
		t.Run(c.CheckID+"/"+c.Status+"/"+c.Name, func(t *testing.T) {
			verifyCase(t, c, extended[c.CheckID], auditArgs...)
		})
	}
}

func verifyCase(t *testing.T, c conformance.Case, extended bool, auditArgs ...string) {
	t.Helper()
	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(c.Dir)); err != nil {
		t.Fatalf("copying fixture %s: %v", c.Dir, err)
	}

	stdout, stderr, exit := runAudit(t, repo, c.CheckID, extended, auditArgs...)
	if exit != 0 {
		t.Fatalf("%s %s/%s: audit exit = %d, want 0\nstderr: %s", c.CheckID, c.Status, c.Name, exit, stderr)
	}
	for _, msg := range conformance.Verify(c, stdout, repo) {
		t.Error(msg)
	}
}

// ghStubDir holds the gh stand-in that extended checks reach through PATH;
// it answers from the .gh-stub.json of the case being audited.
const ghStubDir = "testdata/bin"

// runAudit audits repo for checkID, offline unless the check is extended.
func runAudit(t *testing.T, repo, checkID string, extended bool, extraArgs ...string) (stdout []byte, stderr string, exit int) {
	t.Helper()
	stubDir, err := filepath.Abs(ghStubDir)
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	args := []string{"audit", repo, "--check", checkID, "--json", "-"}
	if !extended {
		args = append(args, "--offline")
	}
	cmd := exec.Command(bin, append(args, extraArgs...)...)
	cmd.Env = append(os.Environ(), "PATH="+stubDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err = cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running %s: %v", bin, err)
	}
	return out.Bytes(), errOut.String(), cmd.ProcessState.ExitCode()
}
