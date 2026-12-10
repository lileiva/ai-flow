package githubactions_test

import (
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/builtin/githubactions"
	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

func TestCodeownersPresent_FailAbsent(t *testing.T) {
	fsys := repo(map[string]string{".github/workflows/ci.yml": ciWorkflow})

	got := githubactions.CodeownersPresent(fsys, model.Options{})

	assertFail(t, got)
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
	if len(got.Evidence) != 0 {
		t.Errorf("evidence = %v, want none", got.Evidence)
	}
}

func TestCodeownersPresent_PassStar(t *testing.T) {
	got := codeownersCheck(t, map[string]string{".github/CODEOWNERS": "* @org/team\n"})

	assertPass(t, got)
	if got.Summary != "" || len(got.Evidence) != 0 {
		t.Errorf("summary %q, evidence %v, want none", got.Summary, got.Evidence)
	}
}

func codeownersCheck(t *testing.T, files map[string]string) model.Result {
	t.Helper()
	files[".github/workflows/ci.yml"] = ciWorkflow
	return githubactions.CodeownersPresent(repo(files), model.Options{})
}

func TestCodeownersPresent_PassGithubDirRule(t *testing.T) {
	for _, tc := range []struct{ file, rules string }{
		{"docs/CODEOWNERS", ".github/workflows/ @a\n"},
		{"CODEOWNERS", "/.github/ @org/platform\n"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			assertPass(t, codeownersCheck(t, map[string]string{tc.file: tc.rules}))
		})
	}
}

func TestCodeownersPresent_FailLastMatchWithoutOwner(t *testing.T) {
	got := codeownersCheck(t, map[string]string{".github/CODEOWNERS": "* @a\n/.github/\n"})

	assertFail(t, got)
	assertCodeownersEvidence(t, got, ".github/CODEOWNERS", 2, `"/.github/" has no owners`)
}

func assertCodeownersEvidence(t *testing.T, got model.Result, path string, line int, message string) {
	t.Helper()
	if got.Summary == "" {
		t.Errorf("summary is empty, want the reason")
	}
	if len(got.Evidence) != 1 {
		t.Fatalf("evidence = %v, want one entry", got.Evidence)
	}
	ev := got.Evidence[0]
	if ev.Path != path || ev.Line != line || !strings.Contains(ev.Message, message) {
		t.Errorf("evidence = %s:%d %q, want %s:%d containing %q", ev.Path, ev.Line, ev.Message, path, line, message)
	}
}

func TestCodeownersPresent_FailNoRuleCoversWorkflows(t *testing.T) {
	got := codeownersCheck(t, map[string]string{"CODEOWNERS": "*.js @a\n/src/ @b\n"})

	assertFail(t, got)
	assertCodeownersEvidence(t, got, "CODEOWNERS", 0, "no rule matches .github/workflows/")
}

func TestCodeownersPresent_PrecedenceGithubDirOverRoot(t *testing.T) {
	got := codeownersCheck(t, map[string]string{
		".github/CODEOWNERS": "/src/ @a\n",
		"CODEOWNERS":         "* @a\n",
		"docs/CODEOWNERS":    "* @a\n",
	})

	assertFail(t, got)
	assertCodeownersEvidence(t, got, ".github/CODEOWNERS", 0, "no rule matches")
}

func TestCodeownersPresent_IgnoresCommentsAndBlank(t *testing.T) {
	got := codeownersCheck(t, map[string]string{
		".github/CODEOWNERS": "# Owners\n\n* @a\n   \n/.github/   # TODO assign an owner\n",
	})

	assertFail(t, got)
	assertCodeownersEvidence(t, got, ".github/CODEOWNERS", 5, `"/.github/" has no owners`)
}

func TestCodeownersPresent_PassDoubleStar(t *testing.T) {
	for _, pattern := range []string{"**", "/.github/**", "**/*.yml", "**/.github/", ".github/**/*.yml"} {
		t.Run(pattern, func(t *testing.T) {
			assertPass(t, codeownersCheck(t, map[string]string{".github/CODEOWNERS": pattern + " @org/team\n"}))
		})
	}
}

func TestCodeownersPresent_TrailingStarDoesNotOwnSubdirectories(t *testing.T) {
	got := codeownersCheck(t, map[string]string{".github/CODEOWNERS": "/.github/* @a\n"})

	assertFail(t, got)
	assertCodeownersEvidence(t, got, ".github/CODEOWNERS", 0, "no rule matches")
}

func TestCodeownersPresent_ErrorWhenCodeownersUnreadable(t *testing.T) {
	got := codeownersCheck(t, map[string]string{
		".github/CODEOWNERS/README.md": "not a CODEOWNERS file\n",
		"CODEOWNERS":                   "* @a\n",
	})

	if got.Status != model.StatusError {
		t.Fatalf("status = %q, want %q", got.Status, model.StatusError)
	}
	if !strings.Contains(got.Summary, ".github/CODEOWNERS") {
		t.Errorf("summary = %q, want it to name .github/CODEOWNERS", got.Summary)
	}
}
