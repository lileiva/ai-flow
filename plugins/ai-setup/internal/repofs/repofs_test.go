package repofs_test

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/repofs"
)

// repoWith creates a repository in a temp dir with each file holding "x".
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

func assertDenied(t *testing.T, fsys fs.FS, name string) {
	t.Helper()
	f, err := fsys.Open(name)
	if err == nil {
		f.Close()
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("open %q: err = %v, want permission error", name, err)
	}
}

func assertReadable(t *testing.T, fsys fs.FS, name string) {
	t.Helper()
	got, err := fs.ReadFile(fsys, name)
	if err != nil || string(got) != "x" {
		t.Errorf("read %q = %q, %v; want \"x\", nil", name, got, err)
	}
}

func TestOpenAllowsRegularFile(t *testing.T) {
	fsys := repofs.Open(repoWith(t, "README.md", ".github/workflows/ci.yml"))
	assertReadable(t, fsys, "README.md")
	assertReadable(t, fsys, ".github/workflows/ci.yml")
}

func TestOpenDeniesDotEnvVariants(t *testing.T) {
	fsys := repofs.Open(repoWith(t, ".env", ".env.local", "app/.env.production", ".env.example", ".env.sample"))
	assertDenied(t, fsys, ".env")
	assertDenied(t, fsys, ".env.local")
	assertDenied(t, fsys, "app/.env.production")
	assertReadable(t, fsys, ".env.example")
	assertReadable(t, fsys, ".env.sample")
}

func TestOpenDeniesKeysAndRc(t *testing.T) {
	secrets := []string{"a.pem", "certs/b.key", "id_rsa", "id_rsa.pub", "id_ed25519.pub", ".npmrc", ".netrc"}
	fsys := repofs.Open(repoWith(t, append(secrets, "keys.md", "pem.txt")...))
	for _, name := range secrets {
		assertDenied(t, fsys, name)
	}
	assertReadable(t, fsys, "keys.md")
	assertReadable(t, fsys, "pem.txt")
}

func TestOpenDeniesGitDir(t *testing.T) {
	fsys := repofs.Open(repoWith(t, ".git/config", ".github/CODEOWNERS"))
	assertDenied(t, fsys, ".git")
	assertDenied(t, fsys, ".git/config")
	assertReadable(t, fsys, ".github/CODEOWNERS")
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestSymlinkOutsideRootDenied(t *testing.T) {
	outside := repoWith(t, "secret.txt")
	root := repoWith(t, "README.md")
	symlink(t, filepath.Join(outside, "secret.txt"), filepath.Join(root, "file-link"))
	symlink(t, outside, filepath.Join(root, "dir-link"))
	symlink(t, "../"+filepath.Base(outside)+"/secret.txt", filepath.Join(root, "relative-link"))
	symlink(t, "..", filepath.Join(root, "parent-link"))
	symlink(t, "README.md", filepath.Join(root, "inside-link"))
	fsys := repofs.Open(root)
	assertDenied(t, fsys, "parent-link")
	assertDenied(t, fsys, "file-link")
	assertDenied(t, fsys, "dir-link")
	assertDenied(t, fsys, "dir-link/secret.txt")
	assertDenied(t, fsys, "relative-link")
	assertReadable(t, fsys, "inside-link")
}

func TestSymlinkToSecretDenied(t *testing.T) {
	root := repoWith(t, ".env")
	symlink(t, ".env", filepath.Join(root, "settings.txt"))
	assertDenied(t, repofs.Open(root), "settings.txt")
}

func TestOpenRejectsInvalidPath(t *testing.T) {
	fsys := repofs.Open(repoWith(t, "README.md"))
	for _, name := range []string{"../README.md", "/README.md", "a/../README.md"} {
		_, err := fsys.Open(name)
		if !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("open %q: err = %v, want invalid argument", name, err)
		}
	}
}

func assertRelativeError(t *testing.T, root string, err error, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
	real, _ := filepath.EvalSymlinks(root)
	for _, dir := range []string{root, real} {
		if err != nil && strings.Contains(err.Error(), dir) {
			t.Errorf("err = %q, must not contain the repository path", err)
		}
	}
}

func TestOpenMissingFileErrorIsRelative(t *testing.T) {
	root := repoWith(t, "README.md")
	_, err := repofs.Open(root).Open("docs/missing.md")
	assertRelativeError(t, root, err, fs.ErrNotExist)
}

func TestOpenUnreadableDirErrorIsRelative(t *testing.T) {
	root := repoWith(t, "locked/a.txt")
	locked := filepath.Join(root, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	_, err := repofs.Open(root).Open("locked")
	assertRelativeError(t, root, err, fs.ErrPermission)
}

func walkPaths(t *testing.T, fsys fs.FS, excludes ...string) []string {
	t.Helper()
	var got []string
	err := repofs.Walk(fsys, excludes, func(p string) error {
		got = append(got, p)
		return nil
	})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	return got
}

func TestWalkLexicographicSkipsHeavyDirs(t *testing.T) {
	heavy := []string{"node_modules", "dist", "build", "out", "coverage", ".nx", ".next", "vendor", ".git", "tmp"}
	files := []string{"src/b.ts", "src/a.ts", "README.md", "apps/web/dist/x.js", "apps/web/main.ts", "outline.md"}
	for _, dir := range heavy {
		files = append(files, dir+"/x.ts")
	}
	got := walkPaths(t, repofs.Open(repoWith(t, files...)))
	want := []string{"README.md", "apps/web/main.ts", "outline.md", "src/a.ts", "src/b.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("Walk = %q, want %q", got, want)
	}
}

// tsc and Nx write declarations to out-tsc, generated and gitignored like
// dist, at the root or inside a project.
func TestWalkSkipsTypeScriptOutput(t *testing.T) {
	root := repoWith(t,
		"src/a.ts", "out-tsc/src/a.d.ts",
		"libs/core/src/index.ts", "libs/core/out-tsc/libs/core/src/index.d.ts",
		"out-tsc.md",
	)
	got := walkPaths(t, repofs.Open(root))
	want := []string{"libs/core/src/index.ts", "out-tsc.md", "src/a.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("Walk = %q, want %q", got, want)
	}
}

func TestWalkSkipsNestedRepositories(t *testing.T) {
	root := repoWith(t,
		".git/HEAD", "src/a.ts",
		".claude/worktrees/feature/.git", ".claude/worktrees/feature/src/a.ts",
		"third_party/lib/.git/HEAD", "third_party/lib/b.ts",
	)
	got := walkPaths(t, repofs.Open(root))
	want := []string{"src/a.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("Walk = %q, want %q", got, want)
	}
}

func TestWalkExtraExcludes(t *testing.T) {
	fsys := repofs.Open(repoWith(t, "src/a.ts", "src/a.gen.ts", "generated/x.ts", "libs/legacy/y.ts", "libs/core/z.ts"))
	got := walkPaths(t, fsys, "generated", "src/*.gen.ts", "libs/legacy")
	want := []string{"libs/core/z.ts", "src/a.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("Walk = %q, want %q", got, want)
	}
}

func TestWalkBadExcludePatternErrors(t *testing.T) {
	called := false
	err := repofs.Walk(repofs.Open(repoWith(t, "a.ts")), []string{"src/[a-"}, func(string) error {
		called = true
		return nil
	})
	if !errors.Is(err, path.ErrBadPattern) || !strings.Contains(err.Error(), "src/[a-") {
		t.Errorf("err = %v, want bad pattern naming %q", err, "src/[a-")
	}
	if called {
		t.Error("fn called despite an invalid exclude pattern")
	}
}

func TestWalkUnreadableDirErrors(t *testing.T) {
	root := repoWith(t, "a.ts", "locked/b.ts")
	locked := filepath.Join(root, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	err := repofs.Walk(repofs.Open(root), nil, func(string) error { return nil })
	assertRelativeError(t, root, err, fs.ErrPermission)
}

func TestRelativeRootSymlinkOutsideDenied(t *testing.T) {
	outside := repoWith(t, "secret.txt")
	root := repoWith(t, "README.md")
	symlink(t, filepath.Join(outside, "secret.txt"), filepath.Join(root, "file-link"))
	t.Chdir(root)
	fsys := repofs.Open(".")
	assertDenied(t, fsys, "file-link")
	assertReadable(t, fsys, "README.md")
}
