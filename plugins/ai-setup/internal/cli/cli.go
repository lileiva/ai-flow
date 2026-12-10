// Package cli dispatches ai-setup subcommands and maps outcomes to exit codes.
package cli

import (
	"fmt"
	"io"
	"strings"
)

const exitUsage = 2

var subcommands = []string{"audit", "report", "ratchet", "baseline", "list", "builtin", "yaml2json", "query"}

// Run executes one ai-setup invocation and returns its exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer, env []string) int {
	if len(args) == 0 {
		return usage(stderr, "missing subcommand")
	}
	switch args[0] {
	case "audit":
		return runAudit(args[1:], stdout, stderr)
	case "builtin":
		return runBuiltin(args[1:], stdout, stderr, env)
	}
	return usage(stderr, fmt.Sprintf("unknown subcommand %q", args[0]))
}

func usage(stderr io.Writer, problem string) int {
	fmt.Fprintf(stderr, "ai-setup: %s\nusage: ai-setup <subcommand> [args]\nsubcommands: %s\n", problem, strings.Join(subcommands, ", "))
	return exitUsage
}
