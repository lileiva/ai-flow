package cli

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/config"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/runner"
)

const listUsage = "usage: ai-setup list <repo> [--json] [--packs-dir <dir>]..."

type listOptions struct {
	repo     string
	json     bool
	packDirs stringList
}

// listing is what `list` prints: the packs detected in a repo and their
// checks.
type listing struct {
	Packs []listedPack `json:"packs"`
}

type listedPack struct {
	Name    string        `json:"name"`
	Version string        `json:"version"`
	Source  string        `json:"source"`
	Checks  []listedCheck `json:"checks"`
}

type listedCheck struct {
	ID       string      `json:"id"`
	Layer    model.Layer `json:"layer"`
	Requires []string    `json:"requires"`
	// Offline is false for an extended check, one that needs gh or the
	// network.
	Offline       bool   `json:"offline"`
	Enabled       bool   `json:"enabled"`
	Justification string `json:"justification,omitempty"`
}

func runList(args []string, stdout, stderr io.Writer) int {
	opts, ok := parseList(args, stderr)
	if !ok {
		return exitUsage
	}
	if err := checkRepoDir(opts.repo); err != nil {
		fmt.Fprintf(stderr, "ai-setup: %v\n", err)
		return exitUsage
	}
	cfg, err := config.Load(opts.repo, "")
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: config: %v\n", err)
		return exitUsage
	}
	all, err := packs.LoadAll(opts.packDirs)
	if err != nil {
		fmt.Fprintf(stderr, "ai-setup: loading packs: %v\n", err)
		return exitUsage
	}
	l := list(opts.repo, all, cfg)
	out := l.text()
	if opts.json {
		out = jsonx.Marshal(l)
	}
	// A failed write to stdout has nowhere better to be reported.
	_, _ = stdout.Write(out)
	return 0
}

// parseList reads `<repo> [flags]`; on a usage error it reports to stderr and
// returns false.
func parseList(args []string, stderr io.Writer) (listOptions, bool) {
	var opts listOptions
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, listUsage)
		fs.PrintDefaults()
	}
	fs.BoolVar(&opts.json, "json", false, "print the listing as JSON")
	fs.Var(&opts.packDirs, "packs-dir", "also load third-party packs from `dir` (repeatable)")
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

func checkRepoDir(repo string) error {
	info, err := os.Stat(repo)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s: not a directory", repo)
	}
	return nil
}

func list(repo string, all []packs.Pack, cfg config.Config) listing {
	repoFS := repofs.Open(repo)
	l := listing{Packs: []listedPack{}}
	for _, p := range all {
		if !p.Detected(repoFS) {
			continue
		}
		lp := listedPack{Name: p.Name, Version: p.Version, Source: p.Source, Checks: []listedCheck{}}
		for _, c := range p.Checks {
			justification, disabled := cfg.Justification(c.ID)
			lp.Checks = append(lp.Checks, listedCheck{
				ID:            c.ID,
				Layer:         c.Layer,
				Requires:      append([]string{}, c.Requires...),
				Offline:       runner.IsOffline(c.Requires),
				Enabled:       !disabled,
				Justification: justification,
			})
		}
		slices.SortFunc(lp.Checks, func(a, b listedCheck) int { return strings.Compare(a.ID, b.ID) })
		l.Packs = append(l.Packs, lp)
	}
	slices.SortFunc(l.Packs, func(a, b listedPack) int { return strings.Compare(a.Name, b.Name) })
	return l
}

// text renders one header line per pack and one aligned line per check.
func (l listing) text() []byte {
	var b bytes.Buffer
	w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, p := range l.Packs {
		fmt.Fprintf(w, "%s %s (%s)\n", p.Name, p.Version, p.Source)
		for _, c := range p.Checks {
			fmt.Fprintf(w, "  %s\t%s\t%s\t%s\n", c.ID, c.Layer, c.mode(), c.state())
		}
	}
	// Flushing into a bytes.Buffer cannot fail.
	_ = w.Flush()
	return b.Bytes()
}

func (c listedCheck) mode() string {
	mode := "offline"
	if !c.Offline {
		mode = "extended"
	}
	if len(c.Requires) == 0 {
		return mode
	}
	return fmt.Sprintf("%s (requires %s)", mode, strings.Join(c.Requires, ", "))
}

func (c listedCheck) state() string {
	if c.Enabled {
		return "enabled"
	}
	return "disabled: " + c.Justification
}
