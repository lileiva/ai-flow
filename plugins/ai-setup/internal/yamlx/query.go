package yamlx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Path is a parsed query expression: `.` or a sequence of `.key`, `["key"]`
// and `[n]` steps, for example `.on.push.branches[0]`.
type Path []step

type step struct {
	key     string
	index   int
	isIndex bool
}

var (
	dotKeyRE     = regexp.MustCompile(`^\.([A-Za-z_][A-Za-z0-9_]*)`)
	indexRE      = regexp.MustCompile(`^\[(0|[1-9][0-9]*)\]`)
	bracketKeyRE = regexp.MustCompile(`^\[("(?:[^"\\]|\\.)*")\]`)
)

// ParsePath parses a query expression. Keys that are not identifiers
// (dashes, spaces, digits first) need the `["key"]` form.
func ParsePath(expr string) (Path, error) {
	if expr == "." {
		return Path{}, nil
	}
	if expr == "" {
		return nil, errors.New(`invalid query expression "": empty`)
	}
	var p Path
	for offset := 0; offset < len(expr); {
		s, n, ok := nextStep(expr[offset:])
		if !ok {
			return nil, fmt.Errorf("invalid query expression %q: unexpected %q at offset %d", expr, expr[offset:], offset)
		}
		p = append(p, s)
		offset += n
	}
	return p, nil
}

func nextStep(rest string) (step, int, bool) {
	if m := dotKeyRE.FindStringSubmatch(rest); m != nil {
		return step{key: m[1]}, len(m[0]), true
	}
	if m := indexRE.FindStringSubmatch(rest); m != nil {
		i, err := strconv.Atoi(m[1])
		return step{index: i, isIndex: true}, len(m[0]), err == nil
	}
	if m := bracketKeyRE.FindStringSubmatch(rest); m != nil {
		var key string
		err := json.Unmarshal([]byte(m[1]), &key)
		return step{key: key}, len(m[0]), err == nil
	}
	return step{}, 0, false
}

// Lookup follows the path through objects and arrays. found is false when a
// key or index does not exist or a step meets a value of the wrong kind; the
// value is then nil.
func (p Path) Lookup(doc any) (value any, found bool) {
	v := doc
	for _, s := range p {
		if v, found = s.apply(v); !found {
			return nil, false
		}
	}
	return v, true
}

func (s step) apply(v any) (any, bool) {
	if s.isIndex {
		items, ok := v.([]any)
		if !ok || s.index >= len(items) {
			return nil, false
		}
		return items[s.index], true
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	got, ok := m[s.key]
	return got, ok
}

// ParseDocument decodes src as JSON for .json names, as YAML for .yaml/.yml,
// and otherwise as JSON first, then YAML. JSON numbers keep their text.
func ParseDocument(name string, src []byte) (any, error) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".json":
		return decodeJSON(src)
	case ".yaml", ".yml":
		return decodeYAML(src)
	}
	if v, err := decodeJSON(src); err == nil {
		return v, nil
	}
	return decodeYAML(src)
}

func decodeJSON(src []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); errors.Is(err, io.EOF) {
		return nil, errors.New("json: empty document")
	} else if err != nil {
		return nil, fmt.Errorf("json: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("json: unexpected data after the top-level value")
	}
	return v, nil
}

// CompactJSON encodes a decoded document value as compact JSON with sorted
// keys, literal HTML characters and a trailing newline.
func CompactJSON(v any) []byte {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	// Decoded documents hold only maps, slices, strings, bools, nil, finite
	// numbers and json.Number values taken from valid JSON, which always encode.
	_ = enc.Encode(v)
	return out.Bytes()
}
