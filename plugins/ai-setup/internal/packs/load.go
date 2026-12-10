// Package packs loads pack and check manifests and decides which packs apply
// to a repository.
package packs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	official "github.com/lileiva/ai-flow/plugins/ai-setup/packs"
)

// Pack is a validated pack manifest with its checks.
type Pack struct {
	Name    string
	Version string
	Source  string
	Detect  Detect
	Checks  []Check
}

// Where a pack was loaded from.
const (
	SourceEmbedded = "embedded"
	SourcePacksDir = "packs-dir"
)

// Check is a validated check manifest.
type Check struct {
	ID    string
	Layer model.Layer
	Run   []string
	// Dir is the slash-separated check directory inside the packs root.
	Dir string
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
	return loadFrom(official.Official, SourceEmbedded)
}

// LoadDir loads the third-party packs under dir.
// Run arguments naming a file in the check directory are made absolute,
// because checks run with the audited repository as working directory.
func LoadDir(dir string) ([]Pack, error) {
	// Abs fails only when the working directory has been removed, which
	// leaves no packs dir to read.
	abs, _ := filepath.Abs(dir)
	all, err := loadFrom(os.DirFS(abs), SourcePacksDir)
	for _, p := range all {
		for _, c := range p.Checks {
			resolveRun(c.Run, filepath.Join(abs, filepath.FromSlash(c.Dir)))
		}
	}
	return all, err
}

func resolveRun(run []string, checkDir string) {
	for i, arg := range run {
		candidate := filepath.Join(checkDir, arg)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			run[i] = candidate
		}
	}
}

func loadFrom(fsys fs.FS, source string) ([]Pack, error) {
	all, err := Load(fsys)
	for i := range all {
		all[i].Source = source
	}
	return all, err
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
			checkDir := path.Join(dir, "checks", name)
			cm := path.Join(checkDir, "check.json")
			var cd checkDoc
			if err := decode(fsys, cm, contracts.CheckManifestV1, &cd); err != nil {
				return nil, err
			}
			if want := doc.Name + "/" + name; cd.ID != want {
				return nil, fmt.Errorf("%s: id %q, want %q", cm, cd.ID, want)
			}
			p.Checks = append(p.Checks, Check{ID: cd.ID, Layer: model.Layer(cd.Layer), Run: cd.Run, Dir: checkDir})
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
