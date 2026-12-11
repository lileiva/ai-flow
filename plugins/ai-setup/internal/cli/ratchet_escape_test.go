package cli_test

import (
	"strings"
	"testing"
)

const (
	escapeHatchCheck = "typescript-node/escape-hatch-count"
	tsSourceFile     = "src/legacy.ts"
)

// escapingSource is TypeScript with n eslint-disable-next-line escapes.
func escapingSource(n int) string {
	return strings.Repeat("// eslint-disable-next-line no-console\nconsole.log('legacy');\n", n)
}

func TestRatchetDetectsOneMoreEscape(t *testing.T) {
	repo := t.TempDir()
	writeRepoFile(t, repo, "package.json", tsPackageJSON)
	writeRepoFile(t, repo, tsSourceFile, escapingSource(3))
	baselineNow(t, repo)
	writeRepoFile(t, repo, tsSourceFile, escapingSource(4))

	got := ratchet(t, repo)

	assertRatchet(t, got, 1,
		"| `"+escapeHatchCheck+"` | 0.94 | 0.93 |",
		"| `"+escapeHatchCheck+"` metric `count` (lower is better) | 3 | 4 |",
		"| `"+escapeHatchCheck+"` metric `eslintDisable` (lower is better) | 3 | 4 |",
	)
}
