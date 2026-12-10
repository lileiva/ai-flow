package contracts

import (
	"encoding/json"
	"errors"
	"slices"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

type unreadableFS struct{}

func (unreadableFS) Open(string) (fs.File, error) { return nil, fs.ErrPermission }

func TestCompileListError(t *testing.T) {
	r := compile(unreadableFS{})
	if !errors.Is(r.err, fs.ErrPermission) {
		t.Errorf("compile(unreadable).err = %v, want fs.ErrPermission", r.err)
	}
}

func TestCompileErrorsSurfaceFromValidate(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"malformed JSON":  {"bad.v1.schema.json": {Data: []byte(`{`)}},
		"invalid keyword": {"bad.v1.schema.json": {Data: []byte(`{"type": 5}`)}},
		"ref outside dir": {"bad.v1.schema.json": {Data: []byte(`{"$ref": "https://example.com/remote.json"}`)}},
		"missing sibling": {"bad.v1.schema.json": {Data: []byte(`{"$ref": "other.v1.schema.json"}`)}},
	}
	for name, fsys := range cases {
		t.Run(name, func(t *testing.T) {
			err := compile(fsys).validate("bad.v1", []byte(`{}`))
			if err == nil || !strings.Contains(err.Error(), "compile schema bad.v1") {
				t.Errorf("validate after failed compile = %v, want compile error", err)
			}
		})
	}
}

func TestCompileIgnoresNonSchemaFiles(t *testing.T) {
	r := compile(fstest.MapFS{
		"ok.v1.schema.json": {Data: []byte(`{"type": "object"}`)},
		"README.md":         {Data: []byte(`not a schema`)},
	})
	if r.err != nil || len(r.schemas) != 1 {
		t.Errorf("compile = (%d schemas, %v), want (1, nil)", len(r.schemas), r.err)
	}
}

func TestAllSchemasCompile(t *testing.T) {
	r := official()
	if r.err != nil {
		t.Fatalf("official schemas: %v", r.err)
	}
	names := []string{
		CheckResultV1, CheckManifestV1, PackManifestV1, RecipeManifestV1,
		ConfigV1, BaselineV1, ReportV1, ReleaseChecksumsV1,
	}
	if len(r.schemas) != len(names) {
		t.Errorf("compiled schemas = %d, want %d", len(r.schemas), len(names))
	}
	for _, name := range names {
		if r.schemas[name] == nil {
			t.Errorf("schema %s not compiled", name)
		}
		var raw struct {
			ID       string   `json:"$id"`
			Required []string `json:"required"`
		}
		b, err := fs.ReadFile(schemaFiles, name+schemaSuffix)
		if err != nil {
			t.Errorf("read %s: %v", name, err)
			continue
		}
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		if raw.ID != baseURL+name+schemaSuffix {
			t.Errorf("%s $id = %q, want %q", name, raw.ID, baseURL+name+schemaSuffix)
		}
		if !slices.Contains(raw.Required, "schemaVersion") {
			t.Errorf("%s required = %v, want schemaVersion", name, raw.Required)
		}
	}
}
