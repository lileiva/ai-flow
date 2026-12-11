package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/config"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/runner"
)

const auditUsage = "usage: ai-setup audit <repo> [--offline] [--json <file|->] [--md <file|->] [--check <id>]... [--packs-dir <dir>]... [--config <file>]"

type auditOptions struct {
	repo     string
	offline  bool
	jsonOut  string
	mdOut    string
	only     checkFilter
	packDirs stringList
	config   string
}

func runAudit(args []string, stdout, stderr io.Writer, env []string) int {
	opts, ok := parseAudit(args, stderr)
	if !ok {
		return exitUsage
	}
	if err := checkRepoDir(opts.repo); err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	at, err := generatedAt(env)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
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
	r := audit(opts, all, cfg, at)
	outputs := []struct {
		path string
		data []byte
	}{
		{opts.jsonOut, jsonx.Marshal(r)},
		{opts.mdOut, report.Markdown(r)},
	}
	for _, out := range outputs {
		if out.path == "" {
			continue
		}
		if err := writeOutput(out.path, out.data, stdout); err != nil {
			fmt.Fprintf(stderr, "ai-setup: writing report: %v\n", err)
			return exitUsage
		}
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
	fs.StringVar(&opts.jsonOut, "json", "", "write the JSON report to `file` (- for stdout; the default without --md)")
	fs.StringVar(&opts.mdOut, "md", "", "also write the Markdown report to `file` (- for stdout)")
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
	if opts.jsonOut == "" && opts.mdOut == "" {
		opts.jsonOut = stdoutPath
	}
	return opts, true
}

func audit(opts auditOptions, all []packs.Pack, cfg config.Config, at time.Time) report.Report {
	// Abs fails only when the working directory has been removed, which
	// leaves nothing to audit.
	abs, _ := filepath.Abs(opts.repo)
	// Without a resolvable own path, checks that run "ai-setup" fail to
	// start and are reported as errors.
	self, _ := os.Executable()
	repoFS := repofs.Open(abs)
	r := report.New(auditMode(opts.offline), at)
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

// sourceDateEpochEnv fixes the report time for reproducible runs, as in
// https://reproducible-builds.org/specs/source-date-epoch/.
const sourceDateEpochEnv = "SOURCE_DATE_EPOCH"

// latestEpoch is 9999-12-31T23:59:59Z, the last time report.v1's
// four-digit year can hold.
const latestEpoch = 253402300799

// generatedAt is the time SOURCE_DATE_EPOCH names, or now when it is unset
// or empty.
func generatedAt(env []string) (time.Time, error) {
	value := getenv(env, sourceDateEpochEnv)
	if value == "" {
		return time.Now(), nil
	}
	seconds, err := strconv.ParseInt(value, 10, 64)
	if err != nil || seconds < 0 || seconds > latestEpoch {
		return time.Time{}, fmt.Errorf("%s %q: want whole seconds since 1970-01-01T00:00:00Z, from 0 to %d", sourceDateEpochEnv, value, latestEpoch)
	}
	return time.Unix(seconds, 0), nil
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
