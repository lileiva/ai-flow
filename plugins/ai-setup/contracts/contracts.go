// Package contracts embeds the JSON Schemas that define ai-setup's file and
// process contracts and validates documents against them, fully offline.
package contracts

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Schema names accepted by Validate.
const (
	CheckResultV1      = "check-result.v1"
	CheckManifestV1    = "check-manifest.v1"
	PackManifestV1     = "pack-manifest.v1"
	RecipeManifestV1   = "recipe-manifest.v1"
	ConfigV1           = "config.v1"
	BaselineV1         = "baseline.v1"
	ReportV1           = "report.v1"
	ReleaseChecksumsV1 = "release-checksums.v1"
)

const (
	baseURL      = "https://github.com/lileiva/ai-flow/plugins/ai-setup/contracts/"
	schemaSuffix = ".schema.json"
)

//go:embed *.schema.json
var schemaFiles embed.FS

var official = sync.OnceValue(func() registry { return compile(schemaFiles) })

// Validate checks doc against the named schema, e.g. CheckResultV1.
func Validate(name string, doc []byte) error {
	return official().validate(name, doc)
}

type registry struct {
	schemas map[string]*jsonschema.Schema
	err     error
}

// compile builds every *.schema.json in fsys. The loader only reads from
// fsys, so a $ref to anything outside it fails instead of reaching the network.
func compile(fsys fs.FS) registry {
	names, err := schemaNames(fsys)
	if err != nil {
		return registry{err: err}
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(fsLoader{fsys})
	schemas := make(map[string]*jsonschema.Schema, len(names))
	for _, name := range names {
		s, err := c.Compile(baseURL + name + schemaSuffix)
		if err != nil {
			return registry{err: fmt.Errorf("compile schema %s: %w", name, err)}
		}
		schemas[name] = s
	}
	return registry{schemas: schemas}
}

func schemaNames(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("list schemas: %w", err)
	}
	var names []string
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), schemaSuffix); ok {
			names = append(names, name)
		}
	}
	return names, nil
}

func (r registry) validate(name string, doc []byte) error {
	if r.err != nil {
		return r.err
	}
	s, ok := r.schemas[name]
	if !ok {
		return fmt.Errorf("unknown schema %q", name)
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(doc))
	if err != nil {
		return fmt.Errorf("%s: invalid JSON: %w", name, err)
	}
	if err := s.Validate(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

type fsLoader struct{ fsys fs.FS }

func (l fsLoader) Load(url string) (any, error) {
	b, err := fs.ReadFile(l.fsys, strings.TrimPrefix(url, baseURL))
	if err != nil {
		return nil, err
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(b))
}
