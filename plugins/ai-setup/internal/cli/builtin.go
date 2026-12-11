package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/checkresult"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

// repoEnv names the audited repository; the runner sets it, and without it
// the builtin inspects the current directory.
const repoEnv = "AI_SETUP_REPO"

// optionsEnv holds the check's options as a JSON object; unset means none.
const optionsEnv = "AI_SETUP_OPTIONS"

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
	options, err := decodeOptions(getenv(env, optionsEnv))
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %s: %v\n", optionsEnv, err)
		return exitUsage
	}
	root := getenv(env, repoEnv)
	if root == "" {
		root = "."
	}
	// The doc holds only strings, ints and a finite score, so encoding cannot
	// fail; a failed write leaves stdout empty, which the runner
	// records as a contract violation.
	_ = json.NewEncoder(stdout).Encode(checkresult.New(check(repofs.Open(root), options)))
	return 0
}

func decodeOptions(src string) (model.Options, error) {
	if src == "" {
		return nil, nil
	}
	var options model.Options
	err := json.Unmarshal([]byte(src), &options)
	return options, err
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
