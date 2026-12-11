package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/config"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/runner"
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
	r := report.New(auditMode(opts.offline), time.Now())
	var entries []report.Entry
	var specs []runner.Spec
	for _, p := range all {
		detected := p.Detected(repoFS)
		r.Packs = append(r.Packs, report.Pack{Name: p.Name, Version: p.Version, Detected: detected, Source: p.Source})
		if !detected {
			continue
		}
		for _, c := range p.Checks {
			if !opts.only.allows(c.ID) {
				continue
			}
			e := report.Entry{
				ID:      c.ID,
				Pack:    p.Name,
				Layer:   c.Layer,
				Weight:  cfg.Weights.Check(c.ID, c.Weight),
				Offline: runner.IsOffline(c.Requires),
			}
			if justification, disabled := cfg.Justification(c.ID); disabled {
				r.Checks = append(r.Checks, report.DisabledCheck(e, justification))
				continue
			}
			entries = append(entries, e)
			specs = append(specs, runner.Spec{
				CheckID:  c.ID,
				Argv:     c.Run,
				Repo:     abs,
				Self:     self,
				Offline:  opts.offline,
				Timeout:  c.Timeout,
				Requires: c.Requires,
				Options:  cfg.OptionsFor(c.ID),
			})
		}
	}
	for i, res := range runner.RunAll(context.Background(), specs, workers()) {
		r.Checks = append(r.Checks, report.NewCheck(entries[i], res))
	}
	r.Warnings = append(r.Warnings, cfg.Warnings(loadedIDs(all))...)
	r.Finish(cfg.Weights.Layers)
	return r
}

func auditMode(offline bool) report.Mode {
	if offline {
		return report.ModeOffline
	}
	return report.ModeExtended
}

// maxWorkers bounds how many checks run at once.
const maxWorkers = 8

func workers() int {
	return min(runtime.NumCPU(), maxWorkers)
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
