package packs

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/yamlx"
)

// Detect is a pack's declarative applicability test: either Always, or every
// All rule plus at least one Any rule (an absent list imposes nothing).
type Detect struct {
	Always bool   `json:"always"`
	All    []Rule `json:"all"`
	Any    []Rule `json:"any"`
}

// Rule is one detection condition; the schema allows exactly one of its
// fields.
type Rule struct {
	// Exists is a glob matched one path segment at a time (no "**").
	Exists  string   `json:"exists"`
	JSONHas *JSONHas `json:"jsonHas"`
}

// JSONHas holds when File is a JSON document containing at least one of the
// dotted key paths in AnyOf.
type JSONHas struct {
	File  string   `json:"file"`
	AnyOf []string `json:"anyOf"`
}

// Detected reports whether the pack applies to repo.
func (p Pack) Detected(repo fs.FS) bool {
	if p.Detect.Always {
		return true
	}
	fails := func(r Rule) bool { return !r.matches(repo) }
	matches := func(r Rule) bool { return r.matches(repo) }
	allMatch := !slices.ContainsFunc(p.Detect.All, fails)
	anyMatches := len(p.Detect.Any) == 0 || slices.ContainsFunc(p.Detect.Any, matches)
	return allMatch && anyMatches
}

func (r Rule) matches(repo fs.FS) bool {
	if r.JSONHas != nil {
		return r.JSONHas.matches(repo)
	}
	// A malformed glob matches nothing: fs.Glob returns no paths with its error.
	found, _ := fs.Glob(repo, r.Exists)
	return len(found) > 0
}

// matches treats an unreadable or unparseable file as a non-match: detection
// only decides applicability, it never fails an audit.
func (j JSONHas) matches(repo fs.FS) bool {
	src, err := fs.ReadFile(repo, j.File)
	if err != nil {
		return false
	}
	// The rule names a JSON document whatever the file is called.
	doc, err := yamlx.ParseDocument(".json", src)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(j.AnyOf, func(dotted string) bool {
		_, found := keyPath(dotted).Lookup(doc)
		return found
	})
}

// keyPath turns "a.b" into the query path ["a"]["b"], so segments such as
// "@types/node" need no escaping rules of their own.
func keyPath(dotted string) yamlx.Path {
	var expr strings.Builder
	for _, key := range strings.Split(dotted, ".") {
		quoted, _ := json.Marshal(key) // a string always marshals
		expr.WriteString("[" + string(quoted) + "]")
	}
	// Bracketed JSON string keys are always valid query syntax.
	p, _ := yamlx.ParsePath(expr.String())
	return p
}
