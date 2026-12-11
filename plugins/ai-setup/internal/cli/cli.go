// Package cli dispatches ai-setup subcommands and maps outcomes to exit codes.
package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/version"
)

const exitUsage = 2

var subcommands = []string{"audit", "report", "ratchet", "baseline", "list", "builtin", "yaml2json", "query", "version"}

// Run executes one ai-setup invocation and returns its exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer, env []string) int {
	if len(args) == 0 {
		return usage(stderr, "missing subcommand")
	}
	switch args[0] {
	case "audit":
		return runAudit(args[1:], stdout, stderr, env)
	case "report":
		return runReport(args[1:], stdout, stderr)
	case "ratchet":
		return runRatchet(args[1:], stdout, stderr)
	case "baseline":
		return runBaseline(args[1:], stdout, stderr)
	case "list":
		return runList(args[1:], stdout, stderr)
	case "builtin":
		return runBuiltin(args[1:], stdout, stderr, env)
	case "yaml2json":
		return runYAML2JSON(args[1:], stdin, stdout, stderr)
	case "query":
		return runQuery(args[1:], stdin, stdout, stderr)
	case "--version", "version":
		return printVersion(stdout)
	}
	return usage(stderr, fmt.Sprintf("unknown subcommand %q", args[0]))
}

func usage(stderr io.Writer, problem string) int {
	fmt.Fprintf(stderr, "ai-setup: %s\nusage: ai-setup <subcommand> [args]\nsubcommands: %s\n", problem, strings.Join(subcommands, ", "))
	return exitUsage
}

func printVersion(stdout io.Writer) int {
	fmt.Fprintf(stdout, "ai-setup %s (%s %s/%s)\n", version.Version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	return 0
}

// checkRepoDir rejects a repository path that is missing or not a directory.
func checkRepoDir(repo string) error {
	info, err := os.Stat(repo)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("repository not found: %s", repo)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s: not a directory", repo)
	}
	return nil
}
