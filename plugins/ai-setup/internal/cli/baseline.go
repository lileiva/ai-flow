package cli

import (
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/baseline"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/config"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
)

// defaultBaselinePath is where the baseline lives inside the audited repo.
const defaultBaselinePath = ".ai-setup/baseline.json"

func runBaseline(args []string, stdout, stderr io.Writer) int {
	repo := args[len(args)-1]
	all, _ := packs.LoadAll(nil)
	r := audit(auditOptions{repo: repo, offline: true, only: checkFilter{}}, all, config.Config{}, time.Time{})
	path := filepath.Join(repo, defaultBaselinePath)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = writeOutput(path, baseline.FromReport(r).Encode(), stdout)
	return 0
}
