package cli

import (
	"context"
	"flag"
	"io"
	"os"
	"path/filepath"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/jsonx"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/report"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/runner"
)

func runAudit(args []string, stdout, stderr io.Writer) int {
	repo := args[0]
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	offline := fs.Bool("offline", false, "run only checks that need no network")
	jsonOut := fs.String("json", "-", "write the JSON report to `file` (- for stdout)")
	_ = fs.Parse(args[1:])

	abs, _ := filepath.Abs(repo)
	self, _ := os.Executable()
	all, _ := packs.LoadEmbedded()
	r := report.New()
	for _, p := range all {
		for _, c := range p.Checks {
			res := runner.RunOne(context.Background(), runner.Spec{
				CheckID: c.ID,
				Argv:    c.Run,
				Repo:    abs,
				Self:    self,
				Offline: *offline,
			})
			r.Checks = append(r.Checks, report.NewCheck(c.ID, res))
		}
	}
	_ = os.WriteFile(*jsonOut, jsonx.Marshal(r), 0o644)
	return 0
}
