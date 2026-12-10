package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

// repoEnv names the audited repository; the runner sets it, and without it
// the builtin inspects the current directory.
const repoEnv = "AI_SETUP_REPO"

func runBuiltin(args []string, stdout, stderr io.Writer, env []string) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: ai-setup builtin <check-id>")
		return exitUsage
	}
	check, ok := builtin.Lookup(args[0])
	if !ok {
		fmt.Fprintf(stderr, "ai-setup: unknown builtin check %q\n", args[0])
		return exitUsage
	}
	root := getenv(env, repoEnv)
	if root == "" {
		root = "."
	}
	// The doc holds only strings, ints and a finite score, so encoding cannot
	// fail; a failed write leaves stdout empty, which the runner
	// records as a contract violation.
	_ = json.NewEncoder(stdout).Encode(newCheckResultDoc(check(repofs.Open(root), nil)))
	return 0
}

// checkResultDoc is the check-result.v1 wire shape: score and summary are
// always present (score null when the check did not score), evidence is
// always an array, and an empty recipe or zero line is omitted.
type checkResultDoc struct {
	SchemaVersion int           `json:"schemaVersion"`
	Status        model.Status  `json:"status"`
	Score         *float64      `json:"score"`
	Summary       string        `json:"summary"`
	Evidence      []evidenceDoc `json:"evidence"`
	Recipe        string        `json:"recipe,omitempty"`
}

type evidenceDoc struct {
	Path    string `json:"path"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

func newCheckResultDoc(r model.Result) checkResultDoc {
	evidence := make([]evidenceDoc, 0, len(r.Evidence))
	for _, e := range r.Evidence {
		evidence = append(evidence, evidenceDoc{Path: e.Path, Line: e.Line, Message: e.Message})
	}
	return checkResultDoc{
		SchemaVersion: 1,
		Status:        r.Status,
		Score:         r.Score,
		Summary:       r.Summary,
		Evidence:      evidence,
		Recipe:        r.Recipe,
	}
}

// getenv returns the last value of key in env, as the process environment
// resolves duplicates.
func getenv(env []string, key string) string {
	value := ""
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == key {
			value = v
		}
	}
	return value
}
