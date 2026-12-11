// Package packs loads pack and check manifests and decides which packs apply
// to a repository.
package packs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/contracts"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/runner"
	official "github.com/lileiva/ai-flow/plugins/ai-setup/packs"
)

// Pack is a validated pack manifest with its checks.
type Pack struct {
	Name    string
	Version string
	Source  string
	// Manifest names the pack.json, under its packs dir for third-party packs.
	Manifest string
	Detect   Detect
	Checks   []Check
	Recipes  []Recipe
}

// Recipe is a validated recipe manifest.
type Recipe struct {
	ID    string
	Scope Scope
	Fixes []string
	Modes []string
	// Dir is the slash-separated recipe directory inside the packs root,
	// which holds its RECIPE.md and templates.
	Dir string
}

// Scope says where a recipe makes its changes.
type Scope string

// Recipe scopes.
const (
	ScopeInRepo    Scope = "in-repo"
	ScopeOutOfRepo Scope = "out-of-repo"
)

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
	// Timeout is the manifest's timeoutSeconds; zero leaves the runner's
	// default.
	Timeout  time.Duration
	Requires []string
	Weight   int
}

type packDoc struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Detect  Detect   `json:"detect"`
	Checks  []string `json:"checks"`
	Recipes []string `json:"recipes"`
}

type checkDoc struct {
	ID             string   `json:"id"`
	Layer          string   `json:"layer"`
	Run            []string `json:"run"`
	TimeoutSeconds int      `json:"timeoutSeconds"`
	Requires       []string `json:"requires"`
	Weight         int      `json:"weight"`
}

type recipeDoc struct {
	ID    string   `json:"id"`
	Scope Scope    `json:"scope"`
	Fixes []string `json:"fixes"`
	Modes []string `json:"modes"`
}

// defaultWeight is the weight of a check whose manifest sets none.
const defaultWeight = 1

// LoadEmbedded returns the official packs compiled into the binary.
func LoadEmbedded() ([]Pack, error) {
	return load(official.Official, "", SourceEmbedded)
}

// LoadAll returns the embedded packs followed by the packs of each dir, and
// rejects a pack whose name is already taken.
func LoadAll(dirs []string) ([]Pack, error) {
	// The embedded manifests are fixed at build time and validated by the
	// packs tests, so loading them cannot fail at run time.
	all, _ := LoadEmbedded()
	byName := map[string]Pack{}
	for _, p := range all {
		byName[p.Name] = p
	}
	for _, dir := range dirs {
		extra, err := LoadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, p := range extra {
			if prev, taken := byName[p.Name]; taken {
				return nil, fmt.Errorf("%s: pack %q is already defined by %s (%s)", p.Manifest, p.Name, prev.Manifest, prev.Source)
			}
			byName[p.Name] = p
		}
		all = append(all, extra...)
	}
	return all, nil
}

// LoadDir loads the third-party packs under dir. Errors name manifests by
// their path under dir. Run arguments naming a file in the check directory
// are made absolute, because checks run with the audited repository as
// working directory; a leading "ai-setup" always stays the ai-setup binary,
// so a pack cannot shadow it with a file of that name.
func LoadDir(dir string) ([]Pack, error) {
	// Abs fails only when the working directory has been removed, which
	// leaves no packs dir to read.
	abs, _ := filepath.Abs(dir)
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s: not a directory", abs)
	}
	all, err := load(os.DirFS(abs), abs, SourcePacksDir)
	for _, p := range all {
		for _, c := range p.Checks {
			resolveRun(c.Run, filepath.Join(abs, filepath.FromSlash(c.Dir)))
		}
	}
	return all, err
}

func resolveRun(run []string, checkDir string) {
	for i, arg := range run {
		if i == 0 && arg == runner.SelfArg0 {
			continue
		}
		candidate := filepath.Join(checkDir, arg)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			run[i] = candidate
		}
	}
}

// Load reads every <pack>/pack.json in fsys and the check.json of each check
// and the recipe.json of each recipe it lists, in lexicographic pack order.
func Load(fsys fs.FS) ([]Pack, error) {
	return load(fsys, "", "")
}

// load is Load with manifests named as paths under root in errors and in
// Pack.Manifest, and every pack marked with source.
func load(fsys fs.FS, root, source string) ([]Pack, error) {
	// fs.Glob fails only on a malformed pattern, and this one is constant.
	manifests, _ := fs.Glob(fsys, "*/pack.json")
	packs := make([]Pack, 0, len(manifests))
	for _, m := range manifests {
		dir := path.Dir(m)
		var doc packDoc
		if err := decode(fsys, m, root, contracts.PackManifestV1, &doc); err != nil {
			return nil, err
		}
		p := Pack{Name: doc.Name, Version: doc.Version, Source: source, Manifest: display(root, m), Detect: doc.Detect}
		for _, name := range doc.Checks {
			checkDir := path.Join(dir, "checks", name)
			cm := path.Join(checkDir, "check.json")
			cd := checkDoc{Weight: defaultWeight}
			if err := decode(fsys, cm, root, contracts.CheckManifestV1, &cd); err != nil {
				return nil, err
			}
			if want := doc.Name + "/" + name; cd.ID != want {
				return nil, fmt.Errorf("%s: id %q, want %q", display(root, cm), cd.ID, want)
			}
			p.Checks = append(p.Checks, Check{
				ID:       cd.ID,
				Layer:    model.Layer(cd.Layer),
				Run:      cd.Run,
				Dir:      checkDir,
				Timeout:  time.Duration(cd.TimeoutSeconds) * time.Second,
				Requires: cd.Requires,
				Weight:   cd.Weight,
			})
		}
		for _, name := range doc.Recipes {
			recipe, err := loadRecipe(fsys, root, path.Join(dir, "recipes", name), doc.Name+"/"+name)
			if err != nil {
				return nil, err
			}
			p.Recipes = append(p.Recipes, recipe)
		}
		packs = append(packs, p)
	}
	return packs, nil
}

// loadRecipe reads the recipe.json in recipeDir, whose id must be id.
func loadRecipe(fsys fs.FS, root, recipeDir, id string) (Recipe, error) {
	manifest := path.Join(recipeDir, "recipe.json")
	var rd recipeDoc
	if err := decode(fsys, manifest, root, contracts.RecipeManifestV1, &rd); err != nil {
		return Recipe{}, err
	}
	if rd.ID != id {
		return Recipe{}, fmt.Errorf("%s: id %q, want %q", display(root, manifest), rd.ID, id)
	}
	return Recipe{ID: rd.ID, Scope: rd.Scope, Fixes: rd.Fixes, Modes: rd.Modes, Dir: recipeDir}, nil
}

// display names the manifest at slash path name inside root.
func display(root, name string) string {
	return filepath.Join(root, filepath.FromSlash(name))
}

// decode reads a manifest and validates it against its schema before
// unmarshalling it, so the unmarshal cannot fail on a document the schema
// accepted.
func decode(fsys fs.FS, name, root, schema string, v any) error {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			pathErr.Path = display(root, name)
		}
		return err
	}
	if err := contracts.Validate(schema, b); err != nil {
		return fmt.Errorf("%s: %w", display(root, name), err)
	}
	return json.Unmarshal(b, v)
}
