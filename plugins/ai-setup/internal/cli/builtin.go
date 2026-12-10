package cli

import (
	"encoding/json"
	"io"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

func runBuiltin(args []string, stdout io.Writer) int {
	check, _ := builtin.Lookup(args[0])
	out, _ := json.Marshal(check(repofs.Open("."), nil))
	stdout.Write(out)
	return 0
}
