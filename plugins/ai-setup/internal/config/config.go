// Package config reads and validates .ai-setup.json, the audited repo's
// weights, threshold, disables and options.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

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
	// Baseline is the repo-relative baseline path the config names, or
	// empty for the default.
	Baseline string
	// disabled maps each disabled check id to its justification.
	disabled map[string]string
	// options maps a pack name or a check id to that key's options.
	options map[string]map[string]json.RawMessage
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
	Baseline  string   `json:"baseline"`
	Disable   []struct {
		Check         string `json:"check"`
		Justification string `json:"justification"`
	} `json:"disable"`
	Options map[string]map[string]json.RawMessage `json:"options"`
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
		Baseline:  f.Baseline,
		disabled:  map[string]string{},
		options:   f.Options,
	}
	for _, d := range f.Disable {
		cfg.disabled[d.Check] = d.Justification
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

// Justification returns why the config disables check id, and whether it does.
func (c Config) Justification(id string) (string, bool) {
	j, ok := c.disabled[id]
	return j, ok
}

// OptionsFor returns the options handed to check id: its pack's options
// with the check's own options replacing keys of the same name, or nil when
// neither has any.
func (c Config) OptionsFor(id string) json.RawMessage {
	pack, _, _ := strings.Cut(id, "/")
	merged := map[string]json.RawMessage{}
	for _, key := range []string{pack, id} {
		maps.Copy(merged, c.options[key])
	}
	if len(merged) == 0 {
		return nil
	}
	// The values are JSON that has passed the schema, so encoding cannot fail.
	out, _ := json.Marshal(merged)
	return out
}

// Warnings names the ids in the config that match none of the loaded packs
// or checks, sorted. An unknown id is ignored rather than rejected, so a
// config can name a check of a pack this repo does not load.
func (c Config) Warnings(packNames, checkIDs []string) []string {
	known := map[string]bool{}
	for _, id := range slices.Concat(packNames, checkIDs) {
		known[id] = true
	}
	var warnings []string
	warn := func(field, id string) {
		if known[id] {
			return
		}
		kind := "check"
		if !strings.Contains(id, "/") {
			kind = "pack"
		}
		warnings = append(warnings, fmt.Sprintf("config: %s: unknown %s %q", field, kind, id))
	}
	for id := range c.disabled {
		warn("disable", id)
	}
	for id := range c.Weights.Checks {
		warn("weights.checks", id)
	}
	for id := range c.options {
		warn("options", id)
	}
	slices.Sort(warnings)
	return warnings
}
