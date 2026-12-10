package packs

import (
	"io/fs"
	"slices"
)

// Detect is a pack's declarative applicability test.
type Detect struct {
	Any []Rule `json:"any"`
}

// Rule is one detection condition.
type Rule struct {
	// Exists is a glob matched one path segment at a time (no "**").
	Exists string `json:"exists"`
}

// Detected reports whether the pack applies to repo.
func (p Pack) Detected(repo fs.FS) bool {
	return slices.ContainsFunc(p.Detect.Any, func(r Rule) bool { return r.matches(repo) })
}

func (r Rule) matches(repo fs.FS) bool {
	// A malformed glob matches nothing: fs.Glob returns no paths with its error.
	found, _ := fs.Glob(repo, r.Exists)
	return len(found) > 0
}
