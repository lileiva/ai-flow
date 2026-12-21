package gha

import (
	"fmt"
	"slices"
	"strings"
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
		paths, err := stringList(value, "workflow paths", "a workflow path")
		if err != nil {
			return Overrides{}, fmt.Errorf("option %s: %w", opt.key, err)
		}
		*opt.list = paths
	}
	return o, nil
}

// stringList reads a JSON list of strings; its errors name the list items and
// one item.
func stringList(value any, items, item string) ([]string, error) {
	values, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("want a list of %s, got %T", items, value)
	}
	list := make([]string, 0, len(values))
	for _, v := range values {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("want %s, got %T", item, v)
		}
		list = append(list, s)
	}
	return list, nil
}

// ListsDeploy reports whether a deploy override lists path, which makes the
// workflow a deploy even when the heuristics do not see one.
func (o Overrides) ListsDeploy(path string) bool {
	return slices.Contains(o.QADeployWorkflows, path) || slices.Contains(o.ProdDeployWorkflows, path)
}

// DefaultEnvironmentInputs are the reusable workflow inputs that pick the
// environment when the environmentInputs option is absent.
var DefaultEnvironmentInputs = []string{"environment", "env", "stage"}

// ReusableCallRule tells which reusable workflow calls deploy production:
// EnvironmentInputs are the `with` inputs that pick the environment, and
// ProdEnvironments are environment names that, besides the usual production
// names, mean production.
type ReusableCallRule struct {
	EnvironmentInputs []string
	ProdEnvironments  []string
}

// ParseReusableCallRule reads the environmentInputs and prodEnvironments
// github-actions options. A configured environmentInputs replaces
// DefaultEnvironmentInputs rather than adding to it.
func ParseReusableCallRule(options map[string]any) (ReusableCallRule, error) {
	rule := ReusableCallRule{EnvironmentInputs: slices.Clone(DefaultEnvironmentInputs)}
	if value, ok := options["environmentInputs"]; ok {
		inputs, err := stringList(value, "input names", "an input name")
		if err == nil && slices.ContainsFunc(inputs, func(name string) bool { return strings.TrimSpace(name) == "" }) {
			err = fmt.Errorf("want non-empty input names, got %q", inputs)
		}
		if err != nil {
			return ReusableCallRule{}, fmt.Errorf("option environmentInputs: %w", err)
		}
		rule.EnvironmentInputs = inputs
	}
	if value, ok := options["prodEnvironments"]; ok {
		names, err := stringList(value, "environment names", "an environment name")
		if err != nil {
			return ReusableCallRule{}, fmt.Errorf("option prodEnvironments: %w", err)
		}
		rule.ProdEnvironments = names
	}
	return rule, nil
}
