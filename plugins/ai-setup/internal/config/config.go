// Package config reads and validates .ai-setup.json, the audited repo's
// weights, threshold, disables and options.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/scoring"
)

// FileName is the config file read from the audited repo's root.
const FileName = ".ai-setup.json"

// Config is a validated .ai-setup.json. The zero value is the default:
// every layer and check at its default weight and no threshold.
type Config struct {
	Weights   scoring.Weights
	Threshold *float64
}

// Load reads the config at path or, when path is empty, the repo's
// .ai-setup.json, which may be absent.
func Load(repo, path string) (Config, error) {
	optional := path == ""
	if optional {
		path = filepath.Join(repo, FileName)
	}
	src, err := os.ReadFile(path)
	if optional && errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	return Parse(path, src)
}

// configFile mirrors config.v1. Weights decode as numbers because the
// schema accepts integral values such as 3.0, which encoding/json refuses
// to put in an int.
type configFile struct {
	Weights struct {
		Layers map[model.Layer]float64 `json:"layers"`
		Checks map[string]float64      `json:"checks"`
	} `json:"weights"`
	Threshold *float64 `json:"threshold"`
}

// Parse validates src, named name in errors, against config.v1 and the
// rules the schema cannot express.
func Parse(name string, src []byte) (Config, error) {
	if err := contracts.Validate(contracts.ConfigV1, src); err != nil {
		return Config{}, fmt.Errorf("%s: %w", name, err)
	}
	var f configFile
	// The schema has already guaranteed every field's type.
	_ = json.Unmarshal(src, &f)
	cfg := Config{
		Weights: scoring.Weights{
			Layers: integers(f.Weights.Layers),
			Checks: integers(f.Weights.Checks),
		},
		Threshold: f.Threshold,
	}
	if !anyLayerWeighs(cfg.Weights) {
		return Config{}, fmt.Errorf("%s: at '/weights/layers': every layer weighs 0, so no layer can count in the total", name)
	}
	return cfg, nil
}

func integers[K comparable](m map[K]float64) map[K]int {
	if m == nil {
		return nil
	}
	out := make(map[K]int, len(m))
	for k, v := range m {
		out[k] = int(v)
	}
	return out
}

func anyLayerWeighs(w scoring.Weights) bool {
	for _, l := range scoring.Compute(nil, w).Layers {
		if l.Weight > 0 {
			return true
		}
	}
	return false
}
