package cli

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

const reportUsage = "usage: ai-setup report <report.json> [--md <file|->]"

// runReport renders the Markdown of a saved report.v1 without running any
// check.
func runReport(args []string, stdout, stderr io.Writer) int {
	path, mdOut, ok := parseReport(args, stderr)
	if !ok {
		return exitUsage
	}
	doc, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	r, err := report.Parse(doc)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %s: %v\n", path, err)
		return exitUsage
	}
	if err := writeOutput(mdOut, report.Markdown(r), stdout); err != nil {
		fmt.Fprintf(stderr, "ai-setup: writing report: %v\n", err)
		return exitUsage
	}
	return 0
}

// parseReport reads `<report.json> [--md <file|->]`; on a usage error it
// reports to stderr and returns false.
func parseReport(args []string, stderr io.Writer) (path, mdOut string, ok bool) {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, reportUsage)
		fs.PrintDefaults()
	}
	fs.StringVar(&mdOut, "md", stdoutPath, "write the Markdown report to `file` (- for stdout)")
	if len(args) == 0 {
		fs.Usage()
		return "", "", false
	}
	if err := fs.Parse(args[1:]); err != nil {
		return "", "", false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "ai-setup: unexpected argument %q\n", fs.Arg(0))
		fs.Usage()
		return "", "", false
	}
	return args[0], mdOut, true
}
