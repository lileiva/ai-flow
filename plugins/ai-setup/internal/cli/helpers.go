package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/yamlx"
)

const (
	yaml2jsonUsage = "usage: ai-setup yaml2json <file|->"
	queryUsage     = "usage: ai-setup query <expr> <file|->"
	stdinName      = "-"
	exitNotFound   = 3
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

func runQuery(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, queryUsage)
		return exitUsage
	}
	expr, name := args[0], args[1]
	path, err := yamlx.ParsePath(expr)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	src, err := readInput(name, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	doc, err := yamlx.ParseDocument(name, src)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %s: %v\n", name, err)
		return exitUsage
	}
	value, found := path.Lookup(doc)
	// A failed stdout write has nowhere better to be reported.
	_, _ = stdout.Write(yamlx.CompactJSON(value))
	if !found {
		return exitNotFound
	}
	return 0
}

// readInput reads the named file, or stdin when name is "-".
func readInput(name string, stdin io.Reader) ([]byte, error) {
	if name == stdinName {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(name)
}
