// Package packs loads pack and check manifests and decides which packs apply
// to a repository.
package packs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	official "github.com/lileiva/ai-flow/plugins/ai-setup/packs"
)

// Pack is a validated pack manifest with its checks.
type Pack struct {
	Name    string
	Version string
	Detect  Detect
	Checks  []Check
}

// Check is a validated check manifest.
type Check struct {
	ID    string
	Layer model.Layer
	Run   []string
}

type packDoc struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Detect  Detect   `json:"detect"`
	Checks  []string `json:"checks"`
}

type checkDoc struct {
	ID    string   `json:"id"`
	Layer string   `json:"layer"`
	Run   []string `json:"run"`
}

// LoadEmbedded returns the official packs compiled into the binary.
func LoadEmbedded() ([]Pack, error) {
	return Load(official.Official)
}

// Load reads every <pack>/pack.json in fsys and the check.json of each check
// it lists, in lexicographic pack order.
func Load(fsys fs.FS) ([]Pack, error) {
	// fs.Glob fails only on a malformed pattern, and this one is constant.
	manifests, _ := fs.Glob(fsys, "*/pack.json")
	packs := make([]Pack, 0, len(manifests))
	for _, m := range manifests {
		dir := path.Dir(m)
		var doc packDoc
		if err := decode(fsys, m, contracts.PackManifestV1, &doc); err != nil {
			return nil, err
		}
		p := Pack{Name: doc.Name, Version: doc.Version, Detect: doc.Detect}
		for _, name := range doc.Checks {
			cm := path.Join(dir, "checks", name, "check.json")
			var cd checkDoc
			if err := decode(fsys, cm, contracts.CheckManifestV1, &cd); err != nil {
				return nil, err
			}
			if want := doc.Name + "/" + name; cd.ID != want {
				return nil, fmt.Errorf("%s: id %q, want %q", cm, cd.ID, want)
			}
			p.Checks = append(p.Checks, Check{ID: cd.ID, Layer: model.Layer(cd.Layer), Run: cd.Run})
		}
		packs = append(packs, p)
	}
	return packs, nil
}

// decode reads a manifest and validates it against its schema before
// unmarshalling it, so the unmarshal cannot fail on a document the schema
// accepted.
func decode(fsys fs.FS, name, schema string, v any) error {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	if err := contracts.Validate(schema, b); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return json.Unmarshal(b, v)
}
