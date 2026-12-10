package packs_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func assertErrorContains(t *testing.T, err error, want ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want one containing %q", want)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error = %q, want it to contain %q", err, w)
		}
	}
}

func TestLoadDirInvalidManifestNamesTheFile(t *testing.T) {
	noVersion := strings.Replace(validPack, `"version":"1.0.0",`, "", 1)
	dir := onDisk(t, manifests(noVersion, validCheck))

	_, err := packs.LoadDir(dir)

	assertErrorContains(t, err, filepath.Join(dir, "demo", "pack.json"), "pack-manifest.v1")
}

func TestLoadDirMissingCheckManifestNamesTheFile(t *testing.T) {
	dir := onDisk(t, manifests(validPack, ""))

	_, err := packs.LoadDir(dir)

	assertErrorContains(t, err, filepath.Join(dir, "demo", "checks", "c", "check.json"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want fs.ErrNotExist", err)
	}
}

func TestLoadDirMissingDirErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")

	_, err := packs.LoadDir(dir)

	assertErrorContains(t, err, dir)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want fs.ErrNotExist", err)
	}
}

func TestLoadDirFileInsteadOfDirErrors(t *testing.T) {
	file := filepath.Join(onDisk(t, manifests(validPack, validCheck)), "demo", "pack.json")

	_, err := packs.LoadDir(file)

	assertErrorContains(t, err, file, "not a directory")
}

func TestLoadAllAppendsDirPacksAfterEmbedded(t *testing.T) {
	got, err := packs.LoadAll([]string{onDisk(t, manifests(validPack, validCheck))})
	if err != nil {
		t.Fatalf("LoadAll() error = %v, want nil", err)
	}
	if len(got) < 2 {
		t.Fatalf("LoadAll() = %+v, want the embedded packs and demo", got)
	}

	if last := got[len(got)-1]; last.Name != "demo" || last.Source != packs.SourcePacksDir {
		t.Errorf("last pack = %+v, want demo from %s", last, packs.SourcePacksDir)
	}
	if first := got[0]; first.Source != packs.SourceEmbedded {
		t.Errorf("first pack = %+v, want an embedded pack", first)
	}
}

func TestLoadAllRejectsCollisionWithEmbedded(t *testing.T) {
	ghPack := strings.Replace(validPack, `"name":"demo"`, `"name":"github-actions"`, 1)
	ghPack = strings.Replace(ghPack, `"checks":["c"]`, `"checks":[]`, 1)
	dir := onDisk(t, fstest.MapFS{"gh/pack.json": {Data: []byte(ghPack)}})

	_, err := packs.LoadAll([]string{dir})

	assertErrorContains(t, err, filepath.Join(dir, "gh", "pack.json"), `"github-actions"`, "embedded")
}

func TestLoadAllRejectsCollisionBetweenDirs(t *testing.T) {
	first := onDisk(t, manifests(validPack, validCheck))
	second := onDisk(t, manifests(validPack, validCheck))

	_, err := packs.LoadAll([]string{first, second})

	assertErrorContains(t, err, filepath.Join(second, "demo", "pack.json"), `"demo"`, filepath.Join(first, "demo", "pack.json"))
}

func TestLoadAllStopsAtFirstDirError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")

	_, err := packs.LoadAll([]string{missing})

	assertErrorContains(t, err, missing)
}
