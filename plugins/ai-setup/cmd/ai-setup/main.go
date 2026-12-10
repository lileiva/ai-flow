package main

import (
	"os"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Environ()))
}
