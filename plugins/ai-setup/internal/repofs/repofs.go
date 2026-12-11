// Package repofs gives checks read access to the audited repository without
// exposing secrets: files that usually hold credentials cannot be opened, and
// symbolic links cannot lead outside the repository.
package repofs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Open returns the repository rooted at root as a file system that refuses
// to open secret files and anything outside root.
func Open(root string) fs.FS {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return repoFS{root: root}
}

type repoFS struct {
	root string
}

func (r repoFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	real, err := filepath.EvalSymlinks(filepath.Join(r.root, filepath.FromSlash(name)))
	if err != nil {
		return nil, withPath(name, err)
	}
	// Rel cannot fail: root and real are both absolute.
	rel, _ := filepath.Rel(r.root, real)
	rel = filepath.ToSlash(rel)
	if denied(name) || denied(rel) || escapesRoot(rel) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	f, err := os.Open(real)
	if err != nil {
		return nil, withPath(name, err)
	}
	return f, nil
}

func escapesRoot(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, "../")
}

// withPath replaces the absolute path in an OS error with the repository
// relative name, so reports never leak where the repository lives.
func withPath(name string, err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		pathErr.Path = name
	}
	return err
}

func denied(name string) bool {
	for _, segment := range strings.Split(name, "/") {
		if deniedName(segment) {
			return true
		}
	}
	return false
}

func deniedName(base string) bool {
	switch base {
	case ".env.example", ".env.sample":
		return false
	case ".env", ".npmrc", ".netrc", ".git":
		return true
	}
	return strings.HasPrefix(base, ".env.") ||
		strings.HasSuffix(base, ".pem") ||
		strings.HasSuffix(base, ".key") ||
		strings.HasPrefix(base, "id_rsa") ||
		strings.HasPrefix(base, "id_ed25519")
}

// Walk calls fn with the slash-separated path of every file in fsys, in
// lexical order, skipping dependency, build and VCS directories, nested
// repositories (worktrees, clones, submodules) and every path that matches one
// of the excludes globs (path.Match syntax).
func Walk(fsys fs.FS, excludes []string, fn func(path string) error) error {
	for _, pattern := range excludes {
		if _, err := path.Match(pattern, ""); err != nil {
			return fmt.Errorf("repofs: exclude %q: %w", pattern, err)
		}
	}
	return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skippedDirs[d.Name()] || excluded(p, excludes) || p != "." && isRepository(fsys, p) {
				return fs.SkipDir
			}
			return nil
		}
		if excluded(p, excludes) {
			return nil
		}
		return fn(p)
	})
}

// isRepository reports whether dir holds a .git entry, a directory for a clone
// or a file for a worktree or submodule. Git never tracks such a directory as
// part of the enclosing repository. The listing is read because opening .git
// itself is denied. A listing error is left to WalkDir, which reports it.
func isRepository(fsys fs.FS, dir string) bool {
	entries, _ := fs.ReadDir(fsys, dir)
	for _, e := range entries {
		if e.Name() == ".git" {
			return true
		}
	}
	return false
}

func excluded(p string, excludes []string) bool {
	for _, pattern := range excludes {
		if matched, _ := path.Match(pattern, p); matched {
			return true
		}
	}
	return false
}

var skippedDirs = map[string]bool{
	"node_modules": true, "dist": true, "build": true, "out": true, "out-tsc": true, "coverage": true,
	".nx": true, ".next": true, "vendor": true, ".git": true, "tmp": true,
}
