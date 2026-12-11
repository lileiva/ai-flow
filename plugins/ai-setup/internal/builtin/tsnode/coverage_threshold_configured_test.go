package tsnode_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/tsnode"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

func repo(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func coverageCheck(files map[string]string) model.Result {
	return tsnode.CoverageThresholdConfigured(repo(files), model.Options{})
}

func assertFail(t *testing.T, got model.Result) {
	t.Helper()
	if got.Status != model.StatusFail {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusFail)
	}
	if got.Score == nil || *got.Score != 0 {
		t.Errorf("score = %v, want 0", got.Score)
	}
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
}

func assertMissingThreshold(t *testing.T, got model.Result, paths ...string) {
	t.Helper()
	if len(got.Evidence) != len(paths) {
		t.Fatalf("evidence = %v, want one entry per config %v", got.Evidence, paths)
	}
	for i, p := range paths {
		ev := got.Evidence[i]
		if ev.Path != p || ev.Line != 0 || ev.Message != "sets no coverage threshold of at least 80%" {
			t.Errorf("evidence[%d] = %+v, want {%s 0 sets no coverage threshold of at least 80%%}", i, ev, p)
		}
	}
}

const jestWithoutThreshold = `module.exports = {
  testEnvironment: 'node',
  collectCoverage: true,
};
`

func TestCoverageThreshold_FailJestWithoutThreshold(t *testing.T) {
	got := coverageCheck(map[string]string{"package.json": `{"name":"app"}`, "jest.config.js": jestWithoutThreshold})

	assertFail(t, got)
	assertMissingThreshold(t, got, "jest.config.js")
}

func assertPass(t *testing.T, got model.Result) {
	t.Helper()
	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (evidence %v)", got.Status, model.StatusPass, got.Evidence)
	}
	if got.Score == nil || *got.Score != 1 {
		t.Errorf("score = %v, want 1", got.Score)
	}
	if got.Summary != "" || len(got.Evidence) != 0 {
		t.Errorf("summary %q, evidence %v, want none", got.Summary, got.Evidence)
	}
}

const jestWithThreshold = `import type { Config } from 'jest';

const config: Config = {
  collectCoverage: true,
  coverageThreshold: {
    global: { branches: 70, lines: 85 },
  },
};

export default config;
`

func TestCoverageThreshold_PassJestCoverageThreshold(t *testing.T) {
	assertPass(t, coverageCheck(map[string]string{"jest.config.ts": jestWithThreshold}))
}

const vitestWithThresholds = `import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    coverage: {
      provider: 'v8',
      thresholds: { lines: 80 },
    },
  },
});
`

func TestCoverageThreshold_PassVitestThresholds(t *testing.T) {
	assertPass(t, coverageCheck(map[string]string{"vitest.config.ts": vitestWithThresholds}))
}

func TestCoverageThreshold_FailVitestWithoutThresholds(t *testing.T) {
	const vitestCoverageOnly = "export default { test: { coverage: { provider: 'v8', lines: 90 } } };\n"
	got := coverageCheck(map[string]string{"vitest.config.mts": vitestCoverageOnly})

	assertFail(t, got)
	assertMissingThreshold(t, got, "vitest.config.mts")
}

func TestCoverageThreshold_WarnSomeConfigs(t *testing.T) {
	got := coverageCheck(map[string]string{
		"apps/api/jest.config.ts":  jestWithThreshold,
		"apps/web/jest.config.js":  jestWithoutThreshold,
		"libs/ui/vitest.config.ts": vitestWithThresholds,
	})

	if got.Status != model.StatusWarn || got.Score == nil || *got.Score != float64(2)/float64(3) {
		t.Fatalf("status %q score %v, want warn 2/3", got.Status, got.Score)
	}
	if got.Summary != "1 of 3 test configurations set no coverage threshold of at least 80%" {
		t.Errorf("summary = %q", got.Summary)
	}
	assertMissingThreshold(t, got, "apps/web/jest.config.js")
}

func TestCoverageThreshold_SkipNoConfigs(t *testing.T) {
	got := coverageCheck(map[string]string{"package.json": `{"name":"app","devDependencies":{"typescript":"^5","jest":"^29"}}`, "tsconfig.json": "{}"})

	if got.Status != model.StatusSkip || got.Score != nil || got.Summary == "" {
		t.Fatalf("got %+v, want skip with a reason and no score", got)
	}
}

func TestCoverageThreshold_PassPackageJSONJest(t *testing.T) {
	const pkg = `{
  "name": "app",
  "devDependencies": { "jest": "^29.7.0" },
  "jest": { "coverageThreshold": { "global": { "lines": 90 } } }
}`
	assertPass(t, coverageCheck(map[string]string{"package.json": pkg}))
}

func TestCoverageThreshold_FailPackageJSONJestWithoutThreshold(t *testing.T) {
	const pkg = `{"name":"app","jest":{"testEnvironment":"node"},"scripts":{"lines":"100"}}`
	got := coverageCheck(map[string]string{"package.json": pkg})

	assertFail(t, got)
	assertMissingThreshold(t, got, "package.json")
}

func TestCoverageThreshold_PassNycCheckCoverage(t *testing.T) {
	for name, content := range map[string]string{
		".nycrc":       `{"check-coverage": true, "lines": 85}`,
		".nycrc.yml":   "check-coverage: true\nbranches: 80\n",
		"package.json": `{"name":"app","nyc":{"checkCoverage":true,"statements":95}}`,
	} {
		t.Run(name, func(t *testing.T) {
			assertPass(t, coverageCheck(map[string]string{name: content}))
		})
	}
}

func TestCoverageThreshold_FailNycWithoutCheckCoverage(t *testing.T) {
	got := coverageCheck(map[string]string{".nycrc.json": `{"check-coverage": false, "lines": 85}`})

	assertFail(t, got)
	assertMissingThreshold(t, got, ".nycrc.json")
}

func TestCoverageThreshold_PassC8Rc(t *testing.T) {
	for name, content := range map[string]string{
		".c8rc.json":   `{"check-coverage": true, "functions": 80}`,
		"package.json": `{"name":"app","c8":{"check-coverage":true,"lines":80}}`,
	} {
		t.Run(name, func(t *testing.T) {
			assertPass(t, coverageCheck(map[string]string{name: content}))
		})
	}
}

func TestCoverageThreshold_PassPresetFileWithThreshold(t *testing.T) {
	const preset = "module.exports = { coverageThreshold: { global: { statements: 80 } } };\n"
	got := coverageCheck(map[string]string{
		"jest.preset.js":          preset,
		"apps/api/jest.config.ts": "export default { displayName: 'api', preset: '../../jest.preset.js' };\n",
	})

	assertPass(t, got)
}

func TestCoverageThreshold_FailPresetWithoutThreshold(t *testing.T) {
	got := coverageCheck(map[string]string{
		"jest.preset.js":          "module.exports = { testEnvironment: 'node' };\n",
		"apps/api/jest.config.ts": "export default { preset: '../../jest.preset.js' };\n",
		"apps/web/jest.config.ts": "export default { preset: 'ts-jest' };\n",
		"apps/cli/jest.config.ts": "export default { preset: '../../missing.preset.js' };\n",
	})

	assertFail(t, got)
	assertMissingThreshold(t, got, "apps/api/jest.config.ts", "apps/cli/jest.config.ts", "apps/web/jest.config.ts")
}

func TestCoverageThreshold_ViteConfigCountsOnlyWithTestSection(t *testing.T) {
	const appViteConfig = "export default defineConfig({ plugins: [react()] });\n"
	assertPass(t, coverageCheck(map[string]string{
		"vite.config.ts":              appViteConfig,
		"packages/lib/vite.config.ts": "export default defineConfig({ test: { coverage: { thresholds: { lines: 80 } } } });\n",
	}))

	got := coverageCheck(map[string]string{"vite.config.mts": "export default defineConfig({ test: { environment: 'jsdom' } });\n"})
	assertFail(t, got)
	assertMissingThreshold(t, got, "vite.config.mts")

	if got := coverageCheck(map[string]string{"vite.config.ts": appViteConfig}); got.Status != model.StatusSkip {
		t.Errorf("status = %q with only an app vite.config.ts, want skip", got.Status)
	}
}

func TestCoverageThreshold_WalkSkipsNodeModules(t *testing.T) {
	got := coverageCheck(map[string]string{
		"jest.config.js":                       "module.exports = { coverageThreshold: { global: { lines: 80 } } };\n",
		"node_modules/some-lib/jest.config.js": jestWithoutThreshold,
		"dist/jest.config.js":                  jestWithoutThreshold,
	})

	assertPass(t, got)
}

const jestThresholdFifty = "module.exports = { coverageThreshold: { global: { lines: 50, branches: 50 } } };\n"

func TestCoverageThreshold_FailBelowMin(t *testing.T) {
	got := tsnode.CoverageThresholdConfigured(repo(map[string]string{"jest.config.js": jestThresholdFifty}), model.Options{"min": float64(80)})

	assertFail(t, got)
	assertMissingThreshold(t, got, "jest.config.js")
}

func TestCoverageThreshold_DefaultMinIs80(t *testing.T) {
	got := coverageCheck(map[string]string{"jest.config.js": "module.exports = { coverageThreshold: { global: { lines: 79.9 } } };\n"})

	assertFail(t, got)
	assertMissingThreshold(t, got, "jest.config.js")
}

func TestCoverageThreshold_MinOptionLowersTheBar(t *testing.T) {
	got := tsnode.CoverageThresholdConfigured(repo(map[string]string{"jest.config.js": jestThresholdFifty}), model.Options{"min": float64(50)})

	assertPass(t, got)
}

func TestCoverageThreshold_MinOptionNotANumberIsError(t *testing.T) {
	got := tsnode.CoverageThresholdConfigured(repo(map[string]string{"jest.config.js": jestThresholdFifty}), model.Options{"min": "80"})

	if got.Status != model.StatusError || got.Summary != "option min: want a number, got string" {
		t.Fatalf("got %+v, want error naming the option", got)
	}
}

func TestCoverageThreshold_UnclosedThresholdBlockStillCounts(t *testing.T) {
	assertPass(t, coverageCheck(map[string]string{"jest.config.js": "module.exports = { coverageThreshold: { global: { lines: 90"}))
}

func onDisk(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, repo(files)); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCoverageThreshold_UnreadableDirectoryIsError(t *testing.T) {
	root := onDisk(t, map[string]string{"apps/api/jest.config.js": jestWithoutThreshold})
	locked := filepath.Join(root, "apps")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	got := tsnode.CoverageThresholdConfigured(repofs.Open(root), model.Options{})

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "apps") || strings.Contains(got.Summary, root) {
		t.Fatalf("got %+v, want error naming apps without the absolute path", got)
	}
}

func TestCoverageThreshold_SkipsConfigsItCannotOpen(t *testing.T) {
	root := onDisk(t, map[string]string{"jest.config.js": jestWithThreshold})
	outside := filepath.Join(t.TempDir(), "package.json")
	if err := os.WriteFile(outside, []byte(`{"jest":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "package.json")); err != nil {
		t.Fatal(err)
	}

	assertPass(t, tsnode.CoverageThresholdConfigured(repofs.Open(root), model.Options{}))
}

func TestCoverageThreshold_BrokenConfigLinkIsError(t *testing.T) {
	root := onDisk(t, map[string]string{"README.md": "# App\n"})
	if err := os.Symlink(filepath.Join(root, "gone.js"), filepath.Join(root, "jest.config.js")); err != nil {
		t.Fatal(err)
	}

	got := tsnode.CoverageThresholdConfigured(repofs.Open(root), model.Options{})

	if got.Status != model.StatusError || !strings.Contains(got.Summary, "jest.config.js") || strings.Contains(got.Summary, root) {
		t.Fatalf("got %+v, want error naming jest.config.js without the absolute path", got)
	}
}
