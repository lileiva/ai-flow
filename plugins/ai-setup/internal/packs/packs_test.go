package packs_test

import (
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
)

func TestLoadEmbeddedReturnsPacks(t *testing.T) {
	got, err := packs.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded() error = %v, want nil", err)
	}
	if len(got) < 1 {
		t.Errorf("len = %d, want >= 1", len(got))
	}
}

func TestLoadEmbeddedValidatesManifests(t *testing.T) {
	got, err := packs.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded() error = %v, want nil", err)
	}
	gha := findPack(t, got, "github-actions")
	if gha.Version != "0.1.2" {
		t.Errorf("Version = %q, want %q", gha.Version, "0.1.2")
	}
	want := packs.Check{
		ID:    "github-actions/qa-deploy-gated-on-ci",
		Layer: model.LayerQADeploy,
		Run:   []string{"ai-setup", "builtin", "github-actions/qa-deploy-gated-on-ci"},
	}
	i := slices.IndexFunc(gha.Checks, func(c packs.Check) bool { return c.ID == want.ID })
	if i < 0 {
		t.Fatalf("Checks = %+v, want an entry for %s", gha.Checks, want.ID)
	}
	if c := gha.Checks[i]; c.Layer != want.Layer || !slices.Equal(c.Run, want.Run) {
		t.Errorf("check %s = %+v, want %+v", want.ID, c, want)
	}
}

func TestEmbeddedRecipesLoaded(t *testing.T) {
	got, err := packs.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded() error = %v, want nil", err)
	}

	want := []packs.Recipe{
		{
			ID:    "github-actions/gate-qa-deploy-on-ci",
			Scope: packs.ScopeInRepo,
			Fixes: []string{"github-actions/qa-deploy-gated-on-ci"},
			Modes: []string{"enforce"},
			Dir:   "github-actions/recipes/gate-qa-deploy-on-ci",
		},
		{
			ID:    "github-actions/prod-environment-reviewers",
			Scope: packs.ScopeOutOfRepo,
			Fixes: []string{"github-actions/prod-environment-reviewers", "github-actions/prod-deploy-uses-environment"},
			Modes: []string{"enforce"},
			Dir:   "github-actions/recipes/prod-environment-reviewers",
		},
		{
			ID:    "github-actions/secret-scanning",
			Scope: packs.ScopeInRepo,
			Fixes: []string{"github-actions/secret-scanning-in-ci"},
			Modes: []string{"advisory", "enforce"},
			Dir:   "github-actions/recipes/secret-scanning",
		},
	}
	if recipes := findPack(t, got, "github-actions").Recipes; !reflect.DeepEqual(recipes, want) {
		t.Errorf("github-actions Recipes = %+v, want %+v", recipes, want)
	}
}

func findPack(t *testing.T, all []packs.Pack, name string) packs.Pack {
	t.Helper()
	for _, p := range all {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("pack %q missing from %+v", name, all)
	return packs.Pack{}
}

const (
	validPack  = `{"schemaVersion":1,"name":"demo","version":"1.0.0","description":"d","detect":{"any":[{"exists":"x"}]},"checks":["c"],"recipes":[]}`
	validCheck = `{"schemaVersion":1,"id":"demo/c","title":"t","description":"d","layer":"ci","run":["sh","c.sh"]}`
)

func manifests(pack, check string) fstest.MapFS {
	fsys := fstest.MapFS{"demo/pack.json": {Data: []byte(pack)}}
	if check != "" {
		fsys["demo/checks/c/check.json"] = &fstest.MapFile{Data: []byte(check)}
	}
	return fsys
}

func assertLoadError(t *testing.T, fsys fstest.MapFS, wantInErr string) {
	t.Helper()
	got, err := packs.Load(fsys)
	if err == nil || !strings.Contains(err.Error(), wantInErr) {
		t.Errorf("Load() = %+v, %v; want error containing %q", got, err, wantInErr)
	}
}

func TestLoadRejectsInvalidPackManifest(t *testing.T) {
	noVersion := strings.Replace(validPack, `"version":"1.0.0",`, "", 1)
	assertLoadError(t, manifests(noVersion, validCheck), "demo/pack.json")
}

func TestLoadRejectsInvalidCheckManifest(t *testing.T) {
	unknownLayer := strings.Replace(validCheck, `"layer":"ci"`, `"layer":"foo"`, 1)
	assertLoadError(t, manifests(validPack, unknownLayer), "demo/checks/c/check.json")
}

func TestLoadRejectsMissingCheckManifest(t *testing.T) {
	assertLoadError(t, manifests(validPack, ""), "demo/checks/c/check.json")
	if _, err := packs.Load(manifests(validPack, "")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Load() error = %v, want fs.ErrNotExist", err)
	}
}

func TestLoadRejectsCheckIDNotMatchingDir(t *testing.T) {
	otherID := strings.Replace(validCheck, `"id":"demo/c"`, `"id":"demo/other"`, 1)
	assertLoadError(t, manifests(validPack, otherID), `"demo/other"`)
}

const (
	packWithRecipe = `{"schemaVersion":1,"name":"demo","version":"1.0.0","description":"d","detect":{"any":[{"exists":"x"}]},"checks":["c"],"recipes":["fix"]}`
	validRecipe    = `{"schemaVersion":1,"id":"demo/fix","title":"t","scope":"in-repo","fixes":["demo/c"],"modes":["enforce"],"expect":{"enforce":{"demo/c":"pass"}},"branch":"ai-setup/fix","instructions":"RECIPE.md"}`
)

// recipeManifests is a valid demo pack listing the recipe fix, whose
// recipe.json is recipe ("" leaves it out).
func recipeManifests(recipe string) fstest.MapFS {
	fsys := manifests(packWithRecipe, validCheck)
	if recipe != "" {
		fsys["demo/recipes/fix/recipe.json"] = &fstest.MapFile{Data: []byte(recipe)}
	}
	return fsys
}

func TestLoadRejectsInvalidRecipeManifest(t *testing.T) {
	noScope := strings.Replace(validRecipe, `"scope":"in-repo",`, "", 1)
	assertLoadError(t, recipeManifests(noScope), "demo/recipes/fix/recipe.json")
	assertLoadError(t, recipeManifests(noScope), "recipe-manifest.v1")
}

func TestLoadRejectsMissingRecipeManifest(t *testing.T) {
	assertLoadError(t, recipeManifests(""), "demo/recipes/fix/recipe.json")
	if _, err := packs.Load(recipeManifests("")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Load() error = %v, want fs.ErrNotExist", err)
	}
}

func TestLoadRejectsRecipeIDNotMatchingDir(t *testing.T) {
	otherID := strings.Replace(validRecipe, `"id":"demo/fix"`, `"id":"demo/other"`, 1)
	assertLoadError(t, recipeManifests(otherID), `demo/recipes/fix/recipe.json: id "demo/other", want "demo/fix"`)
}

func TestLoadReadsCheckTimeout(t *testing.T) {
	cases := []struct {
		name  string
		check string
		want  time.Duration
	}{
		{"absent leaves the runner default", validCheck, 0},
		{"timeoutSeconds", strings.Replace(validCheck, `"layer":"ci"`, `"layer":"ci","timeoutSeconds":90`, 1), 90 * time.Second},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := packs.Load(manifests(validPack, c.check))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if timeout := findPack(t, got, "demo").Checks[0].Timeout; timeout != c.want {
				t.Errorf("Timeout = %v, want %v", timeout, c.want)
			}
		})
	}
}

func TestLoadReadsCheckWeight(t *testing.T) {
	cases := []struct {
		name  string
		check string
		want  int
	}{
		{"absent defaults to 1", validCheck, 1},
		{"weight", strings.Replace(validCheck, `"layer":"ci"`, `"layer":"ci","weight":3`, 1), 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := packs.Load(manifests(validPack, c.check))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if weight := findPack(t, got, "demo").Checks[0].Weight; weight != c.want {
				t.Errorf("Weight = %d, want %d", weight, c.want)
			}
		})
	}
}

func TestLoadReadsCheckRequires(t *testing.T) {
	check := strings.Replace(validCheck, `"layer":"ci"`, `"layer":"ci","requires":["gh","network"]`, 1)

	got, err := packs.Load(manifests(validPack, check))

	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if requires := findPack(t, got, "demo").Checks[0].Requires; !slices.Equal(requires, []string{"gh", "network"}) {
		t.Errorf("Requires = %q, want %q", requires, []string{"gh", "network"})
	}
}
