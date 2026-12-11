package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/config"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/runner"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/scoring"
)

const auditUsage = "usage: ai-setup audit <repo> [--offline] [--json <file|->] [--check <id>]... [--packs-dir <dir>]... [--config <file>]"

type auditOptions struct {
	repo     string
	offline  bool
	jsonOut  string
	only     checkFilter
	packDirs stringList
	config   string
}

func runAudit(args []string, stdout, stderr io.Writer) int {
	opts, ok := parseAudit(args, stderr)
	if !ok {
		return exitUsage
	}
	cfg, err := config.Load(opts.repo, opts.config)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: config: %v\n", err)
		return exitUsage
	}
	all, err := packs.LoadAll(opts.packDirs)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: loading packs: %v\n", err)
		return exitUsage
	}
	r := audit(opts, all, cfg)
	if err := writeOutput(opts.jsonOut, jsonx.Marshal(r), stdout); err != nil {
		fmt.Fprintf(stderr, "ai-setup: writing report: %v\n", err)
		return exitUsage
	}
	return 0
}

// parseAudit reads `<repo> [flags]`; on a usage error it reports to stderr
// and returns false.
func parseAudit(args []string, stderr io.Writer) (auditOptions, bool) {
	opts := auditOptions{only: checkFilter{}}
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, auditUsage)
		fs.PrintDefaults()
	}
	fs.BoolVar(&opts.offline, "offline", false, "run only checks that need no network")
	fs.StringVar(&opts.jsonOut, "json", stdoutPath, "write the JSON report to `file` (- for stdout)")
	fs.Var(opts.only, "check", "run only the check with this `id` (repeatable)")
	fs.Var(&opts.packDirs, "packs-dir", "also load third-party packs from `dir` (repeatable)")
	fs.StringVar(&opts.config, "config", "", "read the config from `file` instead of <repo>/"+config.FileName)
	if len(args) == 0 {
		fs.Usage()
		return opts, false
	}
	opts.repo = args[0]
	if err := fs.Parse(args[1:]); err != nil {
		return opts, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "ai-setup: unexpected argument %q\n", fs.Arg(0))
		fs.Usage()
		return opts, false
	}
	return opts, true
}

func audit(opts auditOptions, all []packs.Pack, cfg config.Config) report.Report {
	// Abs fails only when the working directory has been removed, which
	// leaves nothing to audit.
	abs, _ := filepath.Abs(opts.repo)
	// Without a resolvable own path, checks that run "ai-setup" fail to
	// start and are reported as errors.
	self, _ := os.Executable()
	repoFS := repofs.Open(abs)
	r := report.New()
	var scored []scoring.Scored
	for _, p := range all {
		if !p.Detected(repoFS) {
			continue
		}
		for _, c := range p.Checks {
			if !opts.only.allows(c.ID) {
				continue
			}
			if justification, disabled := cfg.Justification(c.ID); disabled {
				r.Checks = append(r.Checks, report.DisabledCheck(c.ID, justification))
				scored = append(scored, scoring.Scored{ID: c.ID, Layer: c.Layer, Weight: c.Weight, Disabled: true})
				continue
			}
			res := runner.RunOne(context.Background(), runner.Spec{
				CheckID:  c.ID,
				Argv:     c.Run,
				Repo:     abs,
				Self:     self,
				Offline:  opts.offline,
				Timeout:  c.Timeout,
				Requires: c.Requires,
				Options:  cfg.OptionsFor(c.ID),
			})
			r.Checks = append(r.Checks, report.NewCheck(c.ID, res))
			scored = append(scored, scoring.Scored{ID: c.ID, Layer: c.Layer, Weight: c.Weight, Status: res.Status, Score: res.Score})
		}
	}
	r.Score.Offline = report.NewTotal(scoring.Compute(scored, cfg.Weights))
	r.Warnings = append(r.Warnings, cfg.Warnings(loadedIDs(all))...)
	return r
}

// loadedIDs returns the names of every loaded pack and the ids of their
// checks, detected or not.
func loadedIDs(all []packs.Pack) (packNames, checkIDs []string) {
	for _, p := range all {
		packNames = append(packNames, p.Name)
		for _, c := range p.Checks {
			checkIDs = append(checkIDs, c.ID)
		}
	}
	return packNames, checkIDs
}

// stdoutPath as an output path means standard output.
const stdoutPath = "-"

func writeOutput(path string, data []byte, stdout io.Writer) error {
	if path == stdoutPath {
		// A failed write to stdout has nowhere better to be reported.
		_, _ = stdout.Write(data)
		return nil
	}
	tmp := filepath.Join(filepath.Dir(path), fmt.Sprintf(".%s.%d.tmp", filepath.Base(path), os.Getpid()))
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// checkFilter is the set of --check ids; empty means every check runs.
type checkFilter map[string]bool

func (f checkFilter) String() string { return "" }

func (f checkFilter) Set(id string) error {
	f[id] = true
	return nil
}

func (f checkFilter) allows(id string) bool {
	return len(f) == 0 || f[id]
}

// stringList collects the values of a repeatable flag in order.
type stringList []string

func (l *stringList) String() string { return "" }

func (l *stringList) Set(v string) error {
	*l = append(*l, v)
	return nil
}
