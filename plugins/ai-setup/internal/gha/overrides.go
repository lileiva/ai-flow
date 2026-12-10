package gha

import (
	"fmt"
	"slices"
)

// ParseOverrides reads the ciWorkflows, qaDeployWorkflows and
// prodDeployWorkflows lists of the github-actions options. An absent key
// leaves its list nil; a present one, even empty, defines its category.
func ParseOverrides(options map[string]any) (Overrides, error) {
	var o Overrides
	for _, opt := range []struct {
		key  string
		list *[]string
	}{
		{"ciWorkflows", &o.CIWorkflows},
		{"qaDeployWorkflows", &o.QADeployWorkflows},
		{"prodDeployWorkflows", &o.ProdDeployWorkflows},
	} {
		value, ok := options[opt.key]
		if !ok {
			continue
		}
		paths, err := stringList(value)
		if err != nil {
			return Overrides{}, fmt.Errorf("option %s: %w", opt.key, err)
		}
		*opt.list = paths
	}
	return o, nil
}

func stringList(value any) ([]string, error) {
	items, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("want a list of workflow paths, got %T", value)
	}
	paths := make([]string, 0, len(items))
	for _, item := range items {
		p, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("want a workflow path, got %T", item)
		}
		paths = append(paths, p)
	}
	return paths, nil
}

// ListsDeploy reports whether a deploy override lists path, which makes the
// workflow a deploy even when the heuristics do not see one.
func (o Overrides) ListsDeploy(path string) bool {
	return slices.Contains(o.QADeployWorkflows, path) || slices.Contains(o.ProdDeployWorkflows, path)
}
