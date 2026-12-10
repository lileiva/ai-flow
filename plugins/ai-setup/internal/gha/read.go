package gha

import (
	"io/fs"
	"slices"
)

// ReadAll parses every `.github/workflows/*.yml` and `*.yaml` file of the
// repository, in lexicographic path order.
func ReadAll(fsys fs.FS) ([]Workflow, error) {
	// The patterns are constants, so Glob cannot fail with ErrBadPattern.
	yml, _ := fs.Glob(fsys, ".github/workflows/*.yml")
	yaml, _ := fs.Glob(fsys, ".github/workflows/*.yaml")
	paths := append(yml, yaml...)
	slices.Sort(paths)

	var workflows []Workflow
	for _, p := range paths {
		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil, err
		}
		wf, err := Parse(p, src)
		if err != nil {
			return nil, err
		}
		workflows = append(workflows, wf)
	}
	return workflows, nil
}
