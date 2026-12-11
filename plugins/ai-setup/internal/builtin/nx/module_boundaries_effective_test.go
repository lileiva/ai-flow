package nx_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/nx"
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

func boundariesCheck(files map[string]string) model.Result {
	return nx.ModuleBoundariesEffective(repo(files), model.Options{})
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

func assertEvidence(t *testing.T, got model.Result, want ...model.Evidence) {
	t.Helper()
	if len(got.Evidence) != len(want) {
		t.Fatalf("evidence = %+v, want %+v", got.Evidence, want)
	}
	for i := range want {
		if got.Evidence[i] != want[i] {
			t.Errorf("evidence[%d] = %+v, want %+v", i, got.Evidence[i], want[i])
		}
	}
}

func assertMetrics(t *testing.T, got model.Result, untaggedProjects, catchAll int64) {
	t.Helper()
	want := map[string]model.Metric{
		"untaggedProjects": model.LowerIsBetter(untaggedProjects),
		"catchAll":         model.LowerIsBetter(catchAll),
	}
	if len(got.Metrics) != len(want) {
		t.Fatalf("metrics = %v, want %v", got.Metrics, want)
	}
	for name, m := range want {
		if got.Metrics[name] != m {
			t.Errorf("metrics[%s] = %+v, want %+v", name, got.Metrics[name], m)
		}
	}
}

const eslintWithoutBoundaries = `export default [
  {
    files: ['**/*.ts'],
    rules: { 'no-console': 'error' },
  },
];
`

const taggedProject = `{ "name": "api", "tags": ["scope:api", "type:app"] }`

func TestModuleBoundaries_FailRuleMissing(t *testing.T) {
	got := boundariesCheck(map[string]string{
		"nx.json":               "{}",
		"eslint.config.mjs":     eslintWithoutBoundaries,
		"apps/api/project.json": taggedProject,
	})

	assertFail(t, got)
	assertEvidence(t, got, model.Evidence{Path: ".", Message: "no ESLint configuration enables @nx/enforce-module-boundaries"})
	assertMetrics(t, got, 0, 0)
}

const eslintWithBoundaries = `import nx from '@nx/eslint-plugin';

export default [
  ...nx.configs['flat/base'],
  {
    files: ['**/*.ts'],
    rules: {
      '@nx/enforce-module-boundaries': [
        'error',
        {
          depConstraints: [
            { sourceTag: 'type:app', onlyDependOnLibsWithTags: ['type:lib'] },
            { sourceTag: 'type:lib', onlyDependOnLibsWithTags: ['type:lib'] },
          ],
        },
      ],
    },
  },
];
`

func TestModuleBoundaries_PassTaggedNoWildcard(t *testing.T) {
	got := boundariesCheck(map[string]string{
		"nx.json":               "{}",
		"eslint.config.mjs":     eslintWithBoundaries,
		"apps/api/project.json": taggedProject,
	})

	if got.Status != model.StatusPass || got.Score == nil || *got.Score != 1 {
		t.Fatalf("status %q score %v, want pass 1 (evidence %+v)", got.Status, got.Score, got.Evidence)
	}
	if got.Summary != "" || len(got.Evidence) != 0 {
		t.Errorf("summary %q, evidence %+v, want none", got.Summary, got.Evidence)
	}
	assertMetrics(t, got, 0, 0)
}

const eslintWithCatchAll = `export default [
  {
    files: ['**/*.ts'],
    rules: {
      '@nx/enforce-module-boundaries': [
        'error',
        {
          depConstraints: [
            { sourceTag: 'type:app', onlyDependOnLibsWithTags: ['type:lib'] },
            { sourceTag: '*', onlyDependOnLibsWithTags: ['*'] },
          ],
        },
      ],
    },
  },
];
`

const catchAllMessage = `constraint lets sourceTag "*" depend on libraries with any tag "*"`

func TestModuleBoundaries_FailWildcardSingleQuotes(t *testing.T) {
	got := boundariesCheck(map[string]string{
		"nx.json":               "{}",
		"eslint.config.mjs":     eslintWithCatchAll,
		"apps/api/project.json": taggedProject,
	})

	assertFail(t, got)
	assertEvidence(t, got, model.Evidence{Path: "eslint.config.mjs", Line: 10, Message: catchAllMessage})
	assertMetrics(t, got, 0, 1)
}

const eslintrcWithCatchAll = `{
  "root": true,
  "overrides": [
    {
      "files": ["*.ts"],
      "rules": {
        "@nx/enforce-module-boundaries": [
          "error",
          {
            "depConstraints": [
              { "onlyDependOnLibsWithTags": ["scope:shared", "*"], "sourceTag": "*" }
            ]
          }
        ]
      }
    }
  ]
}
`

func TestModuleBoundaries_FailWildcardDoubleQuotes(t *testing.T) {
	got := boundariesCheck(map[string]string{
		"nx.json":               "{}",
		".eslintrc.json":        eslintrcWithCatchAll,
		"apps/api/project.json": taggedProject,
	})

	assertFail(t, got)
	assertEvidence(t, got, model.Evidence{Path: ".eslintrc.json", Line: 11, Message: catchAllMessage})
	assertMetrics(t, got, 0, 1)
}

func TestModuleBoundaries_LegacyNrwlRuleCounts(t *testing.T) {
	const legacyEslintrc = `{
  "rules": {
    "@nrwl/nx/enforce-module-boundaries": ["error", { "depConstraints": [{ "sourceTag": "*", "onlyDependOnLibsWithTags": ["scope:shared"] }] }]
  }
}
`
	got := boundariesCheck(map[string]string{
		"nx.json":               "{}",
		".eslintrc":             legacyEslintrc,
		"apps/api/project.json": taggedProject,
	})

	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (evidence %+v)", got.Status, model.StatusPass, got.Evidence)
	}
	assertMetrics(t, got, 0, 0)
}

const untaggedMessage = "project has no tags, so no depConstraint applies to it"

func TestModuleBoundaries_FailUntaggedProject(t *testing.T) {
	got := boundariesCheck(map[string]string{
		"nx.json":               "{}",
		"eslint.config.mjs":     eslintWithBoundaries,
		"apps/api/project.json": taggedProject,
		"apps/web/project.json": `{ "name": "web", "tags": [] }`,
		"libs/ui/project.json":  `{ "name": "ui" }`,
	})

	assertFail(t, got)
	assertEvidence(t, got,
		model.Evidence{Path: "apps/web/project.json", Message: untaggedMessage},
		model.Evidence{Path: "libs/ui/project.json", Message: untaggedMessage},
	)
	assertMetrics(t, got, 2, 0)
	if got.Summary != "module boundaries are not enforced: 2 project(s) without tags" {
		t.Errorf("summary = %q", got.Summary)
	}
}

func TestModuleBoundaries_ProjectJSONInNestedDirs(t *testing.T) {
	got := boundariesCheck(map[string]string{
		"nx.json":                         "{}",
		"eslint.config.mjs":               eslintWithBoundaries,
		"apps/api/project.json":           taggedProject,
		"libs/shared/data/project.json":   `{ "name": "data" }`,
		"node_modules/pkg/project.json":   `{ "name": "vendored" }`,
		"dist/libs/ui/project.json":       `{ "name": "built" }`,
		"libs/shared/data/src/index.json": `{ "name": "not a project" }`,
	})

	assertFail(t, got)
	assertEvidence(t, got, model.Evidence{Path: "libs/shared/data/project.json", Message: untaggedMessage})
	assertMetrics(t, got, 1, 0)
}

func TestModuleBoundaries_YAMLConfigCatchAll(t *testing.T) {
	const eslintrcYAML = `rules:
  '@nx/enforce-module-boundaries':
    - error
    - depConstraints:
        - sourceTag: '*'
          onlyDependOnLibsWithTags: ['*']
`
	got := boundariesCheck(map[string]string{"nx.json": "{}", ".eslintrc.yml": eslintrcYAML})

	assertFail(t, got)
	assertEvidence(t, got, model.Evidence{Path: ".eslintrc.yml", Line: 5, Message: catchAllMessage})
	assertMetrics(t, got, 0, 1)
}

func TestModuleBoundaries_ScopedConstraintsAreNotCatchAll(t *testing.T) {
	const scoped = `export default [{
  rules: {
    '@nx/enforce-module-boundaries': ['error', {
      depConstraints: [
        { sourceTag: 'type:app', onlyDependOnLibsWithTags: ['*'] },
        { sourceTag: '*', onlyDependOnLibsWithTags: ['scope:shared'] },
      ],
    }],
  },
}];
`
	got := boundariesCheck(map[string]string{"nx.json": "{}", "eslint.config.js": scoped, "apps/api/project.json": taggedProject})

	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (evidence %+v)", got.Status, model.StatusPass, got.Evidence)
	}
	assertMetrics(t, got, 0, 0)
}

func assertError(t *testing.T, got model.Result, names string) {
	t.Helper()
	if got.Status != model.StatusError || got.Score != nil {
		t.Fatalf("status %q score %v, want error with no score", got.Status, got.Score)
	}
	if !strings.Contains(got.Summary, names) {
		t.Errorf("summary = %q, want it to name %q", got.Summary, names)
	}
}

func TestModuleBoundaries_InvalidProjectJSONErrors(t *testing.T) {
	for name, content := range map[string]string{
		"not JSON":        `{ "name": `,
		"tags not a list": `{ "name": "web", "tags": "scope:web" }`,
	} {
		t.Run(name, func(t *testing.T) {
			got := boundariesCheck(map[string]string{
				"nx.json":               "{}",
				"eslint.config.mjs":     eslintWithBoundaries,
				"apps/web/project.json": content,
			})

			assertError(t, got, "apps/web/project.json")
		})
	}
}

func onDisk(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, repo(files)); err != nil {
		t.Fatal(err)
	}
	return root
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestModuleBoundaries_SkipsFilesItCannotOpen(t *testing.T) {
	root := onDisk(t, map[string]string{
		"nx.json":               "{}",
		"eslint.config.mjs":     eslintWithBoundaries,
		"apps/api/project.json": taggedProject,
	})
	outside := onDisk(t, map[string]string{"project.json": `{ "name": "outside" }`, ".eslintrc.js": eslintWithCatchAll})
	if err := os.Mkdir(filepath.Join(root, "libs"), 0o755); err != nil {
		t.Fatal(err)
	}
	symlink(t, filepath.Join(outside, "project.json"), filepath.Join(root, "libs", "project.json"))
	symlink(t, filepath.Join(outside, ".eslintrc.js"), filepath.Join(root, ".eslintrc.js"))

	got := nx.ModuleBoundariesEffective(repofs.Open(root), model.Options{})

	if got.Status != model.StatusPass {
		t.Fatalf("status = %q, want %q (evidence %+v)", got.Status, model.StatusPass, got.Evidence)
	}
	assertMetrics(t, got, 0, 0)
}

func TestModuleBoundaries_BrokenLinkIsError(t *testing.T) {
	for _, name := range []string{"project.json", "eslint.config.js"} {
		t.Run(name, func(t *testing.T) {
			root := onDisk(t, map[string]string{"nx.json": "{}", "eslint.config.mjs": eslintWithBoundaries})
			symlink(t, filepath.Join(root, "gone"), filepath.Join(root, name))

			got := nx.ModuleBoundariesEffective(repofs.Open(root), model.Options{})

			assertError(t, got, name)
			if strings.Contains(got.Summary, root) {
				t.Errorf("summary = %q, want no absolute path", got.Summary)
			}
		})
	}
}

func TestModuleBoundaries_UnreadableDirectoryIsError(t *testing.T) {
	root := onDisk(t, map[string]string{"nx.json": "{}", "eslint.config.mjs": eslintWithBoundaries, "apps/api/project.json": taggedProject})
	locked := filepath.Join(root, "apps")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	got := nx.ModuleBoundariesEffective(repofs.Open(root), model.Options{})

	assertError(t, got, "apps")
	if strings.Contains(got.Summary, root) {
		t.Errorf("summary = %q, want no absolute path", got.Summary)
	}
}

func TestModuleBoundaries_CatchAllWithNestedObjects(t *testing.T) {
	const nested = `export default [{
  rules: {
    '@nx/enforce-module-boundaries': ['error', {
      depConstraints: [
        { onlyDependOnLibsWithTags: ['type:lib'], sourceTag: 'type:app' },
        { allow: { reason: 'legacy' }, sourceTag: '*', meta: { owner: 'platform' }, onlyDependOnLibsWithTags: ['*'] },
      ],
    }],
  },
}];
`
	got := boundariesCheck(map[string]string{"nx.json": "{}", "eslint.config.cjs": nested, "apps/api/project.json": taggedProject})

	assertFail(t, got)
	assertEvidence(t, got, model.Evidence{Path: "eslint.config.cjs", Line: 6, Message: catchAllMessage})
	assertMetrics(t, got, 0, 1)
}

func TestModuleBoundaries_SummaryListsEveryReason(t *testing.T) {
	const catchAllWithoutRule = "export default [{ depConstraints: [{ sourceTag: '*', onlyDependOnLibsWithTags: ['*'] }] }];\n"
	got := boundariesCheck(map[string]string{"nx.json": "{}", "eslint.config.js": catchAllWithoutRule, "libs/ui/project.json": "{}"})

	assertFail(t, got)
	if want := "module boundaries are not enforced: no @nx/enforce-module-boundaries rule; 1 catch-all constraint(s); 1 project(s) without tags"; got.Summary != want {
		t.Errorf("summary = %q, want %q", got.Summary, want)
	}
	assertEvidence(t, got,
		model.Evidence{Path: ".", Message: "no ESLint configuration enables @nx/enforce-module-boundaries"},
		model.Evidence{Path: "eslint.config.js", Line: 1, Message: catchAllMessage},
		model.Evidence{Path: "libs/ui/project.json", Message: untaggedMessage},
	)
	assertMetrics(t, got, 1, 1)
}
