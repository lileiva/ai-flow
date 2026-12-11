package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/baseline"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/config"
)

const ratchetUsage = "usage: ai-setup ratchet <repo> [--report <file>] [--baseline <file>] [--config <file>] [--packs-dir <dir>]..."

const exitRegression = 1

// runRatchet compares the offline scores of an audit, or of the saved report
// --report names, with the repo's baseline and exits 1 when any went down or
// the offline total misses the config's threshold.
// It never writes the baseline.
func runRatchet(args []string, stdout, stderr io.Writer) int {
	var opts baselineOptions
	if !parseRepoArgs(repoFlagSet("ratchet", ratchetUsage, &opts, stderr), args, &opts, stderr) {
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
	base, err := readBaseline(baselinePath(opts.repo, opts.baseline, cfg), opts.repo)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	r, err := offlineReport(opts, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	comparison := baseline.Compare(base, baseline.FromReport(r))
	comparison.Threshold = cfg.Threshold
	// A failed stdout write has nowhere better to be reported.
	_, _ = stdout.Write(comparison.Markdown())
	if comparison.Fails() {
		return exitRegression
	}
	return 0
}

// readBaseline reads the baseline at path; a missing one tells how to
// create it for repo.
func readBaseline(path, repo string) (baseline.Baseline, error) {
	doc, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return baseline.Baseline{}, fmt.Errorf("no baseline at %s; create it with `ai-setup baseline --update %s`", path, repo)
	}
	if err != nil {
		return baseline.Baseline{}, err
	}
	b, err := baseline.Parse(doc)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("%s: %w", path, err)
	}
	return b, nil
}
