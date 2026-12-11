package packs_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
)

func embeddedPack(t *testing.T, name string) packs.Pack {
	t.Helper()
	all, err := packs.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded() error = %v", err)
	}
	return findPack(t, all, name)
}

func repoWith(t *testing.T, files ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDetectGithubActions(t *testing.T) {
	gha := embeddedPack(t, "github-actions")
	for _, tc := range []struct {
		name  string
		files []string
		want  bool
	}{
		{"yml workflow", []string{".github/workflows/x.yml"}, true},
		{"yaml workflow", []string{".github/workflows/x.yaml"}, true},
		{"no workflows dir", []string{"README.md"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := os.DirFS(repoWith(t, tc.files...))
			if got := gha.Detected(repo); got != tc.want {
				t.Errorf("detected = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDetectCoreInEveryRepo(t *testing.T) {
	core := embeddedPack(t, "core")
	for _, files := range [][]string{nil, {"README.md"}, {".github/workflows/ci.yml", "package.json"}} {
		if !core.Detected(os.DirFS(repoWith(t, files...))) {
			t.Errorf("core not detected in a repo with %v, want detected in every repo", files)
		}
	}
	if i := slices.IndexFunc(core.Checks, func(c packs.Check) bool { return c.ID == "core/agent-instructions-present" }); i < 0 {
		t.Errorf("core checks = %+v, want core/agent-instructions-present", core.Checks)
	} else if core.Checks[i].Layer != model.LayerAgentContext {
		t.Errorf("layer = %q, want %q", core.Checks[i].Layer, model.LayerAgentContext)
	}
}

func packDetecting(t *testing.T, detect string) packs.Pack {
	t.Helper()
	var d packs.Detect
	if err := json.Unmarshal([]byte(detect), &d); err != nil {
		t.Fatalf("detect %s: %v", detect, err)
	}
	return packs.Pack{Name: "demo", Detect: d}
}

func assertDetected(t *testing.T, detect string, repo fstest.MapFS, want bool) {
	t.Helper()
	if got := packDetecting(t, detect).Detected(repo); got != want {
		t.Errorf("detect %s on %v = %v, want %v", detect, slices.Sorted(maps.Keys(repo)), got, want)
	}
}

func files(names ...string) fstest.MapFS {
	repo := fstest.MapFS{}
	for _, n := range names {
		repo[n] = &fstest.MapFile{Data: []byte("x")}
	}
	return repo
}

func TestDetectAlways(t *testing.T) {
	assertDetected(t, `{"always":true}`, files(), true)
}

func TestDetectAllRequiresEvery(t *testing.T) {
	const detect = `{"all":[{"exists":"a.json"},{"exists":"b.json"}]}`
	assertDetected(t, detect, files("a.json", "b.json"), true)
	assertDetected(t, detect, files("a.json"), false)
	assertDetected(t, detect, files("b.json"), false)
}

func TestDetectAnyRequiresOne(t *testing.T) {
	const detect = `{"any":[{"exists":"a.json"},{"exists":"b.json"}]}`
	assertDetected(t, detect, files("b.json"), true)
	assertDetected(t, detect, files("a.json", "b.json"), true)
	assertDetected(t, detect, files("c.json"), false)
}

const typescriptNodeDetect = `{
	"all": [{"exists": "package.json"}],
	"any": [
		{"exists": "tsconfig.json"},
		{"exists": "tsconfig.base.json"},
		{"jsonHas": {"file": "package.json", "anyOf": ["dependencies.typescript", "devDependencies.typescript"]}}
	]
}`

func withFile(repo fstest.MapFS, name, content string) fstest.MapFS {
	repo[name] = &fstest.MapFile{Data: []byte(content)}
	return repo
}

func TestDetectAllAndAnyCombined(t *testing.T) {
	for _, tc := range []struct {
		name string
		repo fstest.MapFS
		want bool
	}{
		{"package.json and tsconfig.json", files("package.json", "tsconfig.json"), true},
		{"package.json and tsconfig.base.json", files("package.json", "tsconfig.base.json"), true},
		{"package.json with typescript dependency", withFile(files(), "package.json", `{"dependencies":{"typescript":"^5"}}`), true},
		{"tsconfig.json without package.json", files("tsconfig.json"), false},
		{"package.json without any typescript marker", withFile(files(), "package.json", `{"dependencies":{"react":"^19"}}`), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertDetected(t, typescriptNodeDetect, tc.repo, tc.want)
		})
	}
}

func TestDetectTypescriptNode(t *testing.T) {
	ts := embeddedPack(t, "typescript-node")
	for _, tc := range []struct {
		name string
		repo fstest.MapFS
		want bool
	}{
		{"package.json and tsconfig.json", files("package.json", "tsconfig.json"), true},
		{"package.json with typescript dev dependency", withFile(files(), "package.json", `{"devDependencies":{"typescript":"^5"}}`), true},
		{"package.json alone", files("package.json"), false},
		{"tsconfig.json alone", files("tsconfig.json"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ts.Detected(tc.repo); got != tc.want {
				t.Errorf("detected = %v, want %v", got, tc.want)
			}
		})
	}
	for id, layer := range map[string]model.Layer{
		"typescript-node/coverage-threshold-configured": model.LayerCoverage,
		"typescript-node/escape-hatch-count":            model.LayerEscapes,
	} {
		if i := slices.IndexFunc(ts.Checks, func(c packs.Check) bool { return c.ID == id }); i < 0 {
			t.Errorf("typescript-node checks = %+v, want %s", ts.Checks, id)
		} else if ts.Checks[i].Layer != layer {
			t.Errorf("%s layer = %q, want %q", id, ts.Checks[i].Layer, layer)
		}
	}
}

func TestDetectNxMonorepo(t *testing.T) {
	nx := embeddedPack(t, "nx-monorepo")
	for _, tc := range []struct {
		name string
		repo fstest.MapFS
		want bool
	}{
		{"nx.json", files("nx.json"), true},
		{"nx.json in a monorepo with TypeScript", files("nx.json", "package.json", "tsconfig.base.json"), true},
		{"package.json and tsconfig.json without nx.json", files("package.json", "tsconfig.json"), false},
		{"nested nx.json only", files("tools/nx.json"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nx.Detected(tc.repo); got != tc.want {
				t.Errorf("detected = %v, want %v", got, tc.want)
			}
		})
	}
	if len(nx.Checks) != 1 || nx.Checks[0].ID != "nx-monorepo/module-boundaries-effective" || nx.Checks[0].Layer != model.LayerCI {
		t.Errorf("nx-monorepo checks = %+v, want nx-monorepo/module-boundaries-effective in layer ci", nx.Checks)
	}
}

func TestDetectJSONHasDevDependency(t *testing.T) {
	const detect = `{"any":[{"jsonHas":{"file":"package.json","anyOf":["dependencies.typescript","devDependencies.typescript"]}}]}`
	assertDetected(t, detect, withFile(files(), "package.json", `{"devDependencies":{"typescript":"^5"}}`), true)
}

const typescriptDependencyDetect = `{"any":[{"jsonHas":{"file":"package.json","anyOf":["devDependencies.typescript"]}}]}`

func TestDetectJSONHasMissingFileFalse(t *testing.T) {
	assertDetected(t, typescriptDependencyDetect, files("tsconfig.json"), false)
}

func TestDetectJSONHasInvalidJSONFalse(t *testing.T) {
	for _, content := range []string{`{"devDependencies":`, `devDependencies: {typescript: x}`, `{} {}`} {
		assertDetected(t, typescriptDependencyDetect, withFile(files(), "package.json", content), false)
	}
}

func TestDetectJSONHasKeyMissingFalse(t *testing.T) {
	assertDetected(t, typescriptDependencyDetect, withFile(files(), "package.json", `{"devDependencies":{"jest":"^29"}}`), false)
	assertDetected(t, typescriptDependencyDetect, withFile(files(), "package.json", `{"devDependencies":"typescript"}`), false)
}

func TestDetectEmptyWorkflowsDirNotDetected(t *testing.T) {
	gha := embeddedPack(t, "github-actions")
	repo := os.DirFS(repoWith(t, ".github/workflows/.keep"))
	if gha.Detected(repo) {
		t.Error("github-actions detected with only .github/workflows/.keep, want not detected")
	}
}

func TestDetectGlobNoDoubleStar(t *testing.T) {
	const detect = `{"any":[{"exists":"**/x.yml"}]}`
	assertDetected(t, detect, files("a/b/x.yml"), false)
	assertDetected(t, detect, files("x.yml"), false)
	assertDetected(t, detect, files("a/x.yml"), true)
}
