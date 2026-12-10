package runner

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

const contractViolation = "contract violation"

// assertErrorResult checks that got is an error result that still fits the
// check-result.v1 contract (summary within 200 characters, repo-relative
// evidence) and names no absolute path of the audited repository.
func assertErrorResult(t *testing.T, spec Spec, got model.Result) {
	t.Helper()
	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q (summary: %s)", got.Status, model.StatusError, got.Summary)
	}
	if got.Score != nil {
		t.Errorf("score = %v, want nil", *got.Score)
	}
	b, err := json.Marshal(checkresult.New(got))
	if err != nil {
		t.Fatal(err)
	}
	if err := contracts.Validate(contracts.CheckResultV1, b); err != nil {
		t.Errorf("error result breaks check-result.v1: %v\n%s", err, b)
	}
	if strings.Contains(string(b), spec.Repo) {
		t.Errorf("error result names the repo path %q: %s", spec.Repo, b)
	}
}

// evidenceContaining returns the first evidence message containing want.
func evidenceContaining(t *testing.T, got model.Result, want string) string {
	t.Helper()
	for _, e := range got.Evidence {
		if strings.Contains(e.Message, want) {
			return e.Message
		}
	}
	t.Fatalf("evidence = %+v, want a message containing %q", got.Evidence, want)
	return ""
}

func runScript(t *testing.T, script string) (Spec, model.Result) {
	t.Helper()
	spec := scriptSpec(t, script)
	return spec, RunOne(context.Background(), spec)
}

func TestRunOneNonJSONContractViolation(t *testing.T) {
	spec, got := runScript(t, "garbage.sh")

	assertErrorResult(t, spec, got)
	evidenceContaining(t, got, contractViolation)
}

func TestRunOneTwoDocumentsViolation(t *testing.T) {
	spec, got := runScript(t, "two-json.sh")

	assertErrorResult(t, spec, got)
	evidenceContaining(t, got, contractViolation)
}

func TestRunOneSchemaViolation(t *testing.T) {
	spec, got := runScript(t, "bad-schema.sh")

	assertErrorResult(t, spec, got)
	if !strings.HasPrefix(got.Summary, contractViolation) {
		t.Errorf("summary = %q, want prefix %q", got.Summary, contractViolation)
	}
	if !strings.Contains(got.Summary, "/score") {
		t.Errorf("summary = %q, want it to name the offending field /score", got.Summary)
	}
	evidenceContaining(t, got, contractViolation)
}

func TestRunOneNonZeroExitIsError(t *testing.T) {
	spec, got := runScript(t, "exit3.sh")

	assertErrorResult(t, spec, got)
	if !strings.Contains(got.Summary, "exit status 3") {
		t.Errorf("summary = %q, want it to contain %q", got.Summary, "exit status 3")
	}
}

func TestRunOneNonZeroExitKeepsStderrTail(t *testing.T) {
	spec, got := runScript(t, "stderr-tail.sh")

	assertErrorResult(t, spec, got)
	tail := evidenceContaining(t, got, "TAIL-OF-STDERR")
	if len(tail) > stderrTailBytes {
		t.Errorf("stderr evidence is %d bytes, want at most %d", len(tail), stderrTailBytes)
	}
	if strings.Contains(tail, "HEAD-OF-STDERR") {
		t.Errorf("stderr evidence keeps the head of stderr, want only its tail")
	}
}

func TestRunOneStdoutOverLimitError(t *testing.T) {
	spec, got := runScript(t, "big.sh")

	assertErrorResult(t, spec, got)
	if !strings.Contains(got.Summary, "1 MiB") {
		t.Errorf("summary = %q, want it to name the 1 MiB stdout limit", got.Summary)
	}
}

func TestRunOneAbsoluteEvidenceRejected(t *testing.T) {
	spec, got := runScript(t, "abs-evidence.sh")

	assertErrorResult(t, spec, got)
	evidenceContaining(t, got, contractViolation)
}

func TestRunOneDotDotEvidenceRejected(t *testing.T) {
	spec, got := runScript(t, "dotdot-evidence.sh")

	assertErrorResult(t, spec, got)
	evidenceContaining(t, got, contractViolation)
}

func TestRunOneStartFailureNamesNoAbsolutePath(t *testing.T) {
	spec := scriptSpec(t, "garbage.sh")
	spec.Argv = []string{spec.Repo + "/no-such-check"}

	got := RunOne(context.Background(), spec)

	assertErrorResult(t, spec, got)
	if !strings.Contains(got.Summary, "no-such-check") {
		t.Errorf("summary = %q, want it to name the check command", got.Summary)
	}
}

func TestRunOneLongViolationSummaryTruncated(t *testing.T) {
	spec, got := runScript(t, "many-violations.sh")

	assertErrorResult(t, spec, got)
	if n := len([]rune(got.Summary)); n != summaryLimit {
		t.Errorf("summary has %d characters, want it cut at %d: %q", n, summaryLimit, got.Summary)
	}
	if detail := evidenceContaining(t, got, "/evidence/7/path"); len([]rune(detail)) <= summaryLimit {
		t.Errorf("evidence = %q, want the full violation", detail)
	}
}
