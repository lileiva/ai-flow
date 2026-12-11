package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/baseline"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/config"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
)

const baselineUsage = "usage: ai-setup baseline --update <repo> [--report <file>] [--baseline <file>] [--config <file>] [--packs-dir <dir>]..."

// defaultBaselinePath is where the baseline lives inside the audited repo.
const defaultBaselinePath = ".ai-setup/baseline.json"

type baselineOptions struct {
	repo     string
	update   bool
	report   string
	baseline string
	config   string
	packDirs stringList
}

// runBaseline writes the offline scores of an audit, or of the saved
// report --report names, as the repo's baseline.
func runBaseline(args []string, stdout, stderr io.Writer) int {
	opts, ok := parseBaseline(args, stderr)
	if !ok {
		return exitUsage
	}
	if err := checkRepoDir(opts.repo); err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	cfg, err := config.Load(opts.repo, opts.config)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: config: %v\n", err)
		return exitUsage
	}
	r, err := offlineReport(opts, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	path := baselinePath(opts.repo, opts.baseline, cfg)
	if err := writeBaseline(path, baseline.FromReport(r).Encode(), stdout); err != nil {
		fmt.Fprintf(stderr, "ai-setup: writing baseline: %v\n", err)
		return exitUsage
	}
	return 0
}

// parseBaseline reads `--update <repo> [flags]`, accepting the flags on
// either side of the repo; on a usage error it reports to stderr and
// returns false.
func parseBaseline(args []string, stderr io.Writer) (baselineOptions, bool) {
	var opts baselineOptions
	fs := repoFlagSet("baseline", baselineUsage, &opts, stderr)
	fs.BoolVar(&opts.update, "update", false, "write the baseline (required: the baseline changes only on request)")
	if !parseRepoArgs(fs, args, &opts, stderr) {
		return opts, false
	}
	if !opts.update {
		fmt.Fprintln(stderr, "ai-setup: baseline needs --update to write the baseline")
		fs.Usage()
		return opts, false
	}
	return opts, true
}

// repoFlagSet is the flag set baseline and ratchet share: where the scores
// come from, where the baseline lives, the config and the packs.
func repoFlagSet(name, usage string, opts *baselineOptions, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, usage)
		fs.PrintDefaults()
	}
	fs.StringVar(&opts.report, "report", "", "take the scores from this saved report `file` instead of auditing")
	fs.StringVar(&opts.baseline, "baseline", "", "use the baseline `file` instead of the config's or <repo>/"+defaultBaselinePath)
	fs.StringVar(&opts.config, "config", "", "read the config from `file` instead of <repo>/"+config.FileName)
	fs.Var(&opts.packDirs, "packs-dir", "also load third-party packs from `dir` (repeatable)")
	return fs
}

// parseRepoArgs parses args as `<repo>` with the flags on either side of
// it; on a usage error it reports to stderr and returns false.
func parseRepoArgs(fs *flag.FlagSet, args []string, opts *baselineOptions, stderr io.Writer) bool {
	if err := fs.Parse(args); err != nil {
		return false
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "ai-setup: missing repo")
		fs.Usage()
		return false
	}
	opts.repo = fs.Arg(0)
	if err := fs.Parse(fs.Args()[1:]); err != nil {
		return false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "ai-setup: unexpected argument %q\n", fs.Arg(0))
		fs.Usage()
		return false
	}
	return true
}

// offlineReport is the saved report --report names or, without it, a fresh
// offline audit of the repo.
func offlineReport(opts baselineOptions, cfg config.Config) (report.Report, error) {
	if opts.report != "" {
		return readReport(opts.report)
	}
	all, err := packs.LoadAll(opts.packDirs)
	if err != nil {
		return report.Report{}, fmt.Errorf("loading packs: %w", err)
	}
	// The baseline has no timestamp, so the report time does not matter.
	return audit(auditOptions{repo: opts.repo, offline: true, only: checkFilter{}}, all, cfg, time.Time{}), nil
}

func readReport(path string) (report.Report, error) {
	doc, err := os.ReadFile(path)
	if err != nil {
		return report.Report{}, err
	}
	r, err := report.Parse(doc)
	if err != nil {
		return report.Report{}, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// baselinePath is the --baseline flag, else the config's repo-relative
// path, else the default inside the repo.
func baselinePath(repo, flagPath string, cfg config.Config) string {
	switch {
	case flagPath != "":
		return flagPath
	case cfg.Baseline != "":
		return filepath.Join(repo, filepath.FromSlash(cfg.Baseline))
	default:
		return filepath.Join(repo, filepath.FromSlash(defaultBaselinePath))
	}
}

func writeBaseline(path string, data []byte, stdout io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeOutput(path, data, stdout)
}
