package packs_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/packs"
)

// onDisk writes fsys into a temporary directory and returns its path.
func onDisk(t *testing.T, fsys fstest.MapFS) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, fsys); err != nil {
		t.Fatal(err)
	}
	return dir
}

func loadDir(t *testing.T, dir string) []packs.Pack {
	t.Helper()
	got, err := packs.LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir(%s) error = %v, want nil", dir, err)
	}
	return got
}

func TestLoadDirResolvesRunFilesInCheckDir(t *testing.T) {
	fsys := manifests(validPack, validCheck)
	fsys["demo/checks/c/c.sh"] = &fstest.MapFile{Data: []byte("exit 0\n")}
	dir := onDisk(t, fsys)

	demo := findPack(t, loadDir(t, dir), "demo")

	want := []string{"sh", filepath.Join(dir, "demo", "checks", "c", "c.sh")}
	if got := demo.Checks[0].Run; !slices.Equal(got, want) {
		t.Errorf("Run = %q, want %q", got, want)
	}
}

func TestLoadDirKeepsRunArgsThatAreNotCheckFiles(t *testing.T) {
	dir := onDisk(t, manifests(validPack, validCheck))

	demo := findPack(t, loadDir(t, dir), "demo")

	if got, want := demo.Checks[0].Run, []string{"sh", "c.sh"}; !slices.Equal(got, want) {
		t.Errorf("Run = %q, want %q", got, want)
	}
}

func TestLoadDirMarksSourcePacksDir(t *testing.T) {
	demo := findPack(t, loadDir(t, onDisk(t, manifests(validPack, validCheck))), "demo")

	if demo.Source != packs.SourcePacksDir {
		t.Errorf("Source = %q, want %q", demo.Source, packs.SourcePacksDir)
	}
}

func TestLoadEmbeddedMarksSourceEmbedded(t *testing.T) {
	if got := embeddedPack(t, "github-actions").Source; got != packs.SourceEmbedded {
		t.Errorf("Source = %q, want %q", got, packs.SourceEmbedded)
	}
}
