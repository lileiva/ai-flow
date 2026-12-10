package packs_test

import (
	"os"
	"path/filepath"
	"testing"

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
