// Package config reads and validates .ai-setup.json, the audited repo's
// weights, threshold, disables and options.
package config

import (
	"fmt"
	"os"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
)

// Config is a validated .ai-setup.json.
type Config struct{}

// Load reads the config at path.
func Load(repo, path string) (Config, error) {
	if path == "" {
		return Config{}, nil
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	if err := contracts.Validate(contracts.ConfigV1, src); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return Config{}, nil
}
