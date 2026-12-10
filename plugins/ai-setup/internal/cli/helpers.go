package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/yamlx"
)

const (
	yaml2jsonUsage = "usage: ai-setup yaml2json <file|->"
	stdinName      = "-"
)

func runYAML2JSON(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, yaml2jsonUsage)
		return exitUsage
	}
	src, err := readInput(args[0], stdin)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	out, err := yamlx.ToJSON(src)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %s: %v\n", args[0], err)
		return exitUsage
	}
	// A failed stdout write has nowhere better to be reported.
	_, _ = stdout.Write(out)
	return 0
}

// readInput reads the named file, or stdin when name is "-".
func readInput(name string, stdin io.Reader) ([]byte, error) {
	if name == stdinName {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(name)
}
