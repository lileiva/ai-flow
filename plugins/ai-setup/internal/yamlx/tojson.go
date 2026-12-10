package yamlx

import (
	"fmt"
	"math"

	"go.yaml.in/yaml/v3"
)

// ToJSON converts a single YAML document into compact JSON with sorted keys
// and a trailing newline. Mapping keys keep their YAML text ("1", "on",
// "0x1"); timestamps stay strings. Errors carry the YAML line.
func ToJSON(src []byte) ([]byte, error) {
	v, err := decodeYAML(src)
	if err != nil {
		return nil, err
	}
	return CompactJSON(v), nil
}

func decodeYAML(src []byte) (any, error) {
	root, err := Decode(src)
	if err != nil {
		return nil, err
	}
	return jsonValue(root)
}

func jsonValue(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.AliasNode:
		return jsonValue(n.Alias)
	case yaml.MappingNode:
		return jsonObject(n)
	case yaml.SequenceNode:
		return jsonArray(n)
	}
	return jsonScalar(n)
}

func jsonObject(n *yaml.Node) (map[string]any, error) {
	m := make(map[string]any, len(n.Content)/2)
	for i := 0; i < len(n.Content); i += 2 {
		key := resolveAlias(n.Content[i])
		if key.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("yaml: line %d: mapping key must be a scalar", key.Line)
		}
		if _, dup := m[key.Value]; dup {
			return nil, fmt.Errorf("yaml: line %d: mapping key %q already defined", key.Line, key.Value)
		}
		v, err := jsonValue(n.Content[i+1])
		if err != nil {
			return nil, err
		}
		m[key.Value] = v
	}
	return m, nil
}

func jsonArray(n *yaml.Node) ([]any, error) {
	items := make([]any, 0, len(n.Content))
	for _, item := range n.Content {
		v, err := jsonValue(item)
		if err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, nil
}

func jsonScalar(n *yaml.Node) (any, error) {
	if n.ShortTag() == "!!timestamp" {
		return n.Value, nil
	}
	var v any
	if err := n.Decode(&v); err != nil {
		return nil, fmt.Errorf("yaml: line %d: cannot decode %q as %s", n.Line, n.Value, n.ShortTag())
	}
	if f, ok := v.(float64); ok && (math.IsInf(f, 0) || math.IsNaN(f)) {
		return nil, fmt.Errorf("yaml: line %d: %s is not representable in JSON", n.Line, n.Value)
	}
	return v, nil
}

func resolveAlias(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode {
		return n.Alias
	}
	return n
}
